package ui

import (
	"math"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// resizeStep is by how much of a split a key moves its border.
const resizeStep = 0.05

var resizeKeys = map[string]string{
	"h": api.Left, "j": api.Down, "k": api.Up, "l": api.Right,
	"left": api.Left, "down": api.Down, "up": api.Up, "right": api.Right,
}

func (m *Model) resizeKey(name string) {
	if side, ok := resizeKeys[name]; ok {
		m.client.Ordered(func() { resizeTowards(side)(m) })
		return
	}
	t, ok := m.keymap().Prefixed(name)
	if direct, isDirect := m.keymap().Direct(name); isDirect {
		t, ok = direct, true
	}
	if name == "esc" || name == "enter" || ok && t.Action == "resize_mode" {
		m.leaveMode()
	}
}

// resizeTowards moves a border of the focused pane to that side: the one on its
// right or lower edge, else the other one.
func resizeTowards(direction string) func(*Model) {
	return func(m *Model) {
		_, tab := m.client.Tab()
		side, by := api.Right, resizeStep
		if direction == api.Up || direction == api.Down {
			side = api.Down
		}
		if direction == api.Left || direction == api.Up {
			by = -by
		}
		b, ok := borderOf(tab, m.client.Focused(), side)
		if !ok {
			return
		}
		room := b.Area.W
		if side == api.Down {
			room = b.Area.H
		}
		ratio := float64(b.Pos-origin(b))/float64(max(room, 1)) + by
		ratio = math.Min(state.MaxRatio, math.Max(state.MinRatio, ratio))
		m.client.Act(api.MethodPaneRatio, api.PaneRatio{Pane: b.Pane, Side: side, Ratio: ratio})
	}
}

// borderOf finds the border of a pane that runs across side, the far one first.
func borderOf(tab *state.Tab, pane state.ID, side string) (found state.Border, ok bool) {
	var at state.Rect
	for _, p := range tab.Layout() {
		if p.Pane == pane {
			at = p.Rect
		}
	}
	for _, b := range tab.Borders() {
		near, far := at.X, at.X+at.W
		within := at.Y >= b.Area.Y && at.Y+at.H <= b.Area.Y+b.Area.H
		if side == api.Down {
			near, far = at.Y, at.Y+at.H
			within = at.X >= b.Area.X && at.X+at.W <= b.Area.X+b.Area.W
		}
		if (b.Side == state.Down) != (side == api.Down) || !within {
			continue
		}
		if b.Pos == far {
			return b, true
		}
		if b.Pos == near {
			found, ok = b, true
		}
	}
	return found, ok
}
