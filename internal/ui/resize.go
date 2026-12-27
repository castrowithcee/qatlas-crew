package ui

import (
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

// resizeTowards moves a border of the active group to that side: the one on its
// right or lower edge, else the other one.
func resizeTowards(direction string) func(*Model) {
	return func(m *Model) {
		sp, _ := m.client.Tab()
		side, by := api.Right, resizeStep
		if direction == api.Up || direction == api.Down {
			side = api.Down
		}
		if direction == api.Left || direction == api.Up {
			by = -by
		}
		b, ok := borderOf(sp, m.client.Stack(), side)
		if !ok {
			return
		}
		room := b.Area.W
		if side == api.Down {
			room = b.Area.H
		}
		ratio := float64(b.Pos-origin(b))/float64(max(room, 1)) + by
		ratio = min(max(ratio, 0), 1) // the server keeps both groups visible
		m.client.Act(api.MethodStackResize, api.StackRatio{Stack: b.Stack, Side: side, Ratio: ratio})
	}
}

// borderOf finds the border of a group that runs across side, the far one first.
// There is none while a group shows alone.
func borderOf(sp *state.Space, stack state.ID, side string) (found state.Border, ok bool) {
	var at state.Rect
	for _, st := range sp.Stacks() {
		if st.ID == stack {
			at = st.Rect
		}
	}
	for _, b := range sp.Borders() {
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
