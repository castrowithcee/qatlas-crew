package ui

import (
	"fmt"
	"image"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// The placements and pictures of panes come from programs, so everything that
// is made of them is bounded.
const (
	maxCellSide    = 256      // pixels of a cell
	maxBoxSide     = 297      // cells the Kitty placeholders of Bubble Tea can number
	maxBoxPixels   = 16 << 20 // of one picture
	maxFramePixels = 48 << 20 // of all pictures of a frame
	maxFrameImages = 256
)

// imageState is what drawing images needs from frame to frame.
type imageState struct {
	protocol tea.ImageProtocol // of the user's terminal, Auto until it is known
	cell     state.Cell        // of the user's terminal as Bubble Tea takes it
	// pictures are those of the last frame, so that nothing is made twice.
	pictures map[imageKey]*image.NRGBA
}

// imageKey names everything the pixels of a picture depend on. box are the
// cells of the picture, relative to the top left one of the placement.
type imageKey struct {
	turn          int // of the client, whose panes and pictures have keys of their own
	pane          state.ID
	picture       uint64
	source        [4]uint32
	offset, size  image.Point
	box           image.Rectangle
	cell          state.Cell // of the pixels of offset and size
	width, height int        // of the picture, so a reused key cannot lie
}

// drawnImage is a picture of a frame. It shows in area where nothing that was
// drawn after layer lies.
type drawnImage struct {
	key   imageKey
	at    image.Rectangle // cells of the screen the picture covers
	area  image.Rectangle
	layer uint16
}

// imageMessage takes the answer about what the terminal draws and reports
// whether msg was one.
func (m *Model) imageMessage(msg tea.Msg) bool {
	support, ok := msg.(tea.ImageSupportMsg)
	if !ok {
		return false
	}
	m.images.protocol = support.Protocol
	m.images.cell = state.Cell{Width: support.CellWidth, Height: support.CellHeight}
	m.dirty = true
	// Without a cell size the server has no places for images.
	if m.images.draws() && (m.cell.size.Width <= 0 || m.cell.size.Height <= 0) {
		m.cell.size = m.images.cell
		m.relayout()
	}
	return true
}

// draws reports that the terminal shows real images. Without that nothing is
// handed to Bubble Tea, which would draw half blocks.
func (s *imageState) draws() bool {
	return s.protocol == tea.ImageProtocolKitty || s.protocol == tea.ImageProtocolSixel ||
		s.protocol == tea.ImageProtocolITerm2
}

// placeImages notes the pictures of panes just drawn. What is drawn from now
// on covers them.
func (m *Model) placeImages(c *canvas, tiles []tile) {
	if !m.images.draws() {
		return
	}
	defer func() { c.layer++ }()
	for _, t := range tiles {
		list := m.client.Placements(t.id)
		if list == nil || t.screen == nil || m.client.Pane(t.id).Status == api.StatusFailed {
			continue
		}
		area := paneArea(t)
		for _, p := range list.List {
			if len(c.images) == maxFrameImages {
				return
			}
			if !p.Behind { // Bubble Tea cannot draw behind text
				m.placeImage(c, t, area, p)
			}
		}
	}
}

// paneArea are the cells of the screen of t that an image may cover.
func paneArea(t tile) image.Rectangle {
	w := min(int(t.screen.Cols), t.inner.Width-t.bar.Width)
	h := min(int(t.screen.Rows), t.inner.Height)
	return image.Rect(t.inner.X, t.inner.Y, t.inner.X+max(w, 0), t.inner.Y+max(h, 0))
}

func (m *Model) placeImage(c *canvas, t tile, area image.Rectangle, p proto.ImagePlacement) {
	picture, ok := m.client.Picture(t.id, p.Key)
	if !ok {
		return
	}
	cell := m.cell.size
	if cell.Width <= 0 || cell.Height <= 0 {
		cell = m.images.cell
	}
	cell = state.Cell{Width: side(cell.Width), Height: side(cell.Height)}
	k := imageKey{
		turn: m.client.turn, pane: t.id, picture: p.Key, source: [4]uint32{p.SourceX, p.SourceY, p.SourceWidth, p.SourceHeight},
		offset: image.Pt(bounded(p.OffsetX), bounded(p.OffsetY)), size: image.Pt(bounded(p.Width), bounded(p.Height)),
		cell: cell, width: int(picture.Width), height: int(picture.Height),
	}
	cols, rows := bounded(p.Cols), bounded(p.Rows)
	if cols == 0 {
		cols = (k.offset.X + k.size.X + cell.Width - 1) / cell.Width
	}
	if rows == 0 {
		rows = (k.offset.Y + k.size.Y + cell.Height - 1) / cell.Height
	}
	origin := image.Pt(t.inner.X+int(p.Col), t.inner.Y+int(p.Row))
	k.box = image.Rect(0, 0, cols, rows)
	if k.box.Add(origin).Intersect(area).Empty() {
		return
	}
	// A box too large to hold as a whole is cut to what the pane shows.
	if !m.images.fits(k.box, cell) {
		k.box = k.box.Intersect(area.Sub(origin))
		if !m.images.fits(k.box, cell) {
			return
		}
	}
	c.addImage(drawnImage{key: k, at: k.box.Add(origin), area: area})
}

func side(pixels int) int { return min(max(pixels, 1), maxCellSide) }

// bounded keeps numbers of a program small enough to calculate with.
func bounded(n uint32) int { return int(min(n, 1<<24)) }

// boxPixels counts with the larger of both cell sizes, since Bubble Tea makes
// a picture of its own with that of the terminal.
func (s *imageState) boxPixels(box image.Rectangle, cell state.Cell) int {
	return box.Dx() * box.Dy() * max(cell.Width*cell.Height, side(s.cell.Width)*side(s.cell.Height))
}

func (s *imageState) fits(box image.Rectangle, cell state.Cell) bool {
	return !box.Empty() && box.Dx() <= maxBoxSide && box.Dy() <= maxBoxSide && s.boxPixels(box, cell) <= maxBoxPixels
}

// frameImages are the images of the frame on c for Bubble Tea, each once for
// every rectangle of it that stays visible. It keeps their pictures and frees
// all others.
func (m *Model) frameImages(c *canvas) []tea.Image {
	var out []tea.Image
	kept := map[imageKey]*image.NRGBA{}
	pixels := 0
	for _, d := range c.images {
		parts := c.visible(d.at.Intersect(d.area), d.layer)
		if len(parts) == 0 {
			continue
		}
		picture := kept[d.key]
		if picture == nil {
			if pixels += m.images.boxPixels(d.key.box, d.key.cell); pixels > maxFramePixels {
				break
			}
			if picture = m.images.pictures[d.key]; picture == nil {
				picture = m.render(d.key)
			}
			if picture == nil {
				continue
			}
			kept[d.key] = picture
		}
		name := fmt.Sprintf("%v", d.key)
		for _, clip := range parts {
			out = append(out, tea.Image{
				Image: picture, Key: name, X: d.at.Min.X, Y: d.at.Min.Y,
				Width: d.at.Dx(), Height: d.at.Dy(), Fit: tea.FitStretch, Clip: &clip,
			})
		}
	}
	m.images.pictures = kept
	return out
}

// render makes the picture of the cells of k.box: the source part of the image
// scaled to size at offset, transparent around it. nil if there is nothing to
// show.
func (m *Model) render(k imageKey) *image.NRGBA {
	p, ok := m.client.Picture(k.pane, k.picture)
	channels := 3
	if p.Format == proto.PixelRGBA {
		channels = 4
	}
	width, height := int(p.Width), int(p.Height)
	if !ok || len(p.Pixels) != width*height*channels {
		return nil
	}
	x0, y0 := min(bounded(k.source[0]), width), min(bounded(k.source[1]), height)
	columns := sample(k.box.Min.X, k.box.Dx(), k.cell.Width, k.offset.X, k.size.X, x0, bounded(k.source[2]), width)
	rows := sample(k.box.Min.Y, k.box.Dy(), k.cell.Height, k.offset.Y, k.size.Y, y0, bounded(k.source[3]), height)
	out := image.NewNRGBA(image.Rect(0, 0, len(columns), len(rows)))
	for y, from := range rows {
		if from < 0 {
			continue
		}
		line := p.Pixels[from*width*channels:]
		to := out.Pix[y*out.Stride:]
		for x, at := range columns {
			if at < 0 {
				continue
			}
			copy(to[x*4:x*4+3], line[at*channels:])
			to[x*4+3] = 0xff
			if channels == 4 {
				to[x*4+3] = line[at*4+3]
			}
		}
	}
	return out
}

// sample maps one axis of a picture to the image: for every pixel of count
// cells from first on the pixel of the image it shows, -1 for none. The part
// of the image from start on, length pixels long or up to its end, is scaled
// to size pixels at offset.
func sample(first, count, cell, offset, size, start, length, end int) []int {
	if length == 0 || length > end-start {
		length = end - start
	}
	out := make([]int, count*cell)
	for i := range out {
		at := first*cell + i - offset
		if at < 0 || at >= size || length <= 0 {
			out[i] = -1
			continue
		}
		out[i] = start + int(int64(at)*int64(length)/int64(size))
	}
	return out
}

// addImage notes a picture drawn now.
func (c *canvas) addImage(d drawnImage) {
	if c.covered == nil {
		c.covered = make([]uint16, c.Width()*c.Height())
	}
	d.layer = c.layer
	c.images = append(c.images, d)
}

// cover notes that qcrew has drawn a cell, width columns wide, over the
// pictures noted before.
func (c *canvas) cover(x, y, width int) {
	if c.covered == nil || y < 0 || y >= c.Height() {
		return
	}
	for at := max(x, 0); at < min(x+max(width, 1), c.Width()); at++ {
		c.covered[y*c.Width()+at] = c.layer
	}
}

// visible splits area into the rectangles that nothing drawn after layer
// covers.
func (c *canvas) visible(area image.Rectangle, layer uint16) []image.Rectangle {
	area = area.Intersect(image.Rect(0, 0, c.Width(), c.Height()))
	var out []image.Rectangle
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; {
			from := x
			for x < area.Max.X && c.covered[y*c.Width()+x] <= layer {
				x++
			}
			if x == from {
				x++
				continue
			}
			i := slices.IndexFunc(out, func(r image.Rectangle) bool { return r.Min.X == from && r.Max.X == x && r.Max.Y == y })
			if i < 0 {
				out = append(out, image.Rect(from, y, x, y+1))
			} else {
				out[i].Max.Y++
			}
		}
	}
	return out
}
