package proto

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf8"
)

// Limits of a screen frame.
const (
	MaxDim      = 4096 // columns and rows
	maxPaneID   = 64
	MaxCellText = 32 // bytes of text in one cell
	minCellLen  = 2 + 4 + 4 + 1
)

// Cell attributes.
const (
	AttrBold uint16 = 1 << iota
	AttrFaint
	AttrItalic
	AttrUnderline
	AttrBlink
	AttrInverse
	AttrInvisible
	AttrStrike
	AttrWide // first half of a double width character
	attrAll  = AttrWide<<1 - 1
)

// ColorKind selects how a Color is read.
type ColorKind uint8

// Color kinds.
const (
	ColorDefault ColorKind = iota
	ColorIndexed           // A holds the palette index
	ColorRGB               // A, B, C hold red, green, blue
)

// Color is a terminal color.
type Color struct {
	Kind    ColorKind
	A, B, C uint8
}

// Cell is one character cell. Text is one grapheme cluster, empty for a blank.
type Cell struct {
	Text   string
	Fg, Bg Color
	Attrs  uint16
}

// Cursor is the cursor position and visibility.
type Cursor struct {
	X, Y    uint16
	Visible bool
}

// Line is one changed row of a delta.
type Line struct {
	Y     uint16
	Cells []Cell
}

// Screen is a screen frame: a full screen (Cells) or the changed rows against
// Base (Lines).
type Screen struct {
	Pane       string
	Revision   uint64
	Base       uint64 // delta only
	Delta      bool
	Cols, Rows uint16
	Cursor     Cursor
	Cells      []Cell // full: Cols*Rows cells in row order
	Lines      []Line // delta only
}

var (
	// ErrBadScreen marks a screen frame that breaks the format.
	ErrBadScreen = errors.New("proto: invalid screen frame")
	// ErrGap means a delta does not apply to the view. Ask for a full screen.
	ErrGap = errors.New("proto: screen delta does not match the view")
)

func badScreen(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrBadScreen, fmt.Sprintf(format, a...))
}

func (s *Screen) validateHeader() error {
	switch {
	case s.Pane == "" || len(s.Pane) > maxPaneID:
		return badScreen("pane id length %d", len(s.Pane))
	case s.Revision == 0:
		return badScreen("revision 0")
	case s.Cols == 0 || s.Rows == 0 || s.Cols > MaxDim || s.Rows > MaxDim:
		return badScreen("size %dx%d", s.Cols, s.Rows)
	case s.Cursor.X >= s.Cols || s.Cursor.Y >= s.Rows:
		return badScreen("cursor outside the screen")
	case s.Delta && s.Base >= s.Revision:
		return badScreen("base %d not below revision %d", s.Base, s.Revision)
	case !s.Delta && s.Base != 0:
		return badScreen("base on a full screen")
	}
	return nil
}

func (c *Cell) validate() error {
	switch {
	case len(c.Text) > MaxCellText || !utf8.ValidString(c.Text):
		return badScreen("cell text")
	case c.Attrs&^attrAll != 0:
		return badScreen("unknown attributes %#x", c.Attrs)
	case c.Fg.Kind > ColorRGB || c.Bg.Kind > ColorRGB:
		return badScreen("color kind")
	}
	return nil
}

func appendCell(b []byte, c *Cell) []byte {
	b = binary.BigEndian.AppendUint16(b, c.Attrs)
	b = append(b, byte(c.Fg.Kind), c.Fg.A, c.Fg.B, c.Fg.C, byte(c.Bg.Kind), c.Bg.A, c.Bg.B, c.Bg.C)
	b = append(b, byte(len(c.Text)))
	return append(b, c.Text...)
}

// EncodeScreen validates s and returns its binary form.
func EncodeScreen(s *Screen) ([]byte, error) {
	if err := s.validateHeader(); err != nil {
		return nil, err
	}
	kind := byte(1)
	if s.Delta {
		kind = 2
	}
	b := append([]byte{kind, byte(len(s.Pane))}, s.Pane...)
	b = binary.BigEndian.AppendUint64(b, s.Revision)
	b = binary.BigEndian.AppendUint64(b, s.Base)
	for _, v := range []uint16{s.Cols, s.Rows, s.Cursor.X, s.Cursor.Y} {
		b = binary.BigEndian.AppendUint16(b, v)
	}
	vis := byte(0)
	if s.Cursor.Visible {
		vis = 1
	}
	b = append(b, vis)
	var err error
	if s.Delta {
		b, err = appendLines(b, s)
	} else {
		b, err = appendCells(b, s.Cells, int(s.Cols)*int(s.Rows))
	}
	if err != nil {
		return nil, err
	}
	if len(b) > MaxFrame {
		return nil, ErrFrameTooLarge
	}
	return b, nil
}

func appendCells(b []byte, cells []Cell, want int) ([]byte, error) {
	if len(cells) != want {
		return nil, badScreen("%d cells, want %d", len(cells), want)
	}
	for i := range cells {
		if err := cells[i].validate(); err != nil {
			return nil, err
		}
		b = appendCell(b, &cells[i])
	}
	return b, nil
}

func appendLines(b []byte, s *Screen) ([]byte, error) {
	if len(s.Lines) > int(s.Rows) || len(s.Cells) != 0 {
		return nil, badScreen("delta lines")
	}
	b = binary.BigEndian.AppendUint16(b, uint16(len(s.Lines)))
	for i, l := range s.Lines {
		if l.Y >= s.Rows || (i > 0 && l.Y <= s.Lines[i-1].Y) {
			return nil, badScreen("line order")
		}
		b = binary.BigEndian.AppendUint16(b, l.Y)
		var err error
		if b, err = appendCells(b, l.Cells, int(s.Cols)); err != nil {
			return nil, err
		}
	}
	return b, nil
}
