package ui

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// standingPrompts is about the lines that stay under every agent.
type standingPrompts struct {
	larger string // the layout that was chosen last but the line
	home   home   // of the pane that had the focus last
	pane   state.ID
	// forView is the window that stands in its terminal for want of room in the second sidebar, nil for none.
	forView *promptWindow
}

func (m *Model) alwaysPrompt() bool {
	p := m.side.Prompts
	return p != nil && p.Always != nil && p.Always()
}

// followAlways gives every agent on the screen a line that stays while the setting is on, and ends the lines of agents that are
// gone, or all once it is off.
func (m *Model) followAlways() {
	m.followPromptFocus()
	always := m.alwaysPrompt()
	for _, w := range slices.Clone(m.prompts) {
		if c := m.promptClient(w); c != nil && !w.gone && !w.writing && hasPane(c, w.pane) {
			m.followLine(w, c.Pane(w.pane), always)
		}
	}
	if always && !m.away() {
		m.standLines()
	}
}

// standLines gives the agents on the screen the lines they do not have yet.
func (m *Model) standLines() {
	l := m.layout()
	if l.covered { // what does not show keeps its size
		return
	}
	for _, g := range l.groups {
		if g.tab == nil || g.tab.Terminal() == "" {
			continue
		}
		t := m.tileOf(g)
		w := m.promptOf(t.id)
		if w == nil && editsPrompt(m.client.Pane(t.id).Agent) {
			w = m.addLine(t.id)
		}
		if w != nil && w.stays && !standsIn(t, g.at) {
			m.tellInset(w, 0, 0)
		}
	}
}

// followLine makes a window one that stays, or one like any other.
func (m *Model) followLine(w *promptWindow, on api.Pane, always bool) {
	w.given = w.given && on.AgentStatus == api.AgentBlocked
	stays := always && editsPrompt(on.Agent)
	switch {
	case stays == w.stays:
	case stays:
		if w.editor != nil && !w.placed {
			w.stays, w.late, w.idle = true, true, false
		}
	default:
		if w.blank() {
			m.removePrompt(w)
			return
		}
		w.stays = false
		w.idle = w.idle || on.Agent == "" // the shell gets the keyboard
		m.tellInset(w, w.told.cols, 0)
	}
}

// addLine opens the line of an agent without asking for its field.
func (m *Model) addLine(id state.ID) *promptWindow {
	editor, err := newPromptEditor("")
	if err != nil {
		return nil
	}
	w := m.addPrompt(id)
	w.editor, w.as, w.stays, w.late = editor, config.PromptLine, true, true
	return w
}

// followPromptFocus has the line of an agent the user left take the keyboard again when he comes back.
func (m *Model) followPromptFocus() {
	at, id := homeOf(m.machine.now), m.keyPane()
	was := m.standing
	if was.home == at && was.pane == id {
		return
	}
	for _, w := range m.prompts {
		if w.stays && w.home == was.home && w.pane == was.pane {
			m.takeKeys(w)
		}
	}
	m.standing.home, m.standing.pane = at, id
}

// asked reports a line that stays under an agent that asks something. The line keeps the keyboard then: what the user is
// typing would answer the question.
func (m *Model) asked(w *promptWindow) bool {
	return w.lasting() && m.machineOf(w).Pane(w.pane).AgentStatus == api.AgentBlocked
}

// answers reports that the user gave the keyboard to the agent to answer its question.
func (m *Model) answers(w *promptWindow) bool { return w.given && m.asked(w) }

// closePrompt closes a window that is done with, or leaves its empty line.
func (m *Model) closePrompt(w *promptWindow) {
	if !w.stays {
		m.removePrompt(w)
		return
	}
	if searching(w.editor) {
		w.editor.Act(tui.ActionBack)
	}
	_ = w.editor.Load("")
	w.edits++
	w.as, w.state, w.note, w.took = config.PromptLine, "", "", ""
	w.joined, w.kept, w.restored, w.doubted, w.unsure = false, false, false, false, 0
	m.dirty = true
}

// goToPrompt gives the keyboard to a window that is open. The line that has it already becomes larger, and that a line.
func (m *Model) goToPrompt(w *promptWindow, had bool) {
	switch _, shown := m.placeOf(w); {
	case !w.stays:
	case had && w.as != config.PromptLine:
		m.leaveSidebar(w)
		w.as = config.PromptLine
	case had, w.lasting() && !shown && w.pane == m.client.Focused(): // no room for the line
		w.as = m.largerPrompt()
	}
	m.enterPrompt(w)
}

// takeKeys gives the keyboard from an agent to its window.
func (m *Model) takeKeys(w *promptWindow) { w.idle, w.given = false, false }

// giveKeys gives the keyboard from a window to its agent. A line that stays has it again once a question is answered.
func (m *Model) giveKeys(w *promptWindow) {
	if m.asked(w) && !w.idle {
		w.given = true
	} else {
		w.idle = true
	}
	m.dirty = true
}

// largerPrompt is the layout the line changes to.
func (m *Model) largerPrompt() string {
	for _, as := range []string{m.standing.larger, m.promptLayout()} {
		if as != "" && as != config.PromptLine && (as != config.PromptSidebar || m.promptRoom()) {
			return as
		}
	}
	return config.PromptBelow
}

// handToAgent gives the keyboard to the agent of a line that stays.
func (m *Model) handToAgent(w *promptWindow) {
	if p, ok := m.placeOf(w); ok && p.covers {
		w.as = config.PromptLine
	}
	w.idle, w.given = true, false
	m.leaveView()
	m.relayout()
}

// machineOf is the client that knows the pane of a window, for as long as its machine is there.
func (m *Model) machineOf(w *promptWindow) *client.Client {
	return cmp.Or(m.promptClient(w), m.client.Client)
}
