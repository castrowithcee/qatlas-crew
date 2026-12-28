package ui

import (
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	sessionTitle  = "Session" // the entry that opens the window
	sessionsWidth = 72
	sessionsHigh  = 20
)

// showSessions opens the window of the sessions of this machine.
func (m *Model) showSessions() {
	if m.side.Sessions == nil {
		return
	}
	m.sessions.win = m.sessionWindow()
	m.show(m.sessions.win)
	if m.sessions.busy == "" {
		m.sessionAction("Reading...", func() error { return nil }, nil)
	}
}

func (m *Model) sessionWindow() *searchList {
	return &searchList{
		title: "Sessions", hint: "Search sessions", width: sessionsWidth, height: sessionsHigh, pickOnly: true,
		chosen: m.side.Sessions.Current, rows: (*Model).sessionRows, buttons: m.sessionButtons(),
	}
}

func (m *Model) sessionButtons() []listButton {
	// idle is for what needs a session in a state, and nothing else under way.
	idle := func(fits func(one SessionInfo) bool) func(string) bool {
		return func(id string) bool {
			one, ok := m.sessionByName(id)
			return ok && m.sessions.busy == "" && fits(one)
		}
	}
	current := func(name string) bool { return name == m.side.Sessions.Current }
	runs := func(one SessionInfo) bool { return one.State != SessionStopped }
	head := !m.narrow() // where the head is too short, the foot has room for more rows
	button := func(key, label, tip string, with func(string) bool, run func(*Model, string)) listButton {
		return listButton{key: key, label: label, tip: tip, manage: head, with: with,
			run: func(m *Model, _ *searchList, id string) {
				if with(id) {
					run(m, id)
				}
			}}
	}
	other := idle(func(one SessionInfo) bool { return !current(one.Name) })
	stopped := idle(func(one SessionInfo) bool { return current(one.Name) && m.sessions.ended })
	// Both are one key: whichever of them shows.
	enter := func(m *Model, _ *searchList, id string) {
		if other(id) || stopped(id) {
			m.leaveFor(id)
		}
	}
	open := listButton{key: "enter", label: "Switch", tip: "Leave this session and open the chosen one (enter)",
		main: true, with: other, run: enter}
	again := listButton{label: "Start again", tip: "Start the stopped session and open it (enter)",
		main: true, with: stopped, run: enter}
	leave := listButton{key: "esc", free: true, label: "Leave Crew", tip: "Close this window of Crew (esc)",
		with: func(string) bool { return m.sessions.ended && m.sessions.busy == "" },
		run: func(m *Model, _ *searchList, _ string) {
			if m.sessions.ended {
				m.quit(nil)
			} else {
				m.closePopup()
			}
		}}
	fresh := button("ctrl+t", "New", "Start another session and open it (ctrl+t)",
		func(string) bool { return m.sessions.busy == "" },
		func(m *Model, _ string) { m.askNewSession(m.sessions.win) })
	fresh.free = true
	return []listButton{open, again, leave, fresh,
		button("ctrl+r", "Restart", "Replace the server, the programs go on (ctrl+r)",
			idle(func(one SessionInfo) bool { return runs(one) && !(current(one.Name) && m.sessions.ended) }),
			(*Model).askRestartSession),
		button("ctrl+s", "Stop", "End the session with its programs (ctrl+s)", idle(runs), (*Model).askStopSession),
		button("delete", "Delete", "Remove the files of a session that does not run (delete)",
			idle(func(one SessionInfo) bool { return !runs(one) && !current(one.Name) }), (*Model).askDeleteSession),
	}
}

func (m *Model) sessionRows(words []string, _, width int) []listRow {
	quiet := look.Current().Quiet
	s := &m.sessions
	var out []listRow
	if s.busy != "" {
		out = append(out, listRow{spans: []span{{" " + s.busy, quiet}}})
	}
	switch {
	case s.fail != "":
		return append(out, listRow{spans: []span{{" The sessions cannot be read: " + s.fail, behindStyle()}}})
	case !s.read:
		return out
	}
	longest := 0
	for _, one := range s.list {
		longest = max(longest, len(one.Name))
	}
	for _, one := range s.list {
		here := one.Name == m.side.Sessions.Current
		sign, note := "  ", ""
		if here {
			sign, note = "● ", "  current"
		}
		name := clean(one.Name, false)
		if !holdsAll(name+" "+one.State, words) {
			continue
		}
		name += strings.Repeat(" ", max(min(longest, max(width-30, 8))-m.method.StringWidth(name), 0))
		out = append(out, listRow{id: one.Name, spans: []span{
			{" " + sign, look.Current().Accent}, {name + "  ", uv.Style{}}, {one.State, quiet}, {note, look.Current().Accent},
		}})
	}
	return out
}
