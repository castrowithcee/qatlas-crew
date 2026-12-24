package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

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

// shown is the part of the text that fits in w cells with the cursor in it,
// and the column of the cursor.
func (r *renaming) shown(m *Model, w int) (string, int) {
	before := r.Before()
	for before != "" && m.method.StringWidth(before) >= w {
		cluster, _ := ansi.FirstGraphemeCluster(before, m.method)
		before = before[len(cluster):]
	}
	seen := strings.NewReplacer("\n", "⏎", "\t", " ").Replace
	return m.method.Truncate(seen(before+r.After()), w, ""), m.method.StringWidth(seen(before))
}

// edit applies a key and reports whether the editing ends, and if so whether
// the name is to be taken.
func (r *renaming) edit(k tea.Key) (done, commit bool) {
	switch k.Code {
	case tea.KeyEnter, tea.KeyKpEnter:
		return true, true
	case tea.KeyEscape:
		return true, false
	}
	r.Key(k)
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
	if t == nil {
		return
	}
	m.full, m.rename = false, &renaming{tab: id, Line: line.New(TabName(sp, t))}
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
	if name := strings.TrimSpace(r.String()); t != nil && renamesTab(sp, t, name) {
		m.client.Act(api.MethodTabRename, api.Rename{ID: r.tab, Name: name})
	}
	m.relayout()
}

// renamesTab reports whether name, as typed, is news for the tab.
func renamesTab(sp *state.Space, t *state.Tab, name string) bool {
	return name != TabName(sp, t) && (name != "" || t.Name != "")
}

func (m *Model) editRename(k tea.Key) {
	switch done, commit := m.rename.edit(k); {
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
func (m *Model) tabGesture(id state.ID, g Gesture) {
	switch {
	case g.Kind == WheelStep:
		m.barGesture(target{kind: onTab}, g)
	case g.Kind == Click && g.Button == Left:
		m.client.Ordered(func() {
			m.toTerminal()
			if _, t := m.tab(id); t != nil {
				m.selectTab(id)
			}
		})
	case g.Kind == DoubleClick && g.Button == Left:
		m.client.Ordered(func() { m.startRename(id) })
	case g.Button == Left && (g.Kind == DragStart || g.Kind == DragMove):
		m.tabDrop, m.dirty = m.tabSlot(g.X, g.Y), true
	case g.Kind == DragCancel:
		m.tabDrop, m.dirty = nil, true
	case g.Kind == DragEnd:
		m.tabDrop, m.dirty = nil, true
		if drop := m.tabSlot(g.X, g.Y); drop != nil {
			m.moveTab(id, drop.index)
		}
	}
}

// barGesture handles the rest of the tab row.
func (m *Model) barGesture(t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways && !slices.Contains([]targetKind{onArea, onBeside, onSplitButton, onEditPrompt, onFull}, t.kind):
		action := actNextTab
		if g.Steps < 0 {
			action = actPrevTab
		}
		m.do(action)
	case clicked(g):
		m.client.Ordered(func() { m.barClick(t, g.X, g.Y) })
	}
}

// barClick does what a click at x, y in the tab row is for.
func (m *Model) barClick(t target, x, y int) {
	switch t.kind {
	case onClose:
		m.toTerminal()
		m.closeTabID(t.id)
	case onNewTab:
		m.do(actNewTab)
	case onPrev:
		m.scrollTabs(-1)
	case onNext:
		m.scrollTabs(1)
	case onArea:
		if t.area == m.areas.open && m.shownArea() != nil {
			m.closeArea()
		} else {
			m.openArea(t.area)
		}
	case onBeside:
		m.toggleBeside()
	case onSplitButton:
		m.splitMenu(x, y)
	case onEditPrompt:
		m.openPrompt(m.client.Focused(), nil)
	case onFull:
		m.toggleFull()
	}
}

// scrollTabs moves an overflowing row by one tab. The shown tab stays the one
// it is.
func (m *Model) scrollTabs(by int) {
	m.tabFirst = max(m.tabFirst+by, 0)
	m.relayout()
}

func (m *Model) toggleFull() {
	m.full, m.peek, m.rename = !m.full, false, nil
	m.relayout()
}

func (m *Model) renameCurrent() {
	if _, t := m.client.Tab(); t != nil {
		m.startRename(t.ID)
	}
}
