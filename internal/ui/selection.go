// Selecting with the mouse follows herdr (src/client/shell/mouse.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"encoding/json"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// autoscrollInterval is how often a selection held at an edge takes in one
	// more row.
	autoscrollInterval = 30 * time.Millisecond
	// wordHighlight is how long a double-clicked word stays marked after it was
	// copied.
	wordHighlight = 500 * time.Millisecond
)

type (
	// timerMsg is the end of a wait the model asked for.
	timerMsg      interface{ fire(*Model) }
	autoscrollMsg struct{}
	unmarkMsg     struct{ n int }
)

// marking is the selection the user made with the mouse.
type marking struct {
	pane     state.ID // empty if there is none
	dragging bool
	x, y     int // the pointer in cells of the pane, which may be outside it
	ticking  bool
	n        int // counts selections, so that a late wait leaves a newer one alone
}

func (autoscrollMsg) fire(m *Model) {
	m.mark.ticking = false
	t, by := m.edge()
	if by == 0 {
		return
	}
	m.scrollSelection(t, sign(by))
}

func (u unmarkMsg) fire(m *Model) {
	if u.n == m.mark.n {
		m.clearSelection()
	}
}

func (m *Model) clearSelection() {
	if id := m.mark.pane; id != "" {
		m.client.Flush("select")
		m.client.Send(api.MethodPaneSelectClear, api.Target{ID: id})
	}
	m.mark = marking{n: m.mark.n + 1, ticking: m.mark.ticking}
}

func (m *Model) dropDrag() {
	if m.mark.dragging {
		m.clearSelection()
	}
}

// cancelDrag abandons a drag that selects.
func (m *Model) cancelDrag() {
	if !m.mark.dragging {
		return
	}
	for _, g := range m.router.Cancel() {
		m.gesture(g)
	}
}

// copyKept copies a selection that was kept, on ctrl+c or cmd+c, and reports whether it did. Every
// other key drops the selection and goes on.
func (m *Model) copyKept(k tea.Key) bool {
	if k.Code != 'c' && k.Code != 'C' || k.Mod != tea.ModCtrl && k.Mod != tea.ModSuper ||
		m.mouseSettings().CopyOnSelect || !m.keepsSelection() {
		return false
	}
	m.copySelection(m.mark.pane)
	m.clearSelection()
	return true
}

// keepsSelection reports a selection that stays after the release, in a pane in view that has the keys.
func (m *Model) keepsSelection() bool {
	if m.mark.pane == "" || m.mark.dragging || m.prefix || m.pop != nil || m.float != nil || m.prompt != nil ||
		m.picker != nil || m.rename != nil || m.mode.kind != noMode || m.areaHasKeys() {
		return false
	}
	return slices.ContainsFunc(m.tiles(m.layout().panes), func(t tile) bool { return t.id == m.mark.pane })
}

// selecting handles the left button in a pane whose program does not take it.
func (m *Model) selecting(t tile, g Gesture) {
	if g.Button != Left || t.screen == nil {
		return
	}
	switch g.Kind {
	case DoubleClick:
		m.clearSelection()
		m.mark.pane = t.id
		m.selectWord(cell(t, g.LX, g.LY))
		if !m.mouseSettings().CopyOnSelect {
			return
		}
		m.copySelection(t.id)
		n := m.mark.n
		m.later = append(m.later, m.after(wordHighlight, func(time.Time) tea.Msg { return unmarkMsg{n} }))
	case DragStart:
		m.clearSelection()
		m.mark.pane, m.mark.dragging = t.id, true
		if from := cell(t, g.StartX-t.inner.X, g.StartY-t.inner.Y); g.Double {
			m.selectWord(from)
		} else {
			m.client.Send(api.MethodPaneSelectBegin, api.PaneSelectBegin{PaneCell: from, Drag: true})
		}
		m.dragSelection(t, g.LX, g.LY)
	case DragMove:
		if m.mark.dragging {
			m.dragSelection(t, g.LX, g.LY)
		}
	case DragEnd:
		if m.mark.dragging {
			m.dragSelection(t, g.LX, g.LY)
			m.release(t)
		}
	case DragCancel:
		m.clearSelection()
	}
}

// release ends a drag that selects: it copies, or keeps the selection for ctrl+c.
func (m *Model) release(t tile) {
	if !m.mouseSettings().CopyOnSelect {
		m.client.Flush("select")
		m.mark.dragging = false
		return
	}
	m.copySelection(t.id)
	m.clearSelection()
}

// selectWord starts a selection by words, which outlives changes of its text.
func (m *Model) selectWord(at api.PaneCell) {
	m.client.Send(api.MethodPaneSelectWord, api.PaneSelectWord{PaneCell: at, Drag: true})
}

// cell is the cell of a pane's screen closest to a position.
func cell(t tile, x, y int) api.PaneCell {
	return api.PaneCell{
		Pane: t.id,
		Col:  min(max(x, 0), max(min(int(t.screen.Cols), t.inner.Width)-1, 0)),
		Row:  min(max(y, 0), max(rows(t)-1, 0)),
	}
}

func rows(t tile) int { return min(int(t.screen.Rows), t.inner.Height) }

// dragSelection takes the selection to the pointer. Beyond an edge it scrolls
// there at once, faster the further out the pointer is.
func (m *Model) dragSelection(t tile, x, y int) {
	m.mark.x, m.mark.y = x, y
	beyond := 0
	switch {
	case y < 0:
		beyond = y
	case y >= rows(t):
		beyond = y - rows(t) + 1
	}
	if beyond != 0 {
		m.scrollSelection(t, sign(beyond)*min(max(3*abs(beyond), 3), 15))
		return
	}
	m.extendSelection(t)
}

// scrollSelection moves the view, downwards if by is positive, and takes the
// selection to what is then under the pointer.
func (m *Model) scrollSelection(t tile, by int) {
	m.client.Flush("select")
	m.client.Send(api.MethodPaneScroll, api.PaneScroll{Pane: t.id, Lines: -by})
	m.extendSelection(t)
}

func (m *Model) extendSelection(t tile) {
	m.client.SendLatest("select", api.MethodPaneSelectExtend, cell(t, m.mark.x, m.mark.y))
}

// edge returns the pane of a selection held at its top or bottom row and the
// direction there is still output in, 0 if there is nothing to scroll.
func (m *Model) edge() (tile, int) {
	if !m.mark.dragging {
		return tile{}, 0
	}
	for _, t := range m.tiles(m.layout().panes) {
		if t.id != m.mark.pane || t.screen == nil {
			continue
		}
		offset, hidden := int(t.screen.Scroll.Offset), int(t.screen.Scroll.Total)-int(t.screen.Rows)
		switch {
		case m.mark.y <= 0 && offset < hidden:
			return t, -1
		case m.mark.y >= rows(t)-1 && offset > 0:
			return t, 1
		}
	}
	return tile{}, 0
}

func (m *Model) copySelection(id state.ID) {
	m.client.Flush("select")
	m.client.Call(api.MethodPaneSelection, api.Target{ID: id}, func(res json.RawMessage, err error) {
		m.refused(client.Complaint(err))
		var out api.SelectionText
		if err == nil && json.Unmarshal(res, &out) == nil && out.Text != "" {
			m.clip = out.Text
		}
	})
}

func sign(n int) int {
	if n < 0 {
		return -1
	}
	return 1
}

func abs(n int) int { return n * sign(n) }
