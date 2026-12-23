package server

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func run(c *testClient, pane state.ID, kind string) (out api.CommandStarted) {
	c.t.Helper()
	c.must(api.MethodCommandRun, api.CommandRun{Pane: pane, Type: kind, Command: "tool", Label: "Tool",
		Cols: 40, Rows: 10}, &out)
	return out
}

func waitKilled(t *testing.T, f *fakeTerm) {
	t.Helper()
	testutil.WaitFor(t, deadline, "the program to be ended", f.isKilled)
}

func wantCall(t *testing.T, term *fakeTerm, pane state.ID) {
	t.Helper()
	if !slices.Equal(term.opts.Command, pty.CommandShell("tool")) {
		t.Errorf("command %q", term.opts.Command)
	}
	if !slices.Contains(term.opts.Env, "QCREW_ACTIVE_PANE_ID="+string(pane)) {
		t.Errorf("environment %q", term.opts.Env)
	}
}

func TestBackgroundCommand(t *testing.T) {
	s, fake, c, _, pane := onePane(t)
	if out := run(c, pane, api.CommandBackground); out.Pane != "" {
		t.Errorf("pane %q", out.Pane)
	}
	term := fake.next(t)
	wantCall(t, term, pane)
	term.exit(pty.Result{ExitCode: 3})
	e := c.waitEvent(api.EventCommandEnded, func(api.Event) bool { return true })
	if e.Code != 3 || e.Text != "Tool" || e.Pane != "" {
		t.Errorf("event %+v", e)
	}
	waitKilled(t, term) // ends what the command left behind

	run(c, pane, api.CommandBackground)
	running := fake.next(t)
	s.stop()
	if !running.isKilled() {
		t.Error("the command outlived the server")
	}
}

// A real program: the exit code arrives.
func TestBackgroundCommandOfTheSystem(t *testing.T) {
	s := startServer(t, pty.Native{})
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	c.must(api.MethodCommandRun, api.CommandRun{Pane: made.Pane, Type: api.CommandBackground, Command: "exit 7"}, nil)
	if e := c.waitEvent(api.EventCommandEnded, func(api.Event) bool { return true }); e.Code != 7 {
		t.Errorf("event %+v", e)
	}
}

func TestCommandInAPane(t *testing.T) {
	_, fake, c, _, pane := onePane(t)
	out := run(c, pane, api.CommandInPane)
	term := fake.next(t)
	wantCall(t, term, pane)
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	if out.Pane == pane || st.View.Pane != out.Pane || len(st.Panes) != 2 {
		t.Errorf("made %q, view %+v", out.Pane, st.View)
	}
}

func TestPopup(t *testing.T) {
	s, fake, c, _, pane := onePane(t)
	out := run(c, pane, api.CommandInPopup)
	term := fake.next(t)
	wantCall(t, term, pane)
	term.print(t, "in the popup")
	c.waitScreen(out.Pane, "in the popup")
	c.sends(term, "a", api.MethodPaneInput, api.PaneInput{Pane: out.Pane, Data: []byte("a")})
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	if len(st.Spaces[0].Tabs[0].PaneIDs()) != 1 || st.View.Pane != pane || len(st.Panes) != 2 {
		t.Errorf("the popup changed the layout: %+v", st.View)
	}
	c.wantCode(api.CodeInvalid, api.MethodCommandRun,
		api.CommandRun{Pane: pane, Type: api.CommandInPopup, Command: "tool", Cols: 1, Rows: 1})

	term.exit(pty.Result{})
	c.waitEvent(api.EventCommandEnded, func(e api.Event) bool { return e.Pane == out.Pane })
	waitKilled(t, term)
	c.wantCode(api.CodeNotFound, api.MethodPaneInput, api.PaneInput{Pane: out.Pane, Data: []byte("a")})

	// Closed by the user.
	out = run(c, pane, api.CommandInPopup)
	term = fake.next(t)
	c.must(api.MethodPopupClose, api.Target{ID: out.Pane}, nil)
	waitKilled(t, term)

	// The client goes.
	other, _ := s.attach(80, 24)
	run(other, pane, api.CommandInPopup)
	term = fake.next(t)
	other.conn.Close()
	waitKilled(t, term)

	// The server stops.
	run(c, pane, api.CommandInPopup)
	term = fake.next(t)
	s.stop()
	if !term.isKilled() {
		t.Error("the popup outlived the server")
	}
}
