package ui

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// borderGesture drags a border; a double click evens out its row.
func (m *Model) borderGesture(t target, g Gesture) {
	b := t.border
	if g.Kind != DoubleClick || g.Button != Left {
		m.dragBorder(b, t.room, g)
		return
	}
	side := api.Right
	if b.Side == state.Down {
		side = api.Down
	}
	if b.Stack != "" {
		m.client.Act(api.MethodStackEven, api.StackEven{Stack: b.Stack, Side: side})
		return
	}
	m.client.Act(api.MethodPaneEven, api.PaneEven{Pane: b.Pane, Side: side})
}

// borderRatio is an api.PaneRatio, or with stack an api.StackRatio.
type borderRatio struct {
	pane, stack state.ID
	side        string
	ratio       float64
}

// dragBorder moves the border of a split, which has area on the screen.
func (m *Model) dragBorder(b state.Border, area Rect, g Gesture) {
	at, start, from, room, side := g.X, g.StartX, area.X, area.Width, api.Right
	if b.Side == state.Down {
		at, start, from, room, side = g.Y, g.StartY, area.Y, area.Height, api.Down
	}
	switch g.Kind {
	case DragStart:
		m.drag.grab = start - (from + b.Pos - origin(b))
		m.drag.last = borderRatio{}
	case DragMove, DragEnd:
	default:
		return
	}
	ratio := float64(at-m.drag.grab-from) / float64(max(room, 1))
	next := borderRatio{b.Pane, b.Stack, side, min(max(ratio, 0), 1)}
	if next != m.drag.last {
		m.drag.last, m.drag.ratio = next, &next
	}
	if g.Kind == DragEnd || m.now().Sub(m.drag.sentAt) >= ratioInterval {
		m.sendRatio()
	}
}

// origin is where the split of a border starts, on its own axis.
func origin(b state.Border) int {
	if b.Side == state.Down {
		return b.Area.Y
	}
	return b.Area.X
}

func (m *Model) sendRatio() {
	r := m.drag.ratio
	if r == nil {
		return
	}
	m.drag.ratio, m.drag.sentAt = nil, m.now()
	if r.stack != "" {
		m.client.SendLatest("ratio", api.MethodStackResize, api.StackRatio{Stack: r.stack, Side: r.side, Ratio: r.ratio})
		return
	}
	m.client.SendLatest("ratio", api.MethodPaneRatio, api.PaneRatio{Pane: r.pane, Side: r.side, Ratio: r.ratio})
}
