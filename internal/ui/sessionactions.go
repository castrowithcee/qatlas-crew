package ui

import (
	"errors"
	"slices"
	"strings"
)

const sessionReading = "Reading the programs..."

func (m *Model) askNewSession(under overlay) {
	field := newRenaming("")
	input := &field
	m.show(&dialog{
		title: "New session", input: input, buttons: []string{"Create", "Cancel"}, under: under,
		accept: func(m *Model) {
			name := strings.TrimSpace(input.String())
			if err := m.side.Sessions.Check(name); err != nil {
				m.sayNotDone(err)
				return
			}
			m.leaveFor(name)
		},
	})
}

func (m *Model) askRestartSession(name string) {
	m.show(&dialog{
		title: "Restart session?", under: m.sessions.win,
		lines:   []string{`The server of "` + clean(name, false) + `" is replaced. All its programs keep running.`},
		buttons: []string{"Restart", "Cancel"}, tips: []string{"Replace the server, the programs go on"},
		accept: func(m *Model) {
			restart := m.side.Sessions.Restart
			m.sessionAction("Restarting...", func() error { return restart(name) }, nil)
		},
	})
}

func (m *Model) askDeleteSession(name string) {
	m.show(&dialog{
		title: "Delete session?", under: m.sessions.win,
		lines: []string{`The saved spaces, tabs and files of "` + clean(name, false) + `" are removed. ` +
			"This cannot be undone."},
		buttons: []string{"Delete", "Cancel"}, at: 1,
		accept: func(m *Model) {
			remove := m.side.Sessions.Delete
			m.sessionAction("Deleting...", func() error { return remove(name) }, nil)
		},
	})
}

// askStopSession reads what stopping would end and then asks.
func (m *Model) askStopSession(name string) {
	programs := m.side.Sessions.Programs
	m.sessionWork(sessionReading, func() func(*Model) {
		list, err := programs(name)
		return func(m *Model) {
			if m.pop == m.sessions.win { // else the user has gone on
				m.confirmStop(name, list, err, false)
			}
		}
	})
}

// stopLines say what stopping ends.
func stopLines(name string, programs []string, unread error, more bool) []string {
	var out []string
	if more {
		out = append(out, "Programs have started since you were asked.", "")
	}
	switch {
	case unread != nil:
		out = append(out, `The programs of "`+clean(name, false)+`" cannot be read: `+clean(unread.Error(), false),
			"Stopping it ends all of them, whatever they are.")
	case len(programs) == 0:
		out = append(out, `No program runs in the panes of "`+clean(name, false)+`".`)
	default:
		out = append(out, `These programs of "`+clean(name, false)+`" end:`)
		for _, p := range programs {
			out = append(out, "· "+clean(p, false))
		}
	}
	return append(out, "A popup or a command in the background ends with it too.")
}

func (m *Model) confirmStop(name string, programs []string, unread error, more bool) {
	m.show(&dialog{
		title: "Stop session?", under: m.sessions.win, whole: true, at: 1,
		lines:   stopLines(name, programs, unread, more),
		buttons: []string{"Stop", "Cancel"}, tips: []string{"End the session with these programs"},
		accept: func(m *Model) {
			stop := func(m *Model) { m.stopSession(name, programs, unread) }
			if name != m.side.Sessions.Current {
				stop(m)
				return
			}
			m.depart(departure{verb: "Stop session", ends: true, run: stop})
		},
	})
}

// allNamed reports that everything that runs now was named in the question, or that the question said it could not tell.
func allNamed(asked []string, askedUnread error, now []string, unread error) bool {
	if unread != nil || askedUnread != nil {
		return unread != nil && askedUnread != nil
	}
	left := slices.Clone(asked)
	for _, p := range now {
		i := slices.Index(left, p)
		if i < 0 {
			return false
		}
		left = slices.Delete(left, i, i+1)
	}
	return true
}

var errAskAgain = errors.New("ask again")

// stopSession looks once more what runs, and asks again instead of ending what the user was not told about.
func (m *Model) stopSession(name string, asked []string, askedUnread error) {
	do := m.side.Sessions
	current := name == do.Current
	m.sessions.ending = current
	var now []string
	var unread error
	var failed error
	m.sessionAction("Stopping...", func() error {
		now, unread = do.Programs(name)
		if !allNamed(asked, askedUnread, now, unread) {
			failed = errAskAgain
			return nil
		}
		return do.Stop(name)
	}, func(m *Model) {
		m.sessions.ending = false
		if errors.Is(failed, errAskAgain) {
			m.confirmStop(name, now, unread, true)
			return
		}
		if current {
			m.sessionEnded(name)
		}
	})
}

// sessionEnded offers how to go on if the current session no longer runs.
func (m *Model) sessionEnded(name string) {
	if one, ok := m.sessionByName(name); ok && one.State != SessionStopped {
		return
	}
	m.sessions.ended, m.side.Sessions.Stopped = true, true
	m.sessions.win.title, m.sessions.win.note = "Session stopped", "Choose how to go on"
	m.pop = nil
}
