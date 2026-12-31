// Selecting with the mouse follows herdr (src/client/shell/mouse.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md. Unlike there, what is selected in a pane stays marked
// after it was copied, so that its menu can still use it.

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
	// wordHighlight is how long a double-clicked word stays marked in a window or
	// an area after it was copied.
	wordHighlight = 500 * time.Millisecond
)

type (
	// timerMsg is the end of a wait the model asked for.
	timerMsg      interface{ fire(*Model) }
	autoscrollMsg struct{}
)

// marking is the selection the user made with the mouse.
type marking struct {
	pane     state.ID // empty if there is none
	dragging bool
	pressed  bool // the left button went down on its pane, for a click or for the menu
	x, y     int  // the pointer in cells of the pane, which may be outside it
	ticking  bool
	text     *string // what was selected on release, nil until it is known
}

func (autoscrollMsg) fire(m *Model) {
	m.mark.ticking = false
	t, by := m.edge()
	if by == 0 {
		return
	}
	m.scrollSelection(t, sign(by))
}

func (m *Model) clearSelection() {
	if id := m.mark.pane; id != "" {
		m.client.Flush("select")
		m.client.Send(api.MethodPaneSelectClear, api.Target{ID: id})
	}
	m.mark = marking{ticking: m.mark.ticking}
}

// pressMark drops the selection when the left button goes down on another pane.
// Elsewhere the press may lead to what uses the selection, such as the menu
// after a long one, so there it waits for the button.
func (m *Model) pressMark(ev Event) {
	if m.mark.pane == "" {
		return
	}
	s, _ := m.router.at(ev.X, ev.Y)
	t := m.targets[s.ID]
	// With ctrl the button may be held back for a link.
	if other := t.tile.id != "" && t.tile.id != m.mark.pane; m.pop == nil && (other || ev.Mods&api.ModCtrl != 0) {
		m.clearSelection()
		return
	}
	m.mark.pressed = true
}

// releaseMark ends what pressMark has left open.
func (m *Model) releaseMark() {
	if m.mark.pressed {
		m.mark.pressed = false
		m.dropUnused()
	}
}

// dropUnused drops the selection unless something that may use it is open now or about to be.
func (m *Model) dropUnused() {
	m.client.Ordered(func() {
		if m.pop == nil && !m.paths.menu {
			m.clearSelection()
		}
	})
}

// keepsMark reports a key that may lead to what uses the selection.
func (m *Model) keepsMark(name string) bool {
	if m.mark.pane == "" || m.mark.dragging {
		return false
	}
	t, ok := m.keymap().Direct(name)
	return m.pop != nil || m.opensActions(name) || ok && (t.Action == actSaveSnippet || t.Action == actPutTerminal) && !m.areaHasKeys()
}

func (m *Model) dropDrag() {
	m.clearTexts()
	if m.mark.dragging {
		m.clearSelection()
	}
}

// cancelDrag abandons a drag that selects or moves a tab or files.
func (m *Model) cancelDrag() {
	if !m.mark.dragging && m.aim == nil && m.filesDrag == nil {
		return
	}
	for _, g := range m.router.Cancel() {
		m.gesture(g)
	}
}

// copyKept copies a selection that was kept, on ctrl+c or cmd+c, and reports whether it did. Every
// other key drops the selection and goes on.
func (m *Model) copyKept(k tea.Key) bool {
	if !copyKey(k) || m.mouseSettings().CopyOnSelect || !m.keepsSelection() {
		return false
	}
	m.copySelection(m.mark.pane)
	m.clearSelection()
	return true
}

// keepsSelection reports a selection that stays after the release, in a pane in view that has the keys.
func (m *Model) keepsSelection() bool {
	if m.mark.pane == "" || m.mark.dragging || m.pop != nil || m.float != nil ||
		m.picker != nil || m.rename != nil || m.mode.kind != noMode || m.areaHasKeys() {
		return false
	}
	return slices.ContainsFunc(m.tiles(m.layout()), func(t tile) bool { return t.id == m.mark.pane })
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
		m.release(t)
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

// release ends selecting: it copies, or leaves that to ctrl+c. The selection stays.
func (m *Model) release(t tile) {
	m.mark.dragging = false
	m.selections++
	n, copies := m.selections, m.mouseSettings().CopyOnSelect
	m.selectedText(t.id, func(text string) {
		if copies && text != "" {
			m.clip = text
		}
		if n == m.selections && m.mark.pane == t.id {
			m.mark.text = &text // the program may draw something else there
		}
	})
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
		Row:  min(max(y, 0), max(rows(t)-1, 0)) + t.skip,
	}
}

// rows are those of the screen of a pane that show.
func rows(t tile) int { return min(int(t.screen.Rows)-t.skip, t.inner.Height) }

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
	m.extendSelection(m.scrollBy(t, by))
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
	for _, t := range m.tiles(m.layout()) {
		if t.id != m.mark.pane || t.screen == nil {
			continue
		}
		hidden, below := t.span()
		switch {
		case m.mark.y <= 0 && below < hidden:
			return t, -1
		case m.mark.y >= rows(t)-1 && below > 0:
			return t, 1
		}
	}
	return tile{}, 0
}

func (m *Model) copySelection(id state.ID) {
	m.selectedText(id, func(text string) {
		if text != "" {
			m.clip = text
		}
	})
}

// selectedText gives then what is selected in a pane, unless reading it fails.
func (m *Model) selectedText(id state.ID, then func(string)) {
	m.client.Flush("select")
	m.client.Call(api.MethodPaneSelection, api.Target{ID: id}, func(res json.RawMessage, err error) {
		m.refused(client.Complaint(err))
		var out api.SelectionText
		if err == nil && json.Unmarshal(res, &out) == nil {
			then(out.Text)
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
