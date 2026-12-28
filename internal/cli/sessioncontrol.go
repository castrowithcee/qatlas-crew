package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// programsTimeout is how long a server may take to tell what runs in it.
const programsTimeout = 10 * time.Second

// sessionControl is what the user interface of the session current may do with the sessions below l.
func sessionControl(l store.Layout, current string) *ui.Sessions {
	with := func(do func(*session.Session) error) func(string) error {
		return func(name string) error {
			s, err := session.Open(l, name)
			if err != nil {
				return err
			}
			return do(s)
		}
	}
	return &ui.Sessions{
		Current: current,
		List:    func() ([]ui.SessionInfo, error) { return sessionInfos(l) },
		Programs: func(name string) ([]string, error) {
			s, err := session.Open(l, name)
			if err != nil {
				return nil, err
			}
			return sessionPrograms(s)
		},
		Check:   func(name string) error { return checkNewSession(l, name) },
		Restart: with((*session.Session).Restart),
		Stop:    with((*session.Session).Stop),
		Delete:  with(func(s *session.Session) error { return deleteStopped(l, s) }),
	}
}

func sessionInfos(l store.Layout) ([]ui.SessionInfo, error) {
	sessions, err := session.List(l)
	if err != nil {
		return nil, err
	}
	var out []ui.SessionInfo
	for _, s := range sessions {
		out = append(out, ui.SessionInfo{Name: s.Name, State: sessionState(s)})
	}
	return out, nil
}

// checkNewSession rejects a name that no session can have, or that one has already, however it is spelled.
func checkNewSession(l store.Layout, name string) error {
	if _, err := session.Open(l, name); err != nil {
		return err
	}
	sessions, err := session.List(l)
	if err != nil {
		return err
	}
	for _, s := range sessions {
		if strings.EqualFold(s.Name, name) {
			return fmt.Errorf("there is a session %q already", s.Name)
		}
	}
	return nil
}

// deleteStopped is Delete for a session that nothing runs in, as it was shown to the user.
func deleteStopped(l store.Layout, s *session.Session) error {
	sessions, err := sessionInfos(l)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(sessions, func(one ui.SessionInfo) bool {
		return one.Name == s.Name() && one.State != ui.SessionStopped
	}) {
		return fmt.Errorf("session %q is not stopped any more", s.Name())
	}
	return s.Delete()
}

// sessionPrograms names what runs in the panes of a session, one entry per pane. It never starts a server.
func sessionPrograms(s *session.Session) ([]string, error) {
	conn, err := s.Connect()
	if errors.Is(err, session.ErrNotRunning) && s.HoldsPrograms() {
		return nil, errors.New("its server does not run, but its programs do")
	}
	if err != nil {
		return nil, err
	}
	l := &link{conn: conn, session: s.Name()}
	defer l.close()
	limit := time.AfterFunc(programsTimeout, l.close)
	defer limit.Stop()
	st, err := l.state()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range st.Panes {
		if p.Status == api.StatusFailed {
			continue
		}
		var running api.Processes
		if err := l.call(api.MethodPaneProcesses, api.Target{ID: p.ID}, &running); err != nil {
			return nil, err
		}
		name := programName(p, running)
		if space := st.spaceOf(p.ID); space != "" {
			name += " in " + space
		}
		out = append(out, name)
	}
	return out, nil
}

// programName is what runs in a pane. What an agent starts comes and goes and is part of it.
func programName(p api.Pane, running api.Processes) string {
	if p.Agent != "" {
		return p.Agent + " (agent)"
	}
	var names []string
	add := func(name string) {
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(running.Foreground) > 0 {
		add(running.Foreground[0].Name) // the leader of the job
	}
	for _, one := range running.Background {
		add(one.Name)
	}
	if len(names) == 0 { // not every system tells
		add(p.Program)
	}
	if len(names) == 0 {
		return "a program"
	}
	return strings.Join(names, ", ")
}

// spaceOf is the name of the space that has the pane, "" if none has.
func (v view) spaceOf(pane state.ID) string {
	for _, sp := range v.Spaces {
		for _, t := range sp.Tabs {
			if t.Pane.ID == pane {
				return sp.Name
			}
		}
	}
	return ""
}
