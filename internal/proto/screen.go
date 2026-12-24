package proto

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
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
	// AttrMatch and AttrCurrentMatch mark what a search of copy mode found and
	// the match it went to. They are only sent to a peer with
	// CapScreenMatches.
	AttrMatch
	AttrCurrentMatch
	attrAll = AttrCurrentMatch<<1 - 1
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

// UnderlineStyle is the kind of an underline.
type UnderlineStyle uint8

// Underline styles.
const (
	UnderlineSingle UnderlineStyle = iota + 1
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

// Cell is one character cell. Text is one grapheme cluster, empty for a blank.
type Cell struct {
	Text   string
	Fg, Bg Color
	Attrs  uint16
	// Underline and UnderlineColor are set exactly when Attrs has
	// AttrUnderline. The default color means that of the text.
	Underline      UnderlineStyle
	UnderlineColor Color
	// Link is the target of a hyperlink, empty for none. It is only sent to a
	// peer with CapScreenLinks, see SafeLink.
	Link string
}

// CursorShape is the shape a program asked for.
type CursorShape uint8

// Cursor shapes.
const (
	CursorBlock CursorShape = iota
	CursorBar
	CursorUnderline
	CursorHollow
	// CursorDefault is the shape of the terminal the user looks at: the program
	// has set none of its own. It is only sent to a peer with CapCursorDefault.
	CursorDefault
)

// Cursor is the cursor position and appearance.
type Cursor struct {
	X, Y     uint16
	Visible  bool
	Blinking bool
	Shape    CursorShape
}

// MouseMode says which mouse events the program of a pane wants.
type MouseMode uint8

// Mouse modes.
const (
	MouseOff     MouseMode = iota
	MouseButtons           // clicks, drags and the wheel
	MouseMotion            // also motion without a button
)

// Selection is the selected range in reading order, both ends included.
type Selection struct {
	Active                     bool
	StartX, StartY, EndX, EndY uint16
}

// Scroll is the position in the scrollback, in rows. Total counts all rows,
// the visible ones included, Offset those below the view.
type Scroll struct {
	Offset, Total uint32
}

// Status is everything a screen says besides its cells.
type Status struct {
	Cursor Cursor
	Mouse  MouseMode
	// MousePixels means the program wants mouse positions in pixels. It is only
	// sent to a peer with CapPixelMouse.
	MousePixels bool
	// AllKeys means the program wants every key as an escape code. It is only
	// sent to a peer with CapAllKeys.
	AllKeys   bool
	Scroll    Scroll
	Selection Selection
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
	Status
	Cells []Cell // full: Cols*Rows cells in row order
	Lines []Line // delta only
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
	return s.validateStatus()
}

func (s *Screen) validateStatus() error {
	sel := s.Selection
	switch {
	case s.Cursor.Shape > CursorDefault:
		return badScreen("cursor shape")
	case s.Mouse > MouseMotion:
		return badScreen("mouse mode")
	case s.Scroll.Offset > s.Scroll.Total:
		return badScreen("scroll offset")
	case !sel.Active && sel != Selection{}:
		return badScreen("inactive selection with a range")
	case sel.StartX >= s.Cols || sel.EndX >= s.Cols || sel.EndY >= s.Rows ||
		sel.StartY > sel.EndY || sel.StartY == sel.EndY && sel.StartX > sel.EndX:
		return badScreen("selection outside the screen or reversed")
	}
	return nil
}

func (c *Cell) validate() error {
	switch {
	case len(c.Text) > MaxCellText || !utf8.ValidString(c.Text):
		return badScreen("cell text")
	case c.Attrs&^attrAll != 0:
		return badScreen("unknown attributes %#x", c.Attrs)
	case c.Fg.Kind > ColorRGB || c.Bg.Kind > ColorRGB || c.UnderlineColor.Kind > ColorRGB:
		return badScreen("color kind")
	case c.Attrs&AttrUnderline != 0 && (c.Underline < UnderlineSingle || c.Underline > UnderlineDashed):
		return badScreen("underline style")
	case c.Attrs&AttrUnderline == 0 && (c.Underline != 0 || c.UnderlineColor != Color{}):
		return badScreen("underline on a cell without one")
	case c.Link != "" && !SafeLink(c.Link):
		return badScreen("link")
	}
	return nil
}

func appendCell(b []byte, c *Cell, links *linkTable) []byte {
	attrs := c.Attrs
	link, linked := links.add(c.Link)
	if linked {
		attrs |= attrLink
	}
	b = binary.BigEndian.AppendUint16(b, attrs)
	b = append(b, byte(c.Fg.Kind), c.Fg.A, c.Fg.B, c.Fg.C, byte(c.Bg.Kind), c.Bg.A, c.Bg.B, c.Bg.C)
	if c.Attrs&AttrUnderline != 0 {
		u := c.UnderlineColor
		b = append(b, byte(c.Underline), byte(u.Kind), u.A, u.B, u.C)
	}
	b = append(b, byte(len(c.Text)))
	b = append(b, c.Text...)
	if linked {
		b = binary.BigEndian.AppendUint16(b, uint16(link))
	}
	return b
}

// unmarked returns s without the marks of a search. The cells are copied, the
// caller shares them.
func unmarked(s *Screen) *Screen {
	const marks = AttrMatch | AttrCurrentMatch
	strip := func(cells []Cell) []Cell {
		if !slices.ContainsFunc(cells, func(c Cell) bool { return c.Attrs&marks != 0 }) {
			return cells
		}
		cells = slices.Clone(cells)
		for i := range cells {
			cells[i].Attrs &^= marks
		}
		return cells
	}
	out := *s
	out.Cells = strip(s.Cells)
	out.Lines = slices.Clone(s.Lines)
	for i := range out.Lines {
		out.Lines[i].Cells = strip(out.Lines[i].Cells)
	}
	return &out
}

// EncodeScreen validates s and returns its binary form.
func EncodeScreen(s *Screen) ([]byte, error) { return encodeScreen(s, &linkTable{}) }

// encodeScreen is EncodeScreen with links, or without them for a nil table.
func encodeScreen(s *Screen, links *linkTable) ([]byte, error) {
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
	b = appendStatus(b, &s.Status)
	var body []byte
	var err error
	if s.Delta {
		body, err = appendLines(nil, s, links)
	} else {
		body, err = appendCells(nil, s.Cells, int(s.Cols)*int(s.Rows), links)
	}
	if err != nil {
		return nil, err
	}
	if links != nil && len(links.list) > 0 {
		b[0] |= kindLinks
		b = links.append(b)
	}
	b = append(b, body...)
	if len(b) > MaxFrame {
		return nil, ErrFrameTooLarge
	}
	return b, nil
}

const (
	cursorVisible  = 1
	cursorBlinking = 2
	cursorShapeBit = 2 // the shape takes the bits above the flags
	mousePixelsBit = 0x80
	allKeysBit     = 0x40 // in the byte of the mouse mode
)

// appendStatus writes what follows the cursor position.
func appendStatus(b []byte, s *Status) []byte {
	flags := byte(s.Cursor.Shape) << cursorShapeBit
	if s.Cursor.Visible {
		flags |= cursorVisible
	}
	if s.Cursor.Blinking {
		flags |= cursorBlinking
	}
	mouse := byte(s.Mouse)
	if s.MousePixels {
		mouse |= mousePixelsBit
	}
	if s.AllKeys {
		mouse |= allKeysBit
	}
	b = append(b, flags, mouse)
	b = binary.BigEndian.AppendUint32(b, s.Scroll.Offset)
	b = binary.BigEndian.AppendUint32(b, s.Scroll.Total)
	if !s.Selection.Active {
		return append(b, 0)
	}
	b = append(b, 1)
	for _, v := range []uint16{s.Selection.StartX, s.Selection.StartY, s.Selection.EndX, s.Selection.EndY} {
		b = binary.BigEndian.AppendUint16(b, v)
	}
	return b
}

func appendCells(b []byte, cells []Cell, want int, links *linkTable) ([]byte, error) {
	if len(cells) != want {
		return nil, badScreen("%d cells, want %d", len(cells), want)
	}
	for i := range cells {
		if err := cells[i].validate(); err != nil {
			return nil, err
		}
		b = appendCell(b, &cells[i], links)
	}
	return b, nil
}

func appendLines(b []byte, s *Screen, links *linkTable) ([]byte, error) {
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
		if b, err = appendCells(b, l.Cells, int(s.Cols), links); err != nil {
			return nil, err
		}
	}
	return b, nil
}
