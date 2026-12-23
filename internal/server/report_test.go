package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

var (
	shellJob  = pty.Process{Name: "sh", Args: []string{"-sh"}, Own: true}
	claudeJob = pty.Process{Name: "claude", Args: []string{"claude"}}
)

func claudeReport(pane state.ID, id string, seq uint64) api.PaneReportAgent {
	return api.PaneReportAgent{Pane: pane, Source: "qcrew:claude", Agent: "claude", SessionID: id, Seq: seq, Start: "startup"}
}

func (s *testServer) sessionOf(id state.ID) string {
	if p := s.pane(id); p != nil {
		if a := p.session(); a != nil {
			return a.ID
		}
	}
	return ""
}

func TestReportAgent(t *testing.T) {
	dir := t.TempDir()
	fake := newFake()
	s := startSaved(t, fake, dir, 10*time.Millisecond)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.front(shellJob)
	term.print(t, "$ ")

	c.must(api.MethodPaneReportAgent, claudeReport(made.Pane, "no-agent-there", 1), nil)
	if got := s.sessionOf(made.Pane); got != "" {
		t.Fatalf("session %q without an agent", got)
	}
	if c.call(api.MethodPaneReportAgent, claudeReport("pn_999", "id", 2), nil) == nil {
		t.Error("an unknown pane was taken")
	}
	bad := claudeReport(made.Pane, "id", 3)
	bad.Resume = []string{"/bin/claude"}
	if c.call(api.MethodPaneReportAgent, bad, nil) == nil {
		t.Error("a path as program was taken")
	}

	// The hook may be ahead of the watcher.
	term.front(claudeJob)
	r := claudeReport(made.Pane, "the-session", 4)
	r.State = api.AgentBlocked
	c.must(api.MethodPaneReportAgent, r, nil)
	if got := s.sessionOf(made.Pane); got != "the-session" {
		t.Fatalf("session %q", got)
	}
	c.waitStatus(made.Pane, "claude", api.AgentBlocked)
	testutil.WaitFor(t, deadline, "the save", func() bool { return strings.Contains(savedState(dir), "the-session") })

	term.front(shellJob)
	term.print(t, "$ ")
	testutil.WaitFor(t, deadline, "the end of the session", func() bool {
		return !strings.Contains(savedState(dir), "the-session")
	})
}

func TestSessionOutlivesStop(t *testing.T) {
	dir := t.TempDir()
	fake := newFake()
	s := startSaved(t, fake, dir, time.Hour)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.front(claudeJob)
	term.print(t, "ready")
	c.waitScreen(made.Pane, "ready") // the pane has its program
	c.must(api.MethodPaneReportAgent, claudeReport(made.Pane, "the-session", 1), nil)
	s.stop()

	fake = newFake()
	s = startSaved(t, fake, dir, time.Hour)
	fake.next(t).front(shellJob)
	if got := s.sessionOf(made.Pane); got != "the-session" {
		t.Errorf("session %q", got)
	}
}

func TestContinuedSession(t *testing.T) {
	for _, ended := range []bool{false, true} {
		fake := newFake()
		h := startHolder(t, fake, 0)
		s := h.server()
		c, _ := s.attach(80, 24)
		made := c.space(api.Launch{})
		term := fake.next(t)
		term.front(claudeJob)
		term.print(t, "ready")
		c.waitScreen(made.Pane, "ready") // the pane has its program
		c.must(api.MethodPaneReportAgent, claudeReport(made.Pane, "the-session", 1), nil)
		if got := s.sessionOf(made.Pane); got != "the-session" {
			t.Fatalf("session %q before the change of server", got)
		}
		s.leave()
		if ended {
			term.front(shellJob)
		}
		s = h.server()
		c, _ = s.attach(80, 24)
		if ended {
			testutil.WaitFor(t, deadline, "the end of the session", func() bool { return s.sessionOf(made.Pane) == "" })
			continue
		}
		c.waitStatus(made.Pane, "claude", api.AgentIdle)
		if got := s.sessionOf(made.Pane); got != "the-session" {
			t.Errorf("session %q", got)
		}
	}
}

func TestBrokenSavedSession(t *testing.T) {
	for _, broken := range []string{`7`, `{"source":"qcrew:claude","agent":"claude","id":7}`, `{"source":"other"}`} {
		dir := t.TempDir()
		fake := newFake()
		s := startSaved(t, fake, dir, time.Hour)
		c, _ := s.attach(80, 24)
		made := c.space(api.Launch{})
		term := fake.next(t)
		term.front(claudeJob)
		term.print(t, "ready")
		c.waitScreen(made.Pane, "ready") // the pane has its program
		c.must(api.MethodPaneReportAgent, claudeReport(made.Pane, "the-session", 1), nil)
		s.stop()

		file := filepath.Join(dir, "state.json")
		data := savedState(dir)
		from := strings.Index(data, `"session":{"source"`)
		if from < 0 {
			t.Fatalf("saved: %s", data)
		}
		to := from + strings.Index(data[from:], "}") + 1
		if err := os.WriteFile(file, []byte(data[:from]+`"session":`+broken+data[to:]), 0o600); err != nil {
			t.Fatal(err)
		}

		fake = newFake()
		s = startSaved(t, fake, dir, time.Hour)
		fake.next(t)
		c, _ = s.attach(80, 24)
		if st := c.state(); len(st.Panes) != 1 || st.Panes[0].ID != made.Pane || st.Notice != "" {
			t.Errorf("%s: restored %+v, notice %q", broken, st.Panes, st.Notice)
		}
		if got := s.sessionOf(made.Pane); got != "" {
			t.Errorf("%s: session %q", broken, got)
		}
	}
}
