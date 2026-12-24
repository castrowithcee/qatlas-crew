package vt

import (
	"strings"

	"go.mitchellh.com/libghostty"
)

// Screen is the visible grid of an emulator.
type Screen struct {
	Cols, Rows int
	// Lines holds Rows lines of Cols cells.
	Lines [][]Cell
	// Dirty lists the lines changed since the previous call to Screen.
	Dirty  []int
	Cursor Cursor
	Scroll Scroll
	Modes  Modes
	// Selected says that SelStart to SelEnd, in reading order, is selected.
	// They are cells of this screen, cut to it.
	Selected         bool
	SelStart, SelEnd ViewPos
	// Images changes whenever the images of the screen or their places may
	// have, for comparing for equality only. It stays 0 without EnableImages.
	Images uint64
}

// Cell is one grid position.
type Cell struct {
	// Text is the grapheme cluster, empty for a blank cell.
	Text string
	// Width is 2 for a wide character, 0 for the cell it covers, else 1.
	Width          uint8
	Fg, Bg         Color
	UnderlineColor Color
	Attr           Attr
	Underline      Underline
	// Link is the target of an OSC 8 hyperlink.
	Link string
}

// ColorKind tells how a Color is given.
type ColorKind uint8

// Color kinds.
const (
	ColorDefault ColorKind = iota
	ColorPalette
	ColorRGB
)

// Color is a cell color. Palette colors keep their index so a renderer can
// map them to the host palette.
type Color struct {
	Kind  ColorKind
	Index uint8
	RGB   RGB
}

// Attr is a set of text attributes.
type Attr uint16

// Text attributes.
const (
	AttrBold Attr = 1 << iota
	AttrFaint
	AttrItalic
	AttrBlink
	AttrInverse
	AttrInvisible
	AttrStrikethrough
	AttrOverline
	// AttrFound marks a match of the search of copy mode, AttrCurrent the one
	// it went to.
	AttrFound
	AttrCurrent
)

// Underline is an underline style.
type Underline uint8

// Underline styles.
const (
	UnderlineNone Underline = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

// CursorShape is the shape a program asked for, CursorDefault if it asked for
// none.
type CursorShape uint8

// Cursor shapes.
const (
	CursorBlock CursorShape = iota
	CursorBar
	CursorUnderline
	CursorDefault
)

// Cursor is the cursor state. X and Y are only meaningful when InView is true.
type Cursor struct {
	X, Y     int
	InView   bool
	Visible  bool
	Blinking bool
	Shape    CursorShape
}

// Screen returns the visible grid and marks it clean.
func (e *Emulator) Screen() (Screen, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	colors, all, err := e.update()
	if err != nil {
		return Screen{}, err
	}
	var s Screen
	if err := e.rs.RowIterator(e.rows); err != nil {
		return Screen{}, err
	}
	for y := 0; e.rows.Next(); y++ {
		rowDirty, err := e.rows.Dirty()
		if err != nil {
			return Screen{}, err
		}
		if rowDirty || all {
			s.Dirty = append(s.Dirty, y)
		}
		line, err := e.readLine(y, &colors)
		if err != nil {
			return Screen{}, err
		}
		s.Lines = append(s.Lines, line)
		if err := e.rows.SetDirty(false); err != nil {
			return Screen{}, err
		}
	}
	if err := e.rs.SetDirty(libghostty.RenderStateDirtyFalse); err != nil {
		return Screen{}, err
	}
	if e.images != nil {
		if s.Images, err = e.rs.ImagePlacementsGeneration(); err != nil {
			return Screen{}, err
		}
	}
	s.Rows = len(s.Lines)
	if s.Rows > 0 {
		s.Cols = len(s.Lines[0])
	}
	if s.Cursor, err = e.cursor(); err != nil {
		return Screen{}, err
	}
	e.viewState(&s)
	e.markFound(&s)
	return s, nil
}

func (e *Emulator) readLine(y int, colors *repaint) ([]Cell, error) {
	if err := e.rows.Cells(e.cells); err != nil {
		return nil, err
	}
	var line []Cell
	var text []byte
	for x := 0; e.cells.Next(); x++ {
		raw, err := e.cells.Raw()
		if err != nil {
			return nil, err
		}
		if text, err = e.cells.AppendGraphemes(text[:0]); err != nil {
			return nil, err
		}
		style, err := e.cells.Style()
		if err != nil {
			return nil, err
		}
		c := cellStyle(style)
		c.Text = string(text)
		if e.images != nil && strings.HasPrefix(c.Text, placeholder) {
			// The colors of the text name the image and the placement.
			c.Text, c.Underline, c.UnderlineColor = "", UnderlineNone, Color{}
		}
		if c.Text == "" {
			if bg, err := contentBg(raw); err != nil {
				return nil, err
			} else if bg.Kind != ColorDefault {
				c.Bg = bg
			}
		}
		colors.apply(&c)
		c.Width = cellWidth(raw)
		if c.Link, err = e.link(raw, x, y); err != nil {
			return nil, err
		}
		line = append(line, c)
	}
	return line, nil
}

// contentBg is the background of an erased cell. libghostty keeps it in place
// of the text, not in the style.
func contentBg(raw *libghostty.Cell) (Color, error) {
	tag, err := raw.ContentTag()
	if err != nil {
		return Color{}, err
	}
	switch tag {
	case libghostty.CellContentBgColorPalette:
		index, err := raw.ColorPalette()
		return Color{Kind: ColorPalette, Index: index}, err
	case libghostty.CellContentBgColorRGB:
		c, err := raw.ColorRGB()
		return Color{Kind: ColorRGB, RGB: RGB{c.R, c.G, c.B}}, err
	}
	return Color{}, nil
}

func cellWidth(raw *libghostty.Cell) uint8 {
	w, _ := raw.Wide()
	switch w {
	case libghostty.CellWideWide:
		return 2
	case libghostty.CellWideSpacerTail, libghostty.CellWideSpacerHead:
		return 0
	}
	return 1
}

func (e *Emulator) link(raw *libghostty.Cell, x, y int) (string, error) {
	if has, err := raw.HasHyperlink(); err != nil || !has {
		return "", err
	}
	ref, err := e.term.GridRef(libghostty.Point{Tag: libghostty.PointTagViewport, X: uint16(x), Y: uint32(y)})
	if err != nil {
		return "", err
	}
	return ref.HyperlinkURI()
}

var attrFlags = []struct {
	has  func(*libghostty.Style) bool
	attr Attr
}{
	{(*libghostty.Style).Bold, AttrBold},
	{(*libghostty.Style).Faint, AttrFaint},
	{(*libghostty.Style).Italic, AttrItalic},
	{(*libghostty.Style).Blink, AttrBlink},
	{(*libghostty.Style).Inverse, AttrInverse},
	{(*libghostty.Style).Invisible, AttrInvisible},
	{(*libghostty.Style).Strikethrough, AttrStrikethrough},
	{(*libghostty.Style).Overline, AttrOverline},
}

func cellStyle(s *libghostty.Style) Cell {
	c := Cell{
		Fg:             color(s.FgColor()),
		Bg:             color(s.BgColor()),
		UnderlineColor: color(s.UnderlineColor()),
		Underline:      Underline(s.Underline()),
	}
	for _, f := range attrFlags {
		if f.has(s) {
			c.Attr |= f.attr
		}
	}
	return c
}

func color(c libghostty.StyleColor) Color {
	switch c.Tag {
	case libghostty.StyleColorPalette:
		return Color{Kind: ColorPalette, Index: c.Palette}
	case libghostty.StyleColorRGB:
		return Color{Kind: ColorRGB, RGB: RGB{c.RGB.R, c.RGB.G, c.RGB.B}}
	}
	return Color{}
}

var cursorShapes = map[libghostty.CursorStyle]CursorShape{
	libghostty.CursorStyleBlock:     CursorBlock,
	libghostty.CursorStyleBar:       CursorBar,
	libghostty.CursorStyleUnderline: CursorUnderline,
	// The hollow block is the default init sets; no program can ask for it.
	libghostty.CursorStyleBlockHollow: CursorDefault,
}

func (e *Emulator) cursor() (Cursor, error) {
	c, err := e.rs.Cursor()
	if err != nil {
		return Cursor{}, err
	}
	return Cursor{
		X: int(c.ViewportX), Y: int(c.ViewportY), InView: c.ViewportHasValue,
		Visible: c.Visible, Blinking: c.Blinking, Shape: cursorShapes[c.VisualStyle],
	}, nil
}
