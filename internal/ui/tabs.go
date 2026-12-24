package ui

import (
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// renaming is a tab name the user edits in the tab row.
type renaming struct {
	tab  state.ID
	text []rune
	pos  int // of the cursor
	// selected says that the whole text is selected: what is typed replaces it.
	selected bool
	breaks   bool // a paste keeps its line breaks
}

// shown is the part of the text that fits in w cells with the cursor in it,
// and the column of the cursor.
func (r *renaming) shown(m *Model, w int) (string, int) {
	start := 0
	for start < r.pos && m.method.StringWidth(string(r.text[start:r.pos])) >= w {
		start++
	}
	seen := strings.NewReplacer("\n", "⏎", "\t", " ").Replace
	return m.method.Truncate(seen(string(r.text[start:])), w, ""), m.method.StringWidth(seen(string(r.text[start:r.pos])))
}

func (r *renaming) insert(s string) {
	if r.breaks {
		s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	}
	add := []rune(strings.Map(func(c rune) rune {
		if r.breaks && (c == '\n' || c == '\t') {
			return c
		}
		if harmful(c) || unicode.IsControl(c) {
			return -1
		}
		return c
	}, s))
	if r.selected && len(add) > 0 {
		r.text, r.pos, r.selected = nil, 0, false
	}
	r.text = slices.Insert(r.text, r.pos, add...)
	r.pos += len(add)
}

// edit applies a key and reports whether the editing ends, and if so whether
// the name is to be taken.
func (r *renaming) edit(k tea.Key) (done, commit bool) {
	if r.selected {
		switch k.Code {
		case tea.KeyBackspace, tea.KeyDelete:
			r.text, r.pos, r.selected = nil, 0, false
			return false, false
		case tea.KeyLeft, tea.KeyRight, tea.KeyHome, tea.KeyEnd:
			r.selected = false
		}
	}
	switch k.Code {
	case tea.KeyEnter, tea.KeyKpEnter:
		return true, true
	case tea.KeyEscape:
		return true, false
	case tea.KeyLeft:
		r.pos = max(r.pos-1, 0)
	case tea.KeyRight:
		r.pos = min(r.pos+1, len(r.text))
	case tea.KeyHome:
		r.pos = 0
	case tea.KeyEnd:
		r.pos = len(r.text)
	case tea.KeyBackspace:
		if r.pos > 0 {
			r.text = slices.Delete(r.text, r.pos-1, r.pos)
			r.pos--
		}
	case tea.KeyDelete:
		if r.pos < len(r.text) {
			r.text = slices.Delete(r.text, r.pos, r.pos+1)
		}
	default:
		if k.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			r.insert(k.Text)
		}
	}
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
	name := []rune(TabName(sp, t))
	m.full, m.rename = false, &renaming{tab: id, text: name, pos: len(name)}
	m.relayout()
}

// commitRename takes the name over. As in herdr an empty one changes nothing,
// nor does the number of a tab without a name.
func (m *Model) commitRename() {
	r := m.rename
	if r == nil {
		return
	}
	m.rename = nil
	sp, t := m.tab(r.tab)
	if name := strings.TrimSpace(string(r.text)); t != nil && name != "" && name != TabName(sp, t) {
		m.client.Act(api.MethodTabRename, api.Rename{ID: r.tab, Name: name})
	}
	m.relayout()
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
		m.tabOver, m.dirty = m.targets[g.Over].id, true
		if m.tabOver == id {
			m.tabOver = ""
		}
	case g.Kind == DragCancel:
		m.tabOver, m.dirty = "", true
	case g.Kind == DragEnd:
		m.tabOver, m.dirty = "", true
		m.moveTab(id, m.targets[g.Over])
	}
}

// moveTab puts a tab where it was dropped: at the place of another one, or at
// the end on the button for a new tab.
func (m *Model) moveTab(id state.ID, over target) {
	sp, t := m.tab(id)
	if t == nil {
		return
	}
	to := len(sp.Tabs) - 1
	if _, other := m.tab(over.id); other != nil {
		to = slices.Index(sp.Tabs, other)
	} else if over.kind != onNewTab {
		return
	}
	if to != slices.Index(sp.Tabs, t) {
		m.client.Act(api.MethodTabMove, api.TabMove{ID: id, Space: sp.ID, Index: to})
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
		m.stepWithin(-1)
	case onNext:
		m.stepWithin(1)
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

// stepWithin selects a neighbor of the tab, without going round.
func (m *Model) stepWithin(by int) {
	sp, tab := m.client.Tab()
	if i := slices.Index(sp.Tabs, tab) + by; i >= 0 && i < len(sp.Tabs) {
		m.toTerminal()
		m.selectTab(sp.Tabs[i].ID)
	}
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
