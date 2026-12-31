package ui

import (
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
	tab          *state.Tab // nil for a popup
	outer, inner Rect
	framed       bool // has a border, a popup draws its own
	zooms        bool // there are other groups to hide
	focused      bool
	screen       *proto.Screen // nil until the first one arrives
	bar          Rect          // the scrollbar, empty if there is none
	// skip are the rows of the screen above the view and most how many there can be, see lift. Both are 0 without the
	// window of a prompt below the pane.
	skip, most int
	prompt     *promptWindow // which takes a part of its room, nil for none
}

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

// tileOf places the pane of the tab of a group. The tab may have the size of
// another client, and the screen that of another place, so neither need fit.
func (m *Model) tileOf(g group) tile {
	id, full := g.tab.Terminal(), state.Rect{W: g.tab.Cols, H: g.tab.Rows}
	sp := m.space()
	return tile{
		id: id, tab: g.tab, outer: within(g.at, full), inner: within(g.at, m.client.Framing().Inner(full)),
		framed: m.client.Framing().Framed(), zooms: sp != nil && len(sp.Stacks()) > 1 && !m.narrow(),
		focused: id == m.keyPane(), screen: m.client.Screen(id),
	}
}

// drawPanes draws the panes of all groups and returns them.
func (m *Model) drawPanes(c *canvas, l layout) (out []tile) {
	out = m.tiles(l)
	for _, t := range out {
		if t.framed {
			m.drawFrame(c, t)
		}
	}
	for _, t := range out {
		info := m.client.Pane(t.id)
		switch {
		case info.Status == api.StatusFailed:
			m.drawFailed(c, t, info)
		case t.screen != nil:
			c.ownFiles = m.findsPaths()
			drawScreen(c, t)
			c.ownFiles = false
			m.colorPaths(c, t)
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
