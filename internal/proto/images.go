package proto

import (
	"errors"
	"fmt"
)

// Limits of the image frames. They follow those of herdr.
const (
	// MaxImageSide is the largest width or height of an image in pixels.
	MaxImageSide = 10_000
	// MaxImageBytes is the most pixel data a receiver holds for one pane, and
	// so also the most of one image.
	MaxImageBytes = 64 << 20
	// MaxPlacements is the most placements of one list.
	MaxPlacements = 4096
	// MaxKeptImages is the most images a list keeps without placing them.
	MaxKeptImages = 16
	// ImageChunkBytes is the most pixel data of one image frame, small enough
	// for screen frames to pass between the chunks of an image.
	ImageChunkBytes = 256 << 10
)

// ErrBadImage marks an image or placement frame that breaks the format or a limit.
var ErrBadImage = errors.New("proto: invalid image frame")

func badImage(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrBadImage, fmt.Sprintf(format, a...))
}

// PixelFormat tells how the pixels of an image are laid out, with 8 bits per
// channel and straight alpha.
type PixelFormat uint8

// Pixel formats.
const (
	PixelRGB PixelFormat = iota + 1
	PixelRGBA
)

// ImageChunk is a part of the pixels of one image of a pane. Key names the
// pixels: it is unique and changes when they change. The chunk at Offset 0
// starts the image, also again after an abandoned attempt.
type ImageChunk struct {
	Pane          string
	Key           uint64
	Width, Height uint32
	Format        PixelFormat
	Total         uint32 // bytes of the whole image
	Offset        uint32 // position of Data in the image
	Data          []byte
}

func (c *ImageChunk) validate() error {
	switch {
	case c.Pane == "" || len(c.Pane) > maxPaneID:
		return badImage("pane id length %d", len(c.Pane))
	case c.Width == 0 || c.Height == 0 || c.Width > MaxImageSide || c.Height > MaxImageSide:
		return badImage("size %dx%d", c.Width, c.Height)
	case c.Format != PixelRGB && c.Format != PixelRGBA:
		return badImage("pixel format %d", c.Format)
	}
	// PixelRGB and PixelRGBA have 3 and 4 bytes. The sides are bounded, so
	// nothing overflows in 64 bits.
	size := uint64(c.Width) * uint64(c.Height) * uint64(c.Format+2)
	switch {
	case size > MaxImageBytes || uint64(c.Total) != size:
		return badImage("length %d of a %dx%d image", c.Total, c.Width, c.Height)
	case len(c.Data) == 0 || len(c.Data) > ImageChunkBytes:
		return badImage("chunk of %d bytes", len(c.Data))
	case uint64(c.Offset)+uint64(len(c.Data)) > size:
		return badImage("chunk beyond the image")
	}
	return nil
}

// ImagePlacement is one rectangle of an image on the screen of a pane. The
// geometry comes from a program and is not checked: a receiver clips it.
type ImagePlacement struct {
	Key uint64
	// ID is the placement ID of the program, 0 if it gave none.
	ID uint32
	// Col and Row are the top left cell, negative outside the screen.
	Col, Row int32
	// OffsetX and OffsetY are pixels from the top left of that cell.
	OffsetX, OffsetY uint32
	// Cols and Rows are the cells covered, Width and Height the pixels to draw.
	Cols, Rows    uint32
	Width, Height uint32
	// SourceX to SourceHeight are the part of the image to draw, in its pixels.
	SourceX, SourceY, SourceWidth, SourceHeight uint32
	Z                                           int32
	// Behind means the image belongs behind the text.
	Behind bool
}

// Placements is the complete state of the images of a pane: List is in drawing
// order and replaces the one before. The receiver keeps the images named in
// List or Keep and forgets all others.
type Placements struct {
	Pane     string
	Revision uint64 // of the screen the list belongs to, never 0
	List     []ImagePlacement
	Keep     []uint64 // keys to keep that are not on the screen now
}

func (p *Placements) validate() error {
	switch {
	case p.Pane == "" || len(p.Pane) > maxPaneID:
		return badImage("pane id length %d", len(p.Pane))
	case p.Revision == 0:
		return badImage("revision 0")
	case len(p.List) > MaxPlacements:
		return badImage("%d placements", len(p.List))
	case len(p.Keep) > MaxKeptImages:
		return badImage("%d kept images", len(p.Keep))
	}
	return nil
}
