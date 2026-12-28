package ui

import (
	"errors"
	"slices"
	"sync"

	tea "charm.land/bubbletea/v2"
)

// The states of a SessionInfo.
const (
	SessionRunning     = "running"
	SessionStopped     = "stopped"
	SessionInterrupted = "interrupted" // its programs run without a server
)

// SessionInfo is a session of the machine qcrew runs on.
type SessionInfo struct{ Name, State string }

// Sessions is what the window of the sessions may do with those of the machine qcrew runs on. But for Check
// its functions may take long and are never called while the user interface waits.
type Sessions struct {
	Current string // the one that shows
	List    func() ([]SessionInfo, error)
	// Programs names what stopping a session ends. An error says that this cannot be told.
	Programs func(name string) ([]string, error)
	// Check rejects a name that no new session can have.
	Check   func(name string) error
	Restart func(name string) error
	Stop    func(name string) error
	Delete  func(name string) error

	// What the client ends for: the session to open instead, and whether the current one has been stopped.
	Next    string
	Stopped bool
}

type sessionsState struct {
	work sync.WaitGroup // what has begun is finished before the program ends
	list []SessionInfo
	read bool   // list holds an answer
	fail string // why there is no list
	busy string // what is being done, "" for nothing
	// ending is set while the current session is stopped, and ended once it is: its server going is no reason to quit.
	ending, ended bool
	win           *searchList
}

// ends reports that the server of the current session goes because the user has asked for it.
func (s *sessionsState) ends() bool { return s.ending || s.ended }

// sessionMsg is the answer to something done with the sessions.
type sessionMsg struct{ then func(*Model) }

func (s sessionMsg) fire(m *Model) {
	m.sessions.busy = ""
	s.then(m)
	m.relayout()
}

// sessionWork runs work beside the user interface, which then does what work returns. Only one runs at a time.
func (m *Model) sessionWork(busy string, work func() func(*Model)) {
	m.sessions.busy = busy
	out := make(chan func(*Model), 1)
	m.sessions.work.Go(func() { out <- work() })
	m.later = append(m.later, func() tea.Msg { return sessionMsg{<-out} })
	m.relayout()
}

// sessionAction does do, reads the sessions again and then does then. A failure is told.
func (m *Model) sessionAction(busy string, do func() error, then func(*Model)) {
	read := m.side.Sessions.List
	m.sessionWork(busy, func() func(*Model) {
		err := do()
		list, listErr := read()
		return func(m *Model) {
			m.takeSessions(list, listErr)
			if then != nil {
				then(m)
			}
			if err != nil {
				m.sayNotDone(err)
			}
		}
	})
}

func (m *Model) takeSessions(list []SessionInfo, err error) {
	s := &m.sessions
	s.list, s.read, s.fail = list, true, ""
	if err != nil {
		s.fail = clean(err.Error(), false)
	}
}

func (m *Model) sessionByName(name string) (SessionInfo, bool) {
	i := slices.IndexFunc(m.sessions.list, func(s SessionInfo) bool { return s.Name == name })
	if i < 0 {
		return SessionInfo{}, false
	}
	return m.sessions.list[i], true
}

func (m *Model) sayNotDone(err error) {
	title := "Not done"
	var done interface{ DoneTitle() string } // it is done, the error says what is left
	if errors.As(err, &done) {
		title = done.DoneTitle()
	}
	m.show(&dialog{title: title, lines: []string{clean(err.Error(), false)}, buttons: []string{"OK"}, under: m.pop})
}

// leaveFor ends the client so that the session next opens. Unsaved work is treated as when detaching.
func (m *Model) leaveFor(next string) {
	leave := func(m *Model) {
		m.side.Sessions.Next = next
		m.quit(nil)
	}
	if m.sessions.ended { // the work was kept before the session stopped
		leave(m)
		return
	}
	if u := m.side.Updates; u != nil {
		u.Chosen = ""
	}
	m.depart(departure{verb: "Switch session", ends: true, run: leave})
}

// followSessions keeps the choice of how to go on in front once the current session has stopped.
func (m *Model) followSessions() {
	// The loss of the connection clears the screen of menus and dialogs, so the choice comes after it.
	if !m.sessions.ended || m.done || m.pop != nil || m.machine.all != nil && !m.away() {
		return
	}
	m.show(m.sessions.win)
}
