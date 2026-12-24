package cli

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// painter turns screens of a pane into escape sequences for a terminal of
// cols by rows cells. What does not fit is cut, the rest stays blank.
type painter struct {
	cols, rows int
	screen     *proto.Screen

	lines  []string // as printed, nil for a full repaint
	cursor string
	of     [2]uint16 // size of the screen last printed
}

func (p *painter) resize(cols, rows int) {
	if cols != p.cols || rows != p.rows {
		p.cols, p.rows, p.lines = cols, rows, nil
	}
}

// paint returns what changed since the last call, nil for nothing, and whether
// that is the whole screen.
func (p *painter) paint() ([]byte, bool) {
	s := p.screen
	if s == nil {
		return nil, false
	}
	full := p.lines == nil || p.of != [2]uint16{s.Cols, s.Rows}
	if full {
		p.lines, p.cursor, p.of = make([]string, p.rows), "", [2]uint16{s.Cols, s.Rows}
	}
	var b bytes.Buffer
	if full {
		b.WriteString("\x1b[m\x1b[2J")
	}
	for y := range p.rows {
		if line := p.line(y); full || line != p.lines[y] {
			fmt.Fprintf(&b, "\x1b[%d;1H%s", y+1, line)
			p.lines[y] = line
		}
	}
	cursor := p.cursorAt()
	if b.Len() == 0 && cursor == p.cursor {
		return nil, false
	}
	p.cursor = cursor
	return []byte("\x1b[?2026h\x1b[?25l" + b.String() + cursor + "\x1b[?2026l"), full
}

// cursorShapes are the parameters of DECSCUSR for a steady cursor.
var cursorShapes = map[proto.CursorShape]int{
	proto.CursorBlock: 2, proto.CursorHollow: 2, proto.CursorUnderline: 4, proto.CursorBar: 6,
}

func (p *painter) cursorAt() string {
	s := p.screen
	c := s.Status.Cursor
	if !c.Visible || s.Status.Scroll.Offset > 0 || int(c.X) >= p.cols || int(c.Y) >= p.rows {
		return "\x1b[?25l"
	}
	shape := cursorShapes[c.Shape]
	if c.Blinking {
		shape--
	}
	return fmt.Sprintf("\x1b[%d;%dH\x1b[%d q\x1b[?25h", c.Y+1, c.X+1, shape)
}

// line renders a row with the whole width, so that nothing needs to be erased.
func (p *painter) line(y int) string {
	var b strings.Builder
	style, link := "", ""
	for x := 0; x < p.cols; x++ {
		var c proto.Cell
		if y < int(p.screen.Rows) && x < int(p.screen.Cols) {
			c = p.screen.Cells[y*int(p.screen.Cols)+x]
		}
		if c.Link != link {
			link = c.Link
			b.WriteString("\x1b]8;;" + link + "\x1b\\")
		}
		if next := sgr(c); next != style {
			style = next
			b.WriteString("\x1b[0" + style + "m")
		}
		text := c.Text
		wide := c.Attrs&proto.AttrWide != 0
		switch {
		case text == "" || strings.ContainsFunc(text, unicode.IsControl) || wide && x+1 >= p.cols:
			b.WriteByte(' ')
		default:
			b.WriteString(text)
			if wide {
				x++ // its second half
			}
		}
	}
	if link != "" {
		b.WriteString("\x1b]8;;\x1b\\")
	}
	b.WriteString("\x1b[m")
	return b.String()
}

var sgrAttrs = []struct {
	attr uint16
	code string
}{
	{proto.AttrBold, ";1"}, {proto.AttrFaint, ";2"}, {proto.AttrItalic, ";3"}, {proto.AttrBlink, ";5"},
	{proto.AttrInverse, ";7"}, {proto.AttrInvisible, ";8"}, {proto.AttrStrike, ";9"},
}

// sgr returns the parameters of the style of a cell, after the reset.
func sgr(c proto.Cell) string {
	var b strings.Builder
	for _, a := range sgrAttrs {
		if c.Attrs&a.attr != 0 {
			b.WriteString(a.code)
		}
	}
	if c.Attrs&proto.AttrUnderline != 0 {
		b.WriteString(";4:" + strconv.Itoa(int(c.Underline)))
		b.WriteString(sgrColor("58", c.UnderlineColor))
	}
	b.WriteString(sgrColor("38", c.Fg))
	b.WriteString(sgrColor("48", c.Bg))
	return b.String()
}

func sgrColor(kind string, c proto.Color) string {
	switch c.Kind {
	case proto.ColorIndexed:
		return fmt.Sprintf(";%s;5;%d", kind, c.A)
	case proto.ColorRGB:
		return fmt.Sprintf(";%s;2;%d;%d;%d", kind, c.A, c.B, c.C)
	}
	return ""
}
