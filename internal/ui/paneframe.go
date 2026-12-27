// The lines between panes, their junctions and where a border is dragged follow render_pane_borders of herdr
// (src/ui/panes.rs) and split_hit_rect (src/server/client_shell.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// borderCell are the directions in which the line of a cell runs.
type borderCell uint8

const (
	lineUp borderCell = 1 << iota
	lineDown
	lineLeft
	lineRight
)

var lineSymbols = [16]string{
	lineUp: "│", lineDown: "│", lineUp | lineDown: "│",
	lineLeft: "─", lineRight: "─", lineLeft | lineRight: "─",
	lineDown | lineRight: "┌", lineDown | lineLeft: "┐", lineUp | lineRight: "└", lineUp | lineLeft: "┘",
	lineUp | lineDown | lineRight: "├", lineUp | lineDown | lineLeft: "┤",
	lineDown | lineLeft | lineRight: "┬", lineUp | lineLeft | lineRight: "┴",
	lineUp | lineDown | lineLeft | lineRight: "┼",
}

type point struct{ x, y int }

type borderCells map[point]borderCell

// line adds n cells from p on, going right if across and down if not.
func (cells borderCells) line(p point, n int, across bool) {
	back, on := lineUp, lineDown
	if across {
		back, on = lineLeft, lineRight
	}
	for i := range n {
		at := point{p.x, p.y + i}
		if across {
			at = point{p.x + i, p.y}
		}
		var c borderCell
		if i > 0 {
			c |= back
		}
		if i < n-1 {
			c |= on
		}
		cells[at] |= c
	}
}

func (cells borderCells) add(t tile) {
	r := t.outer
	if r.Width <= 0 || r.Height <= 0 {
		return
	}
	if t.sides&state.SideTop != 0 {
		cells.line(point{r.X, r.Y}, r.Width, true)
	}
	if t.sides&state.SideBottom != 0 {
		cells.line(point{r.X, r.Y + r.Height - 1}, r.Width, true)
	}
	if t.sides&state.SideLeft != 0 {
		cells.line(point{r.X, r.Y}, r.Height, false)
	}
	if t.sides&state.SideRight != 0 {
		cells.line(point{r.X + r.Width - 1, r.Y}, r.Height, false)
	}
}

// join connects the shared line of a split, at, with the lines that run into it. The line runs from along for
// length cells and one beyond, where it may meet the next one.
func (cells borderCells) join(at func(i int) point, length int, back, on, in, out borderCell) {
	for i := range length + 1 {
		p := at(i)
		if _, ok := cells[p]; !ok {
			continue
		}
		var c borderCell
		if i > 0 {
			c |= back
		}
		if i < length-1 {
			c |= on
		}
		// Across the line: a neighbor on one side that runs the other way.
		dx, dy := 0, 0
		if in == lineLeft {
			dx = 1
		} else {
			dy = 1
		}
		if cells[point{p.x - dx, p.y - dy}]&(in|out) != 0 {
			c |= in
		}
		if cells[point{p.x + dx, p.y + dy}]&(in|out) != 0 {
			c |= out
		}
		cells[p] |= c
	}
}

// touches reports whether the cell belongs to the border of the tile. Without gaps the line to the right and
// below is that of the neighbor.
func touches(p point, t tile, gaps bool) bool {
	r := t.outer
	right, bottom := r.X+r.Width-1, r.Y+r.Height-1
	if !gaps {
		right, bottom = right+1, bottom+1
	}
	inRows, inCols := p.y >= r.Y && p.y <= bottom, p.x >= r.X && p.x <= right
	own := inRows && (p.x == r.X || p.x == r.X+r.Width-1) || inCols && (p.y == r.Y || p.y == r.Y+r.Height-1)
	return own || !gaps && (inRows && p.x == right || inCols && p.y == bottom)
}

// drawBorders draws the lines of all panes and names them in their upper one.
func (m *Model) drawBorders(c *canvas, tiles []tile) {
	_, tab := m.client.Tab()
	typed := m.prompt() == nil // else the window of the prompt stands out
	cells := borderCells{}
	var focused *tile
	for i, t := range tiles {
		cells.add(t)
		if t.focused && typed {
			focused = &tiles[i]
		}
	}
	if len(cells) == 0 {
		return
	}
	framing := m.client.Framing()
	if framing.NoGaps {
		m.joinSplits(cells, tab)
	}
	for p, cell := range cells {
		style := look.Current().Frame
		if focused != nil && touches(p, *focused, !framing.NoGaps) {
			style = look.Current().Focus
		}
		if symbol := lineSymbols[cell]; symbol != "" {
			c.SetCell(p.x, p.y, &uv.Cell{Content: symbol, Width: 1, Style: style})
		}
	}
	for _, t := range tiles {
		if t.sides&state.SideTop == 0 {
			continue
		}
		style := look.Current().Frame
		if t.focused && typed {
			style = look.Current().Focus
		}
		drawHeader(c, t, m.paneTitle(tab, t.id), style)
	}
}

func (m *Model) joinSplits(cells borderCells, tab *state.Tab) {
	area := m.layout().panes
	for _, b := range tab.Borders() {
		r := within(area, b.Area)
		if b.Side == state.Right {
			x := area.X + b.Pos
			cells.join(func(i int) point { return point{x, r.Y + i} }, r.Height, lineUp, lineDown, lineLeft, lineRight)
		} else {
			y := area.Y + b.Pos
			cells.join(func(i int) point { return point{r.X + i, y} }, r.Width, lineLeft, lineRight, lineUp, lineDown)
		}
	}
}

// paneSettings are the settings of the panes in effect.
func (m *Model) paneSettings() config.PaneSettings {
	if m.side.Panes == nil {
		return config.DefaultPanes()
	}
	return m.side.Panes()
}

// paneTitle names a pane: the title a script reported, else the name a person gave it, else its agent with the folder unless that is turned off,
// else the title of its program.
func (m *Model) paneTitle(tab *state.Tab, id state.ID) string {
	info := m.client.Pane(id)
	title := info.Title
	if info.Agent != "" && m.paneSettings().AgentLabels {
		title = info.Agent
		if r := info.Reported; r != nil && r.DisplayAgent != "" {
			title = r.DisplayAgent
		}
		if info.Dir != "" {
			title += " · " + m.tilde(info.Dir)
		}
	}
	if p := tab.Pane(id); p != nil && p.Name != "" {
		title = p.Name
	}
	if r := info.Reported; r != nil && r.Title != "" {
		title = r.Title
	}
	return clean(title, false)
}

// borderRect is where the border of a split is dragged: the two lines that meet there, the one line they
// share or the blank column between panes. ok is false if nothing shows there.
func borderRect(area Rect, b state.Border, f state.Framing) (Rect, bool) {
	off := f.Borders == state.FrameOff
	if off && f.NoGaps {
		return Rect{}, false
	}
	from, size := b.Pos-1, 2
	switch {
	case off:
		size = 1
	case f.NoGaps:
		from, size = b.Pos, 1
	}
	r := within(area, b.Area)
	if b.Side == state.Right {
		return Rect{area.X + from, r.Y, size, r.Height}, true
	}
	return Rect{r.X, area.Y + from, r.Width, size}, true
}
