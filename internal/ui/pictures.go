package ui

import (
	"image"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/client/remotefs"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// The cells of the area of a picture are these runes of the kit, one per picture.
const (
	pictureFirst = 0x10F000
	pictureLast  = pictureFirst + 0x3FF
)

// PictureHost is the part of Host for areas that show pictures of files.
type PictureHost interface {
	// NewPicture is an area of cells for one picture, nil if there is none left. The area releases it when it leaves
	// the screen.
	NewPicture() *Picture
	// OwnReader opens another connection to the machine of the area, to read a file without holding up keys and
	// screens. It is false where that cannot be.
	OwnReader() (remotefs.Open, bool)
}

// Picture shows one decoded image in an area of cells. It is whole, in its ratio and never larger than it is, and
// hidden as soon as anything is drawn over one of its cells.
type Picture struct {
	m *Model
	v *tui.ImageView
}

// Set shows img from the next View on, nil for nothing.
func (p *Picture) Set(img image.Image) { p.v.Set(img) }

// Available reports that the terminal draws images.
func (p *Picture) Available() bool { return p.v.Available() }

// View is the area for the drawn screen. The image is scaled to it outside of the event loop.
func (p *Picture) View(width, height int) string {
	out, cmd := p.v.View(width, height)
	if cmd != nil {
		p.m.later = append(p.m.later, func() tea.Msg { return pictureMsg{cmd()} })
	}
	return out
}

// Release frees the picture and what the terminal shows of it.
func (p *Picture) Release() {
	if p.v == nil {
		return
	}
	p.v.Set(nil)
	p.m.pictures.free = append(p.m.pictures.free, p.v)
	p.v = nil
}

// pictureMsg is a scaled image.
type pictureMsg struct{ msg tea.Msg }

// pictureState are the pictures of files. They have icons of their own, so that the choice for the icons does not
// switch them off.
type pictureState struct {
	icons *tui.Icons
	free  []*tui.ImageView
	made  int
}

func (p *pictureState) shown() bool { return p.made > len(p.free) }

// scalePictures draws the frame ahead, which asks to scale the images in it.
func (m *Model) scalePictures() {
	if m.dirty && m.pictures.shown() {
		m.View()
	}
}

// pictureMessage takes a scaled image and reports whether msg was one.
func (m *Model) pictureMessage(msg tea.Msg) bool {
	scaled, ok := msg.(pictureMsg)
	if !ok {
		return false
	}
	m.pictures.icons.Update(scaled.msg)
	m.dirty = true
	return true
}

// note takes what the terminal tells about drawing images and returns what is to be asked for the pictures alone.
func (p *pictureState) note(msg tea.Msg) tea.Cmd {
	cmd := p.icons.Update(msg)
	if _, ok := msg.(tea.ImageSupportMsg); ok {
		return cmd
	}
	return nil // the icons of the frame ask the same
}

// place makes the cells of the areas of pictures blank and returns the images that go there. It is a last step of a
// frame, like that of the icons.
func (p *pictureState) place(c *canvas, styles tui.Styles) []tea.Image {
	if !p.shown() {
		return nil
	}
	var at []iconCell
	for y := range c.Height() {
		for x := range c.Width() {
			cell := c.CellAt(x, y)
			if cell == nil {
				continue
			}
			if r, _ := utf8.DecodeRuneInString(cell.Content); r >= pictureFirst && r <= pictureLast {
				at = append(at, iconCell{x, y, cell.Content})
			}
		}
	}
	if len(at) == 0 {
		return nil
	}
	lines := make([][]string, c.Height())
	for i := range lines {
		lines[i] = slices.Repeat([]string{" "}, c.Width())
	}
	for _, one := range at {
		lines[one.y][one.x] = one.content
		blank := *c.CellAt(one.x, one.y)
		blank.Content = " "
		c.Buffer.SetCell(one.x, one.y, &blank)
	}
	var screen strings.Builder
	for i, line := range lines {
		if i > 0 {
			screen.WriteByte('\n')
		}
		screen.WriteString(strings.Join(line, "") + ansi.ResetStyle)
	}
	_, images := p.icons.Place(styles, screen.String(), c.Width(), c.Height())
	return images
}

// NewPicture implements Host.
func (h areaHost) NewPicture() *Picture {
	p := &h.m.pictures
	if n := len(p.free); n > 0 {
		v := p.free[n-1]
		p.free = p.free[:n-1]
		return &Picture{h.m, v}
	}
	v, err := p.icons.NewImageView()
	if err != nil {
		return nil
	}
	p.made++
	return &Picture{h.m, v}
}

// OwnReader implements Host.
func (h areaHost) OwnReader() (remotefs.Open, bool) {
	if h.gone() {
		return nil, false
	}
	from := transfer.Place{Machine: h.view().ID}
	if h.m.reach(&from) != "" {
		return nil, false
	}
	return from.Open, true
}
