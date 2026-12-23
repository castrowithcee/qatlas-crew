package vt

import (
	"cmp"
	"slices"

	"go.mitchellh.com/libghostty"
)

// PixelFormat tells how the pixels of an Image are laid out.
type PixelFormat uint8

// Pixel formats, with 8 bits per channel and straight alpha. PNG images come
// as RGBA.
const (
	PixelRGB PixelFormat = iota + 1
	PixelRGBA
)

var pixelFormats = map[libghostty.KittyImageFormat]struct {
	format PixelFormat
	bytes  int
}{
	libghostty.KittyImageFormatRGB:  {PixelRGB, 3},
	libghostty.KittyImageFormatRGBA: {PixelRGBA, 4},
}

// ImageRef names a stored image. Key is unique in the process and changes
// whenever the pixels change, also when a program reuses the ID.
type ImageRef struct {
	ID  uint32
	Key uint64
}

// Image is an image that a placement shows.
type Image struct {
	ImageRef
	Width, Height int
	Format        PixelFormat
	// Bytes is the length of the pixels.
	Bytes int
	// Pixels is a copy, nil unless it was asked for.
	Pixels []byte
}

// Placement is one rectangle of an image on the visible screen.
type Placement struct {
	Image ImageRef
	// ID is the placement ID of the program, 0 if it gave none.
	ID uint32
	// Col and Row are the top left cell. They are negative when the image
	// starts outside the screen.
	Col, Row int
	// OffsetX and OffsetY are pixels from the top left of that cell.
	OffsetX, OffsetY int
	// Cols and Rows are the cells covered, Width and Height the pixels to draw.
	Cols, Rows    int
	Width, Height int
	// SourceX to SourceHeight are the part of the image to draw, in its pixels.
	SourceX, SourceY, SourceWidth, SourceHeight int
	Z                                           int32
	// Behind means the image belongs behind the text.
	Behind bool
}

// Images are the images and placements of the visible screen, in drawing order.
type Images struct {
	Images     []Image
	Placements []Placement
}

// Images returns what the visible screen shows. want says whether to copy the
// pixels of an image, nil copies none. It runs under the lock of e and must
// not call it. The result is empty while the cell size in pixels is unknown.
// Screen.Images tells whether anything has changed.
func (e *Emulator) Images(want func(ImageRef) bool) (Images, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out Images
	if e.images == nil || e.size.CellWidth == 0 || e.size.CellHeight == 0 {
		return out, nil
	}
	if err := e.rs.Update(e.term); err != nil {
		return out, err
	}
	if err := e.rs.ImageIterator(e.images); err != nil {
		return out, err
	}
	graphics, err := e.term.KittyGraphics()
	if err != nil {
		return out, err
	}
	seen := map[ImageRef]bool{}
	var info libghostty.RenderStateImageInfo
	for len(out.Placements) < MaxPlacements && e.images.Next() {
		if err := e.images.InfoInto(&info); err != nil {
			return Images{}, err
		}
		if info.Protocol != libghostty.ImageProtocolKitty {
			continue
		}
		ref := ImageRef{ID: info.ImageID, Key: info.ImageGeneration}
		known, visited := seen[ref]
		if !visited {
			img, ok, err := readImage(graphics, ref, want)
			if err != nil {
				return Images{}, err
			}
			if known, seen[ref] = ok, ok; ok {
				out.Images = append(out.Images, img)
			}
		}
		if known {
			out.Placements = append(out.Placements, placement(ref, &info))
		}
	}
	slices.SortFunc(out.Images, func(a, b Image) int { return cmp.Compare(a.Key, b.Key) })
	slices.SortFunc(out.Placements, comparePlacements)
	return out, nil
}

// readImage reports false for an image that cannot be drawn.
func readImage(g *libghostty.KittyGraphics, ref ImageRef, want func(ImageRef) bool) (Image, bool, error) {
	stored := g.Image(ref.ID)
	if stored == nil {
		return Image{}, false, nil
	}
	info, err := stored.Info()
	if err != nil {
		return Image{}, false, err
	}
	f, ok := pixelFormats[info.Format]
	size := int(info.Width) * int(info.Height) * f.bytes
	if !ok || info.Generation != ref.Key || len(info.Pixels) != size {
		return Image{}, false, nil
	}
	img := Image{ImageRef: ref, Width: int(info.Width), Height: int(info.Height), Format: f.format, Bytes: size}
	if want != nil && want(ref) {
		img.Pixels = slices.Clone(info.Pixels)
	}
	return img, true, nil
}

// CopyPixels copies pixels of a stored image into buf, from offset on, and
// returns how many bytes. It returns 0 for an image that is gone or belongs to
// the other screen.
func (e *Emulator) CopyPixels(ref ImageRef, offset int, buf []byte) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.images == nil {
		return 0
	}
	graphics, err := e.term.KittyGraphics()
	if err != nil {
		return 0
	}
	stored := graphics.Image(ref.ID)
	if stored == nil {
		return 0
	}
	info, err := stored.Info()
	if err != nil || info.Generation != ref.Key || offset < 0 || offset > len(info.Pixels) {
		return 0
	}
	return copy(buf, info.Pixels[offset:])
}

func placement(ref ImageRef, i *libghostty.RenderStateImageInfo) Placement {
	// libghostty puts placeholder images behind the text, but their cells are
	// blank and nothing but the image shows there.
	virtual := i.KittyKind == libghostty.RenderStateKittyPlacementKindVirtual
	return Placement{
		Image: ref, ID: i.KittyPlacementID,
		Col: int(i.ViewportCol), Row: int(i.ViewportRow),
		OffsetX: int(i.CellOffsetX), OffsetY: int(i.CellOffsetY),
		Cols: int(i.GridCols), Rows: int(i.GridRows),
		Width: int(i.PixelWidth), Height: int(i.PixelHeight),
		SourceX: int(i.SourceX), SourceY: int(i.SourceY),
		SourceWidth: int(i.SourceWidth), SourceHeight: int(i.SourceHeight),
		Z: i.Z, Behind: !virtual && i.Layer != libghostty.ImageLayerAboveText,
	}
}

func comparePlacements(a, b Placement) int {
	return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.Image.ID, b.Image.ID), cmp.Compare(a.ID, b.ID),
		cmp.Compare(a.Row, b.Row), cmp.Compare(a.Col, b.Col))
}

// Offscreen says which images that left the view are worth keeping at the
// receiver: those still stored, at most MaxOffscreenImages with
// MaxOffscreenBytes of pixels. hidden lists the most recently seen first.
func (e *Emulator) Offscreen(hidden []ImageRef) []ImageRef {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.images == nil {
		return nil
	}
	graphics, err := e.term.KittyGraphics()
	if err != nil {
		return nil
	}
	var kept []ImageRef
	total := 0
	for _, ref := range hidden {
		if len(kept) == MaxOffscreenImages {
			break
		}
		img, ok, err := readImage(graphics, ref, nil)
		if err != nil || !ok || img.Bytes > MaxOffscreenBytes-total {
			continue
		}
		total += img.Bytes
		kept = append(kept, ref)
	}
	return kept
}
