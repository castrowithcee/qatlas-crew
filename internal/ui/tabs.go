package ui

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// renaming is a text the user types in one line, first of all a tab name in
// the tab row.
type renaming struct {
	tab state.ID
	line.Line
}

// newRenaming is a field with text and the cursor at its end.
func newRenaming(text string) renaming { return renaming{Line: line.New(text)} }

// edit applies a key and reports whether the editing ends, and if so whether
// the name is to be taken.
func (r *renaming) edit(m *Model, k tea.Key) (done, commit bool) {
	switch k.Code {
	case tea.KeyEnter, tea.KeyKpEnter:
		return true, true
	case tea.KeyEscape:
		return true, false
	}
	r.Key(k, ownClipboard{m})
	return false, false
}

// tab returns a tab of the space the client looks at.
func (m *Model) tab(id state.ID) (*state.Space, *state.Tab) {
	sp := m.space()
	if sp != nil {
		for _, t := range sp.Tabs {
			if t.ID == id {
				return sp, t
			}
		}
	}
	return nil, nil
}

func (m *Model) startRename(id state.ID) {
	sp, t := m.tab(id)
	switch {
	case t == nil:
		return
	case t.Kind == state.KindMirror:
		m.hintRefused("This tab has the name of the space of its agent")
		return
	}
	m.full, m.rename = false, &renaming{tab: id, Line: line.New(m.tabName(m.client.Client, sp, t))}
	m.relayout()
}

// commitRename takes the name over. An empty one takes the name away, and the
// number of a tab without a name changes nothing.
func (m *Model) commitRename() {
	r := m.rename
	if r == nil {
		return
	}
	m.rename = nil
	sp, t := m.tab(r.tab)
	if name := strings.TrimSpace(r.String()); t != nil && m.renamesTab(sp, t, name) {
		m.client.Act(api.MethodTabRename, api.Rename{ID: r.tab, Name: name})
	}
	m.relayout()
}

// renamesTab reports whether name, as typed, is news for the tab.
func (m *Model) renamesTab(sp *state.Space, t *state.Tab, name string) bool {
	return name != m.tabName(m.client.Client, sp, t) && (name != "" || t.Name != "")
}

func (m *Model) editRename(k tea.Key) {
	switch done, commit := m.rename.edit(m, k); {
	case commit:
		m.commitRename()
	case done:
		m.rename = nil
		m.relayout()
	default:
		m.relayout() // the tab may be wider now
	}
}

// checkRename drops the editing of a tab the client has turned away from.
func (m *Model) checkRename() {
	if _, t := m.client.Tab(); m.rename != nil && (t == nil || t.ID != m.rename.tab) {
		m.rename = nil
	}
}

// tabGesture handles a tab in the row.
func (m *Model) tabGesture(t target, g Gesture) {
	id := t.id
	switch {
	case g.Kind == WheelStep:
		m.barGesture(t, g)
	case g.Kind == Click && g.Button == Left:
		m.client.Ordered(func() {
			if _, t := m.tab(id); t != nil {
				m.selectTab(id)
			}
		})
	case g.Kind == DoubleClick && g.Button == Left:
		m.client.Ordered(func() { m.startRename(id) })
	case g.Button == Left && (g.Kind == DragStart || g.Kind == DragMove):
		m.dragTab(id, g.X, g.Y)
	case g.Kind == DragCancel:
		m.endTabDrag()
	case g.Kind == DragEnd:
		m.dropTab(id, g.X, g.Y)
	}
}

// barGesture handles the rest of the tab row.
func (m *Model) barGesture(t target, g Gesture) {
	switch {
	case t.kind == onRename:
		m.renameGesture(g)
	case g.Kind == WheelStep && !g.Sideways && t.stack != "" && !m.away():
		m.client.Ordered(func() { m.stepTabIn(t.stack, g.Steps) })
	case clicked(g):
		m.client.Ordered(func() { m.barClick(t, g.X, g.Y) })
	}
}

// barClick does what a click at x, y in the tab row is for.
func (m *Model) barClick(t target, x, y int) {
	switch t.kind {
	case onClose:
		m.closeTabID(t.id)
	case onNewTab:
		stack := cmp.Or(t.stack, m.client.Stack()) // the row over a view is of no group
		if sp, tab := m.tab(m.client.ActiveTab(stack)); tab != nil {
			m.newTabIn(sp.ID, tab.Group, stack)
		}
	case onPrev:
		m.scrollTabs(t.stack, -1)
	case onNext:
		m.scrollTabs(t.stack, 1)
	case onArea:
		m.toggleView(state.Kind(t.action))
	case onSplitButton:
		m.splitMenu(t.stack, x, y)
	case onEditPrompt:
		m.openPrompt(m.client.Focused(), nil)
	case onFull:
		m.toggleFull()
	}
}

// scrollTabs moves an overflowing row by one tab. The shown tab stays the one
// it is.
func (m *Model) scrollTabs(stack state.ID, by int) {
	at := m.rows[stack]
	at.first = max(at.first+by, 0)
	m.rows[stack] = at
	m.relayout()
}

// stepTabIn goes to the next tab of a group, or with a negative by to the one
// before.
func (m *Model) stepTabIn(stack state.ID, by int) {
	sp, tab := m.tab(m.client.ActiveTab(stack))
	if tab == nil {
		return
	}
	tabs := sp.StackTabs(stack)
	m.selectTab(tabs[(slices.Index(tabs, tab)+sign(by)+len(tabs))%len(tabs)].ID)
}

func (m *Model) toggleFull() {
	m.full, m.rename = !m.full, nil
	m.leaveView()
	m.relayout()
}

func (m *Model) renameCurrent() {
	if _, t := m.client.Tab(); t != nil {
		m.startRename(t.ID)
	}
}
