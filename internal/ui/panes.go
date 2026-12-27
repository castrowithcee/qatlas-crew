package ui

import (
	"slices"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// tile is a pane where it shows on the screen.
type tile struct {
	id           state.ID
	outer, inner Rect
	sides        state.Sides // those with a border
	focused      bool
	screen       *proto.Screen // nil until the first one arrives
	bar          Rect          // the scrollbar, empty if there is none
	// skip are the rows of the screen above the view and most how many there can be, see lift. Both are 0 without the
	// window of a prompt below the pane.
	skip, most int
	prompt     *promptWindow // which takes a part of its room, nil for none
}

// button is an action on the frame of the focused pane.
type button struct {
	symbol string
	action string
}

var frameButtons = []button{{"□", actZoom}, {"×", actClosePane}}

const (
	buttonWidth = 3
	// minButtonFrame is the width from which a frame has buttons.
	minButtonFrame = 24
)

func within(area Rect, r state.Rect) Rect { return Rect{area.X + r.X, area.Y + r.Y, r.W, r.H} }

// tiles are the panes of all groups on the screen, with room for the windows of their prompts.
func (m *Model) tiles(l layout) []tile {
	out, _ := m.fitPrompts(l)
	for i := range out {
		t := &out[i]
		if s := t.screen; s != nil && int(s.Cols) < t.inner.Width && newScrollbar(*t, t.inner.Height).hidden > 0 {
			t.bar = Rect{t.inner.X + t.inner.Width - 1, t.inner.Y, 1, t.inner.Height}
		}
	}
	return out
}

// frames places the panes of the tab of a group. It may have the size of
// another client, so they need not fit.
func (m *Model) frames(g group) []tile {
	if g.tab == nil {
		return nil
	}
	var out []tile
	for _, at := range g.tab.Frames(m.client.Framing()) {
		out = append(out, tile{
			id: at.Pane, outer: within(g.at, at.Rect), inner: within(g.at, at.Inner), sides: at.Sides,
			focused: at.Pane == m.client.Focused(), screen: m.client.Screen(at.Pane),
		})
	}
	return out
}

// drawPanes draws the panes of all groups and returns them.
func (m *Model) drawPanes(c *canvas, l layout) (out []tile) {
	out = m.tiles(l)
	for _, g := range l.groups {
		if g.tab != nil {
			m.drawBorders(c, g, slices.DeleteFunc(slices.Clone(out), func(t tile) bool { return g.tab.Pane(t.id) == nil }))
		}
	}
	for _, t := range out {
		info := m.client.Pane(t.id)
		switch {
		case info.Status == api.StatusFailed:
			m.drawFailed(c, t, info)
		case t.screen != nil:
			drawScreen(c, t)
			m.underlineLink(c, t)
		}
	}
	return out
}

// retryWidth is that of the button that starts a failed program again.
const (
	retryKey   = " enter"
	retryLabel = " Try again "
	retryWidth = len(retryKey) + len(retryLabel)
)

// failure is the text of a failed pane.
func failure(info api.Pane) string { return "This program could not start: " + clean(info.Error, true) }

// retryButton is below the text of a failed pane, over its end if there is no
// room.
func (m *Model) retryButton(t tile, info api.Pane) Rect {
	if info.Status != api.StatusFailed || !info.Retry || t.inner.Width <= 0 || t.inner.Height <= 0 {
		return Rect{}
	}
	lines := strings.Count(m.method.Wrap(failure(info), t.inner.Width, ""), "\n") + 1
	return Rect{t.inner.X, t.inner.Y + min(lines+1, t.inner.Height-1), min(retryWidth, t.inner.Width), 1}
}

func (m *Model) drawFailed(c *canvas, t tile, info api.Pane) {
	drawMessage(c, t.inner, failure(info))
	if r := m.retryButton(t, info); r.Width > 0 {
		used := c.text(r.X, r.Y, r.Width, retryKey, look.Current().ButtonKey)
		c.text(r.X+used, r.Y, r.Width-used, retryLabel, look.Current().Button)
	}
}

func drawBox(c *canvas, r Rect, style uv.Style) {
	set := func(x, y int, s string) { c.SetCell(x, y, &uv.Cell{Content: s, Width: 1, Style: style}) }
	right, bottom := r.X+r.Width-1, r.Y+r.Height-1
	for x := r.X + 1; x < right; x++ {
		set(x, r.Y, "─")
		set(x, bottom, "─")
	}
	for y := r.Y + 1; y < bottom; y++ {
		set(r.X, y, "│")
		set(right, y, "│")
	}
	set(r.X, r.Y, "┌")
	set(right, r.Y, "┐")
	set(r.X, bottom, "└")
	set(right, bottom, "┘")
}

// drawFrame draws a box with the title and the buttons of a tile in its upper line.
func drawFrame(c *canvas, t tile, title string) {
	style := look.Current().Frame
	if t.focused {
		style = look.Current().Focus
	}
	drawBox(c, t.outer, style)
	drawHeader(c, t, title, style)
}

func drawHeader(c *canvas, t tile, title string, style uv.Style) {
	r := t.outer
	if t.focused {
		style.Attrs = uv.AttrBold
	}
	room := r.Width - 4
	buttons := t.buttons()
	if len(buttons) > 0 {
		room = buttons[0].Rect.X - r.X - 4
		c.SetCell(buttons[0].Rect.X-1, r.Y, &uv.EmptyCell)
		for i, b := range frameButtons {
			c.text(buttons[i].Rect.X, r.Y, buttonWidth, " "+b.symbol+" ", look.Current().Button)
		}
	}
	if title = strings.TrimSpace(title); title != "" && room > 0 {
		c.SetCell(r.X+1, r.Y, &uv.EmptyCell)
		used := c.text(r.X+2, r.Y, room, title, style)
		c.SetCell(r.X+2+used, r.Y, &uv.EmptyCell)
	}
}

// buttons returns the areas of frameButtons, none if the pane has none.
func (t tile) buttons() []Surface {
	if t.sides&state.SideTop == 0 || !t.focused || t.outer.Width < minButtonFrame {
		return nil
	}
	var out []Surface
	x := t.outer.X + t.outer.Width - 1 - len(frameButtons)*buttonWidth
	for i, b := range frameButtons {
		out = append(out, Surface{ID: "button:" + b.action, Rect: Rect{x + i*buttonWidth, t.outer.Y, buttonWidth, 1}})
	}
	return out
}

func drawScreen(c *canvas, t tile) {
	s := t.screen
	cols := int(s.Cols)
	for y := range rows(t) {
		row := y + t.skip
		c.row(t.inner.X, t.inner.Y+y, t.inner.Width, s.Cells[row*cols:(row+1)*cols], selectedIn(s.Selection, row))
	}
	if t.bar.Width > 0 {
		newScrollbar(t, t.bar.Height).draw(c, t.bar.X, t.bar.Y, t.focused)
	}
}

func notSelected(int) bool { return false }

// selectedIn tells which columns of row y are selected.
func selectedIn(s proto.Selection, y int) func(int) bool {
	if !s.Active || y < int(s.StartY) || y > int(s.EndY) {
		return notSelected
	}
	return func(x int) bool {
		return (y > int(s.StartY) || x >= int(s.StartX)) && (y < int(s.EndY) || x <= int(s.EndX))
	}
}

func drawMessage(c *canvas, r Rect, text string) {
	if r.Width <= 0 {
		return
	}
	for i, line := range strings.Split(c.width.Wrap(text, r.Width, ""), "\n") {
		if i >= r.Height {
			return
		}
		c.text(r.X, r.Y+i, r.Width, line, uv.Style{})
	}
}
