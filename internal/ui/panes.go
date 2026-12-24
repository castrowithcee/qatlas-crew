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
	outer, inner Rect
	framed       bool
	focused      bool
	screen       *proto.Screen // nil until the first one arrives
	bar          Rect          // the scrollbar, empty if there is none
}

// button is an action on the frame of the focused pane.
type button struct {
	symbol string
	action string
}

var frameButtons = []button{
	{"│", actSplitRight}, {"─", actSplitDown}, {"□", actZoom}, {"×", actClosePane},
}

const (
	buttonWidth = 3
	// minButtonFrame is the width from which a frame has buttons.
	minButtonFrame = 24
)

func within(area Rect, r state.Rect) Rect { return Rect{area.X + r.X, area.Y + r.Y, r.W, r.H} }

// tiles places the panes of the active tab in area. The tab may have the size
// of another client, so they need not fit.
func (m *Model) tiles(area Rect) []tile {
	_, tab := m.client.Tab()
	if tab == nil {
		return nil
	}
	var out []tile
	for _, at := range tab.Layout() {
		room := tab.Inner(at.Rect)
		t := tile{
			id: at.Pane, outer: within(area, at.Rect), inner: within(area, room), framed: room != at.Rect,
			focused: at.Pane == m.client.Focused(), screen: m.client.Screen(at.Pane),
		}
		if s := t.screen; s != nil && int(s.Cols) < t.inner.Width && newScrollbar(s, t.inner.Height).hidden > 0 {
			t.bar = Rect{t.inner.X + t.inner.Width - 1, t.inner.Y, 1, t.inner.Height}
		}
		out = append(out, t)
	}
	return out
}

func (m *Model) drawPanes(c *canvas, tiles []tile) {
	_, tab := m.client.Tab()
	for _, t := range tiles {
		info := m.client.Pane(t.id)
		if t.framed {
			title := info.Title
			if p := tab.Pane(t.id); p != nil && p.Name != "" {
				title = p.Name
			}
			if r := info.Reported; r != nil && r.Title != "" {
				title = r.Title
			}
			drawFrame(c, t, clean(title, false))
		}
		switch {
		case info.Status == api.StatusFailed:
			m.drawFailed(c, t, info)
		case t.screen != nil:
			drawScreen(c, t)
			m.underlineLink(c, t)
		}
	}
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

func drawFrame(c *canvas, t tile, title string) {
	r, style := t.outer, look.Current().Frame
	if t.focused {
		style = look.Current().Focus
	}
	drawBox(c, r, style)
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
	if !t.framed || !t.focused || t.outer.Width < minButtonFrame {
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
	for y := range min(int(s.Rows), t.inner.Height) {
		c.row(t.inner.X, t.inner.Y+y, t.inner.Width, s.Cells[y*cols:(y+1)*cols], selectedIn(s.Selection, y))
	}
	if t.bar.Width > 0 {
		newScrollbar(s, t.bar.Height).draw(c, t.bar.X, t.bar.Y, t.focused)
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
