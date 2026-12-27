package ui

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// borderGesture drags a border; a double click evens out its row.
func (m *Model) borderGesture(b state.Border, g Gesture) {
	if g.Kind != DoubleClick || g.Button != Left {
		m.dragBorder(b, g)
		return
	}
	side := api.Right
	if b.Side == state.Down {
		side = api.Down
	}
	m.client.Act(api.MethodPaneEven, api.PaneEven{Pane: b.Pane, Side: side})
}

func (m *Model) dragBorder(b state.Border, g Gesture) {
	area := within(m.layout().panes, b.Area)
	at, start, from, room, side := g.X, g.StartX, area.X, area.Width, api.Right
	if b.Side == state.Down {
		at, start, from, room, side = g.Y, g.StartY, area.Y, area.Height, api.Down
	}
	switch g.Kind {
	case DragStart:
		m.drag.grab = start - (from + b.Pos - origin(b))
		m.drag.last = api.PaneRatio{}
	case DragMove, DragEnd:
	default:
		return
	}
	ratio := float64(at-m.drag.grab-from) / float64(max(room, 1))
	next := api.PaneRatio{Pane: b.Pane, Side: side, Ratio: min(max(ratio, 0), 1)}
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
	if r := m.drag.ratio; r != nil {
		m.drag.ratio, m.drag.sentAt = nil, m.now()
		m.client.SendLatest("ratio", api.MethodPaneRatio, *r)
	}
}
