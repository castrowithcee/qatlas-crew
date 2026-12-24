package server

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// grid is the last screen read from the emulator, in the form of the protocol.
// Each line knows the revision that changed it last, so that one grid serves
// clients at any revision. Cells of a line are never changed, only replaced:
// frames share them.
type grid struct {
	cols     int
	lines    []gridLine
	status   proto.Status
	revision uint64
	// resized is the revision that gave the grid its size. A client below it
	// needs a full screen.
	resized uint64
}

type gridLine struct {
	cells    []proto.Cell
	revision uint64
}

// update takes a screen of the emulator into the grid.
func (g *grid) update(s vt.Screen) {
	next := g.revision + 1
	dirty := s.Dirty
	if s.Cols != g.cols || s.Rows != len(g.lines) {
		g.cols, g.lines, g.resized = s.Cols, make([]gridLine, s.Rows), next
		dirty = nil
		for y := range s.Rows {
			dirty = append(dirty, y)
		}
		g.revision = next
	}
	for _, y := range dirty {
		cells := wireCells(s.Lines[y], g.cols)
		if !slices.Equal(cells, g.lines[y].cells) {
			g.lines[y] = gridLine{cells, next}
			g.revision = next
		}
	}
	if st := wireStatus(s); st != g.status {
		g.status, g.revision = st, next
	}
}

// since returns the frame that brings a client from revision base to now, nil
// if it is up to date.
func (g *grid) since(pane string, base uint64, delta bool) *proto.Screen {
	if g.revision == 0 || g.revision == base {
		return nil
	}
	f := &proto.Screen{
		Pane: pane, Revision: g.revision,
		Cols: uint16(g.cols), Rows: uint16(len(g.lines)), Status: g.status,
	}
	if !delta || base < g.resized {
		f.Cells = make([]proto.Cell, 0, g.cols*len(g.lines))
		for _, l := range g.lines {
			f.Cells = append(f.Cells, l.cells...)
		}
		return f
	}
	f.Delta, f.Base = true, base
	for y, l := range g.lines {
		if l.revision > base {
			f.Lines = append(f.Lines, proto.Line{Y: uint16(y), Cells: l.cells})
		}
	}
	return f
}

// frame returns what a client is missing of the screen and of the places of
// its images, nil for nothing.
func (p *pane) frame(sh *shown, can proto.Agreed) (*proto.Screen, *proto.Placements) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.emu != nil && !p.held() && !p.refresh() {
		return nil, nil
	}
	f := p.grid.since(string(p.id), sh.revision, can.Has(proto.CapScreenDelta))
	if p.grid.revision == 0 || !can.Has(proto.CapScreenImages) {
		return f, nil
	}
	return f, p.placements(&sh.images, sh.revision == 0)
}

var wireShapes = map[vt.CursorShape]proto.CursorShape{
	vt.CursorBlock: proto.CursorBlock, vt.CursorBar: proto.CursorBar,
	vt.CursorUnderline: proto.CursorUnderline, vt.CursorBlockHollow: proto.CursorHollow,
}

// refresh brings the grid up to date with the emulator, which must exist. It
// reports whether that worked. The caller holds p.mu.
func (p *pane) refresh() bool {
	if !p.dirty {
		return true
	}
	_, ok := p.look()
	return ok
}

// look reads the screen, and takes it into the grid as refresh does.
func (p *pane) look() (vt.Screen, bool) {
	s, err := p.emu.Screen()
	if err != nil || s.Cols == 0 || s.Rows == 0 {
		p.s.log.Warn("reading a screen failed", "pane", p.id, "err", err)
		p.grid.cols = 0 // some changes may be lost: read all lines next time
		return s, false
	}
	p.dirty = false
	copyCursor(p.emu, &s)
	p.grid.update(s)
	p.readImages(s.Images)
	return s, true
}

func wireCursor(s vt.Screen) proto.Cursor {
	c := s.Cursor
	if !c.InView || c.X < 0 || c.Y < 0 || c.X >= s.Cols || c.Y >= s.Rows {
		return proto.Cursor{}
	}
	return proto.Cursor{
		X: uint16(c.X), Y: uint16(c.Y), Visible: c.Visible, Blinking: c.Blinking, Shape: wireShapes[c.Shape],
	}
}

func wireStatus(s vt.Screen) proto.Status {
	out := proto.Status{
		Cursor: wireCursor(s),
		Scroll: proto.Scroll{
			Offset: uint32(s.Scroll.OffsetFromBottom),
			Total:  uint32(s.Scroll.MaxOffset + s.Scroll.Rows),
		},
	}
	switch {
	case s.Modes.MouseMotion:
		out.Mouse = proto.MouseMotion
	case s.Modes.Mouse:
		out.Mouse = proto.MouseButtons
	}
	out.MousePixels = out.Mouse != proto.MouseOff && s.Modes.MousePixels
	out.AllKeys = s.Modes.AllKeys
	if s.Selected {
		out.Selection = proto.Selection{
			Active: true,
			StartX: uint16(s.SelStart.Col), StartY: uint16(s.SelStart.Row),
			EndX: uint16(s.SelEnd.Col), EndY: uint16(s.SelEnd.Row),
		}
	}
	return out
}

func wireCells(line []vt.Cell, cols int) []proto.Cell {
	out := make([]proto.Cell, cols)
	for x := range min(cols, len(line)) {
		out[x] = wireCell(&line[x])
	}
	return out
}

var wireAttrs = []struct {
	from vt.Attr
	to   uint16
}{
	{vt.AttrBold, proto.AttrBold}, {vt.AttrFaint, proto.AttrFaint}, {vt.AttrItalic, proto.AttrItalic},
	{vt.AttrBlink, proto.AttrBlink}, {vt.AttrInverse, proto.AttrInverse},
	{vt.AttrInvisible, proto.AttrInvisible}, {vt.AttrStrikethrough, proto.AttrStrike},
	{vt.AttrFound, proto.AttrMatch}, {vt.AttrCurrent, proto.AttrCurrentMatch},
}

func wireCell(c *vt.Cell) proto.Cell {
	out := proto.Cell{Text: truncate(c.Text, proto.MaxCellText), Fg: wireColor(c.Fg), Bg: wireColor(c.Bg)}
	for _, a := range wireAttrs {
		if c.Attr&a.from != 0 {
			out.Attrs |= a.to
		}
	}
	if c.Underline != vt.UnderlineNone {
		out.Attrs |= proto.AttrUnderline
		out.Underline = proto.UnderlineStyle(c.Underline) // same numbers, pinned by a test
		out.UnderlineColor = wireColor(c.UnderlineColor)
	}
	if c.Width == 2 {
		out.Attrs |= proto.AttrWide
	}
	out.Link = wireLink(c.Link)
	return out
}

// wireLink escapes what is not ASCII and drops an address a client would not
// take.
func wireLink(url string) string {
	if url == "" || len(url) > proto.MaxLinkLen || strings.ContainsFunc(url, unicode.IsControl) {
		return ""
	}
	if !proto.SafeLink(url) {
		var b strings.Builder
		for i := range len(url) {
			if url[i] < 0x80 {
				b.WriteByte(url[i])
			} else {
				fmt.Fprintf(&b, "%%%02X", url[i])
			}
		}
		url = b.String()
	}
	if !proto.SafeLink(url) {
		return ""
	}
	return url
}

func wireColor(c vt.Color) proto.Color {
	switch c.Kind {
	case vt.ColorPalette:
		return proto.Color{Kind: proto.ColorIndexed, A: c.Index}
	case vt.ColorRGB:
		return proto.Color{Kind: proto.ColorRGB, A: c.RGB.R, B: c.RGB.G, C: c.RGB.B}
	}
	return proto.Color{}
}

// shortenText cuts the text of every cell to one character and drops the
// underlines and links, so that a frame of up to maxArea cells always fits. Only screens
// full of long clusters need it.
func shortenText(f *proto.Screen) {
	cut := func(cells []proto.Cell) []proto.Cell {
		cells = slices.Clone(cells) // the grid shares them
		for i := range cells {
			cells[i].Attrs &^= proto.AttrUnderline
			cells[i].Underline, cells[i].UnderlineColor, cells[i].Link = 0, proto.Color{}, ""
			if len(cells[i].Text) > utf8.UTFMax {
				_, n := utf8.DecodeRuneInString(cells[i].Text)
				cells[i].Text = cells[i].Text[:n]
			}
		}
		return cells
	}
	f.Cells = cut(f.Cells)
	for i := range f.Lines {
		f.Lines[i].Cells = cut(f.Lines[i].Cells)
	}
}
