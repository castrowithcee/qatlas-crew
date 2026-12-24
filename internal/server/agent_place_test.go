package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func (s *testServer) finished(id state.ID) uint64 {
	_, n := s.pane(id).about()
	return n
}

// The first case is detection_text_stays_at_bottom_when_viewport_is_scrolled
// of herdr (src/pane/terminal.rs, Apache-2.0, see THIRD_PARTY_NOTICES.md).
func TestDetectionReadsTheEndOfTheOutput(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	for _, screen := range []string{
		lines(100),
		strings.Repeat("\r\n", 30) + "\r\n  \x1b[7m   \x1b[0m\r\n日本語テスト ABC 123  \r\n" + strings.Repeat("─", 90) + "\r\n\r\n",
		"\x1b[H\x1b[2J\r\n\r\n  the middle\x1b[20;70Hend",
	} {
		c.must(api.MethodPaneScrollTo, api.PaneScrollTo{Pane: pane, Offset: 0}, nil)
		seen := s.pane(pane).outputs.Load()
		term.print(t, screen)
		testutil.WaitFor(t, deadline, "the output", func() bool { return s.pane(pane).outputs.Load() > seen })
		want, ok := s.pane(pane).agentInput()
		if !ok || want.Screen == "" {
			t.Fatalf("no input: %+v", want)
		}
		c.must(api.MethodPaneScroll, api.PaneScroll{Pane: pane, Lines: 10}, nil)
		got, ok := s.pane(pane).agentInput()
		if !ok || got != want {
			t.Errorf("scrolled back %q, want %q", got.Screen, want.Screen)
		}
		c.waitScreenStatus(pane, "the view to stay", func(st proto.Status) bool { return st.Scroll.Offset == 10 })
	}
}

func TestAgentIsFollowedWhileScrolledBack(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	term.front(claudeJob)
	line := strings.Repeat("─", 40)
	show := func(name string) {
		t.Helper()
		screen := strings.Repeat("\n", 40) + fmt.Sprintf(agentScreens[name], line, line)
		term.print(t, strings.ReplaceAll(screen, "\n", "\r\n"))
	}
	show("rest")
	c.waitStatus(pane, "claude", api.AgentIdle)
	c.must(api.MethodPaneScroll, api.PaneScroll{Pane: pane, Lines: 10}, nil)
	for _, step := range [][2]string{{"work", api.AgentWorking}, {"ask", api.AgentBlocked}, {"work", api.AgentWorking}, {"rest", api.AgentIdle}} {
		show(step[0])
		c.waitStatus(pane, "claude", step[1])
	}
	if n := s.finished(pane); n != 1 {
		t.Errorf("finished %d times", n)
	}
	if got := c.status(pane).Scroll.Offset; got < 10 {
		t.Errorf("the view has moved to %d", got)
	}
}

func TestDoneWithoutFocus(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	command := s.connect() // not attached
	made := api.Created{Space: c.state().View.Space, Tab: c.state().View.Tab, Pane: pane}
	c.must(api.MethodClientFocus, api.ClientFocus{}, nil)
	term.print(t, report("working"))
	c.waitStatus(pane, "claude", api.AgentWorking)
	term.print(t, report("idle"))
	c.waitStatus(pane, "claude", api.AgentDone)
	command.wantState("nobody looked", made, "done done done")

	c.must(api.MethodClientFocus, api.ClientFocus{Focused: true}, nil)
	c.waitStatus(pane, "claude", api.AgentIdle)
	c.wantState("back at the terminal", made, "idle idle idle")
	command.wantState("a command afterwards", made, "idle idle idle")
}

func TestSuspendedAgentIsKept(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	running := claudeJob
	running.ID = pty.ProcessID{PID: 21, Start: 7000}
	term.front(running)
	c.must(api.MethodPaneReportAgent, claudeReport(pane, "first", 1), nil)
	r := claudeReport(pane, "first", 2)
	r.State = api.AgentWorking
	c.must(api.MethodPaneReportAgent, r, nil)
	c.waitStatus(pane, "claude", api.AgentWorking)

	term.place(running.ID, pty.Behind)
	term.front(shellJob)
	term.print(t, "$ ")
	behind := func() (out bool) {
		p := s.pane(pane)
		p.infoMu.Lock()
		defer p.infoMu.Unlock()
		return p.tracker.Behind()
	}
	testutil.WaitFor(t, deadline, "the look at the shell", behind)
	if info, _ := s.pane(pane).about(); info.AgentStatus != api.AgentWorking || s.finished(pane) != 0 {
		t.Errorf("suspended: %+v", info)
	}
	if got := s.sessionOf(pane); got != "first" {
		t.Errorf("session %q", got)
	}

	// The hook of another one in front of it may be ahead of the watcher.
	second := claudeJob
	second.ID = pty.ProcessID{PID: 31, Start: 9000}
	term.front(second)
	c.must(api.MethodPaneReportAgent, claudeReport(pane, "second", 3), nil)
	if got := s.sessionOf(pane); got != "second" || behind() {
		t.Errorf("session %q", got)
	}
}
