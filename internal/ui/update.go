package ui

import (
	"cmp"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	// updateEvery is how long a client waits between two looks for a new version. Updates.Newer decides whether a
	// look reaches the release server.
	updateEvery = time.Hour

	updateTitle = "Update qcrew?"
	noUpdate    = "No update"
)

// Updates is how a client learns about new versions of qcrew and has one installed. The client of the user's
// machine gives it, because that is where the program is replaced.
type Updates struct {
	Running string
	// Newer returns a newer version, "" for none. It is quiet about failures and may answer from an earlier look.
	Newer func() string
	// Look asks the release server now.
	Look func() (latest string, newer bool, err error)
	// Installable explains why the program cannot replace itself, nil if it can.
	Installable func() error
	// Chosen is the version the user wants, once the client has ended for it.
	Chosen string

	newer   string // as last found
	looking bool   // the user waits for an answer
}

// updateSeen is the end of a look on its own.
type updateSeen struct{ version string }

// updateDue is the time of the next one.
type updateDue struct{}

// updateLooked is the answer to a look the user asked for.
type updateLooked struct {
	latest       string
	newer        bool
	err, blocked error
}

func (s *Sidebar) newVersion() string {
	if s.Updates == nil {
		return ""
	}
	return clean(s.Updates.newer, false)
}

// quietLook looks in the background.
func (m *Model) quietLook() tea.Cmd {
	u := m.side.Updates
	if u == nil || u.Newer == nil {
		return nil
	}
	return func() tea.Msg { return updateSeen{u.Newer()} }
}

func (s updateSeen) fire(m *Model) {
	m.side.Updates.newer = s.version
	m.relayout()
	m.later = append(m.later, m.after(updateEvery, func(time.Time) tea.Msg { return updateDue{} }))
}

func (updateDue) fire(m *Model) { m.later = append(m.later, m.quietLook()) }

// update looks for a new version and then asks whether to install it.
func (m *Model) update() {
	u := m.side.Updates
	if u == nil || u.Look == nil {
		m.tellUpdate(noUpdate, "This qcrew cannot look for new versions.")
		return
	}
	if u.looking {
		return
	}
	u.looking = true
	m.later = append(m.later, func() tea.Msg {
		out := updateLooked{}
		out.latest, out.newer, out.err = u.Look()
		if out.err == nil && out.newer {
			out.blocked = u.Installable()
		}
		return out
	})
}

func (l updateLooked) fire(m *Model) {
	u := m.side.Updates
	u.looking = false
	latest := clean(l.latest, false)
	if l.err == nil {
		u.newer = ""
		if l.newer {
			u.newer = l.latest
		}
		m.relayout()
	}
	switch {
	case l.err != nil:
		m.tellUpdate(noUpdate, clean(l.err.Error(), false))
	case !l.newer:
		m.tellUpdate(noUpdate, "This is "+u.Running+", there is no newer version.")
	case l.blocked != nil:
		m.tellUpdate(noUpdate, "Version "+latest+" is available, this is "+u.Running+".",
			clean(cmp.Or(l.blocked.Error(), "It cannot be installed."), false))
	default:
		m.askUpdate(l.latest)
	}
}

func (m *Model) tellUpdate(title string, lines ...string) {
	m.show(&dialog{title: title, lines: lines, buttons: []string{"OK"}})
}

// askUpdate asks before the client detaches to install version. Unsaved work is treated as when detaching.
func (m *Model) askUpdate(version string) {
	u := m.side.Updates
	m.show(&dialog{
		title: updateTitle, buttons: []string{"Update", "Cancel"},
		lines: []string{"Update from " + u.Running + " to " + clean(version, false) + ".", "Programs in sessions go on."},
		accept: func(m *Model) {
			m.detach()
			u.Chosen = version // detach forgets an earlier choice
		},
	})
}

// updateEntries is the line of the menu about new versions, if this client can look for them.
func (m *Model) updateEntries() []entry {
	if label := m.side.updateLabel(); label != "" {
		return []entry{{label, (*Model).update}}
	}
	return nil
}

func (s *Sidebar) updateLabel() string {
	switch v := s.newVersion(); {
	case s.Updates == nil:
		return ""
	case v != "":
		return "Update to " + v + "..."
	}
	return "Check for updates..."
}
