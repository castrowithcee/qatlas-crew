package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// A mirror is a tab with the terminal of a tab in another space, see state.KindMirror. Here is what differs from a
// terminal of the space. That files, git and the overview are about its folder is in otherfolder.go.

// focusPane gives the keyboard to a pane where the space shows it, also in a mirror, else in its own tab.
func (m *Model) focusPane(id state.ID) {
	m.closeFiles()
	m.leaveView()
	if id == m.client.Focused() {
		return
	}
	if sp := m.space(); sp != nil {
		if t := sp.ShowingPane(id); t != nil && t.Kind == state.KindMirror {
			m.selectTab(t.ID)
			return
		}
	}
	m.client.Act(api.MethodPaneFocus, api.Target{ID: id})
}

// goToPane goes to the own tab of a pane, also from a mirror of it.
func (m *Model) goToPane(id state.ID) {
	m.closeFiles()
	m.leaveViewFor(m.client.Home(id))
	if id != m.client.Focused() || m.mirror() != "" {
		m.client.Act(api.MethodPaneFocus, api.Target{ID: id})
	}
}

// mirror is the active tab if that is a mirror, else "".
func (m *Model) mirror() state.ID {
	if _, t := m.client.Tab(); t != nil && t.Kind == state.KindMirror {
		return t.ID
	}
	return ""
}

// paneOf is the pane whose terminal a tab shows, as its own tab has it.
func (m *Model) paneOf(t *state.Tab) state.Pane {
	if t.Kind == state.KindMirror {
		if _, own := m.client.Home(t.Of); own != nil {
			return own.Pane
		}
	}
	return t.Pane
}

// mirrorOrigins are the keys of the entries whose terminals the space in view shows in mirrors: the worktree group of
// one if it is listed, else its space.
func (m *Model) mirrorOrigins(entries []sideEntry) map[state.ID]bool {
	sp := m.space()
	if sp == nil {
		return nil
	}
	out := map[state.ID]bool{}
	for _, t := range sp.Tabs {
		if t.Kind != state.KindMirror {
			continue
		}
		home, own := m.client.Home(t.Of)
		if own == nil || home.ID == sp.ID {
			continue
		}
		key := m.foldID(home.ID)
		if group := m.foldID(own.Group); own.Group != "" &&
			slices.ContainsFunc(entries, func(e sideEntry) bool { return e.group != nil && e.key() == group }) {
			key = group
		}
		out[key] = true
	}
	return out
}

// terminalIcon is that of what runs in the terminal that t shows, its own or that of another tab.
func (m *Model) terminalIcon(t *state.Tab) string {
	if m.client.Pane(t.Terminal()).Agent != "" {
		return "Agents"
	}
	return "Terminal"
}

// statusSign is the status of the agent of a mirror as its tab shows it, "" for any other tab.
func (m *Model) statusSign(t *state.Tab) string {
	if t.Kind != state.KindMirror || m.client.Pane(t.Of).Agent == "" {
		return ""
	}
	sign, _ := AgentDot(m.client.AgentStatus(t.ID))
	return sign + " "
}

// goesBeside reports that the terminals of a space can be shown in the one in view.
func (m *Model) goesBeside(machine string, sp *state.Space) bool {
	now := m.space()
	return machine == m.machine.now.ID && !m.away() && m.client.Mirrors() && sp != nil && now != nil && now.ID != sp.ID &&
		slices.ContainsFunc(sp.Tabs, func(t *state.Tab) bool { return t.Kind == state.KindTerminal })
}

// besideEntry shows a pane, or the terminal used last in a space, in a group of its own next to the active one.
func besideEntry(of state.ID) entry {
	return entry{label: "Open beside", run: func(m *Model) {
		sp := m.space()
		if sp == nil {
			return
		}
		p := api.TabOpen{Kind: state.KindMirror, Space: sp.ID, Of: of, Side: api.Right}
		if m.narrow() { // which shows one tab at a time
			p.Side = ""
		}
		m.openTab(p, nil)
	}}
}

// agentGesture goes to an agent of the sidebar, or drags it to a place in the space in view.
func (m *Model) agentGesture(t target, g Gesture) {
	home, _ := m.paneByID(t.id)
	switch {
	case clicked(g):
		m.client.Ordered(func() { m.openAgent(t.machine, t.id) })
	case g.Kind == DragCancel:
		m.endTabDrag()
	case !moves(g):
	case !m.goesBeside(t.machine, home):
		if m.aim != nil {
			m.endTabDrag()
		}
	default:
		m.dragAgent(t.id, g.X, g.Y)
		if g.Kind == DragEnd {
			m.dropAgent(t.id, g.X, g.Y)
		}
	}
}

// dragAgent is dragTab for an agent, which moves its mirror if there is one.
func (m *Model) dragAgent(pane state.ID, x, y int) {
	var tab state.ID
	if t := m.space().ShowingPane(pane); t != nil {
		tab = t.ID
	}
	_, drop := m.rowSlot(x, y)
	m.aim, m.tabDrop, m.dirty = &tabAim{tab: tab, agent: true, x: x, y: y, left: true}, drop, true
}

func (m *Model) dropAgent(pane state.ID, x, y int) {
	defer m.endTabDrag()
	at, ok := m.dropPlace(m.aim.tab, x, y)
	if !ok {
		return
	}
	if tab := m.aim.tab; tab != "" {
		m.putTab(tab, at)
		m.client.Ordered(func() { m.selectTab(tab) })
		return
	}
	p := api.TabOpen{Kind: state.KindMirror, Space: m.space().ID, Of: pane, Stack: at.stack, Side: at.side}
	if at.side == "" {
		p.Index = &at.index
	}
	m.openTab(p, nil)
}

// tintStatus gives the sign of statusSign at x, y its color.
func (m *Model) tintStatus(c *canvas, x, y int, tab state.ID) {
	if _, color := AgentDot(m.client.AgentStatus(tab)); color != nil {
		c.tint(x, y, 1, color)
	}
}
