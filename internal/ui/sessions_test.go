package ui

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// machineSessions stand for those of the machine, in memory.
type machineSessions struct {
	list     []SessionInfo
	programs []string
	unread   error
	done     []string
}

func withSessions(f *fixture) (*machineSessions, *Sessions) {
	s := &machineSessions{
		list: []SessionInfo{{"default", SessionRunning}, {"old", SessionStopped}, {"work", SessionRunning}},
	}
	s.programs = []string{"claude (agent) in api", "bash in web"}
	note := func(what string, state string) func(string) error {
		return func(name string) error {
			s.done = append(s.done, what+" "+name)
			for i := range s.list {
				if s.list[i].Name == name && state != "" {
					s.list[i].State = state
				}
			}
			return nil
		}
	}
	control := &Sessions{
		Current:  "default",
		List:     func() ([]SessionInfo, error) { return slices.Clone(s.list), nil },
		Programs: func(string) ([]string, error) { return slices.Clone(s.programs), s.unread },
		Check: func(name string) error {
			if name == "work" {
				return errors.New("there is a session \"work\" already")
			}
			return nil
		},
		Restart: note("restart", ""), Stop: note("stop", SessionStopped), Delete: note("delete", ""),
	}
	f.model.side.Sessions = control
	return s, control
}

// button clicks the button of the sessions window with that label.
func (f *fixture) button(label string) {
	f.t.Helper()
	list, ok := f.model.pop.(*searchList)
	if !ok {
		f.t.Fatalf("no list\n%s", f.screen())
	}
	i := slices.IndexFunc(list.buttons, func(b listButton) bool { return b.label == label })
	f.on("choice:" + strconv.Itoa(i))
}

func (f *fixture) offers(want bool, label string) {
	f.t.Helper()
	list := f.model.pop.(*searchList)
	i := slices.IndexFunc(list.buttons, func(b listButton) bool { return b.label == label })
	if f.has("choice:"+strconv.Itoa(i)) != want {
		f.t.Errorf("%s is offered: %t\n%s", label, !want, f.screen())
	}
}

func openSessions(t *testing.T) (*fixture, *machineSessions, *Sessions) {
	f := start(t, wide, 30, panes)
	s, control := withSessions(f)
	f.on("menu")
	f.choose(sessionTitle)
	return f, s, control
}

func TestSessionEntryNeedsSessionsOfThisMachine(t *testing.T) {
	f := start(t, wide, 30, panes)
	f.on("menu")
	if slices.Contains(f.entries(), sessionTitle) {
		t.Error("the menu offers what cannot be done")
	}
	f.press("esc")
	if got := f.actions("session"); slices.Contains(got, "do:session") {
		t.Errorf("the search offers it: %q", got)
	}
}

func TestSessionWindowListsAndSwitches(t *testing.T) {
	f, _, control := openSessions(t)
	f.snapshot("sessions")
	f.offers(false, "Switch") // the current one is chosen at first
	f.offers(false, "Delete")
	f.on("row:work")
	f.offers(false, "Delete")
	f.button("Switch")
	if control.Next != "work" || !f.model.done || f.model.err != nil {
		t.Errorf("next %q, done %t, %v", control.Next, f.model.done, f.model.err)
	}
}

func TestSessionNewRestartAndDelete(t *testing.T) {
	f, s, control := openSessions(t)
	f.button("New")
	f.send(tea.PasteMsg{Content: "work"})
	f.press("enter")
	f.asks("Not done")
	f.press("enter")

	f.on("row:work")
	f.button("Restart")
	f.shows(true, "Restart session?", "keep running.")
	f.press("enter")
	f.on("row:old")
	f.offers(false, "Stop")
	f.offers(false, "Restart")
	f.button("Delete")
	f.press("enter") // Cancel is chosen
	if slices.Contains(s.done, "delete old") {
		t.Fatal("deleted without an answer")
	}
	f.button("Delete")
	f.on("choice:0")
	if want := []string{"restart work", "delete old"}; !slices.Equal(s.done, want) {
		t.Errorf("done %q, want %q", s.done, want)
	}

	f.button("New")
	f.send(tea.PasteMsg{Content: "fresh"})
	f.press("enter")
	if control.Next != "fresh" || !f.model.done {
		t.Errorf("next %q", control.Next)
	}
}

func TestSessionStopNamesWhatEnds(t *testing.T) {
	f, s, _ := openSessions(t)
	f.on("row:work")
	f.button("Stop")
	f.shows(true, "claude (agent) in api", "bash in web")
	f.press("enter") // Cancel is chosen
	if len(s.done) != 0 {
		t.Fatalf("done %q", s.done)
	}

	f.button("Stop")
	s.programs = append(s.programs, "vim in web")
	f.on("choice:0")
	f.shows(true, "Programs have started since you were asked.", "vim in web")
	if len(s.done) != 0 {
		t.Fatalf("stopped what was not named: %q", s.done)
	}
	f.on("choice:0")
	if !slices.Equal(s.done, []string{"stop work"}) || f.model.done {
		t.Errorf("done %q", s.done)
	}
}

func TestSessionStopSaysWhatItCannotRead(t *testing.T) {
	f, s, _ := openSessions(t)
	s.unread = errors.New("no answer")
	f.on("row:work")
	f.button("Stop")
	f.shows(true, "cannot be read", "no answer", "ends all of them")
	f.on("choice:0")
	if !slices.Equal(s.done, []string{"stop work"}) {
		t.Errorf("done %q", s.done)
	}
}

func TestSessionStopOfTheCurrentOneOffersHowToGoOn(t *testing.T) {
	for _, choice := range []string{"Start again", "Switch", "Leave Crew", "esc"} {
		t.Run(choice, func(t *testing.T) {
			f, _, control := openSessions(t)
			f.button("Stop")
			f.on("choice:0")
			f.server.Close()
			f.send(wakeMsg{})
			if f.model.done || f.title() != "Session stopped" || !control.Stopped {
				t.Fatalf("done %t, %v\n%s", f.model.done, f.model.err, f.screen())
			}
			f.on("popupclose") // the choice stays
			if choice == "Switch" {
				f.on("row:work")
			}
			if choice == "esc" {
				f.send(keys("esc")...)
			} else {
				f.button(choice)
			}
			want := map[string]string{"Start again": "default", "Switch": "work"}[choice]
			if !f.model.done || f.model.err != nil || control.Next != want {
				t.Errorf("done %t, %v, next %q", f.model.done, f.model.err, control.Next)
			}
		})
	}
}

func TestSessionLeavingWaitsForUnsavedWork(t *testing.T) {
	for _, leave := range []string{"Stop", "Switch"} {
		t.Run(leave, func(t *testing.T) {
			f := startClosing(t)
			s, control := withSessions(f.fixture)
			f.open(WorkAtRisk)
			f.model.showSessions()
			f.send(wakeMsg{})
			if leave == "Switch" {
				f.on("row:work")
				f.button("Switch")
			} else {
				f.button("Stop")
				f.on("choice:0")
			}
			f.shows(true, "cannot be kept as a draft")
			f.press("esc")
			if f.model.done || len(s.done) != 0 || control.Next != "" {
				t.Errorf("left with unsaved work: %q %q", s.done, control.Next)
			}
		})
	}
}

func TestSessionsOnAPhone(t *testing.T) {
	f := startSide(t, 40, 30, &Sidebar{}, panes)
	withSessions(f)
	f.line("do:session")
	f.on("row:work")
	f.snapshot("sessions_narrow")
	f.button("Stop")
	f.snapshot("sessions_stop_narrow")
	if !strings.Contains(f.screen(), "claude (agent)") {
		t.Error("the programs are not named")
	}
}
