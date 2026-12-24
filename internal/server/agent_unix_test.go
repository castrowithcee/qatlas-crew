//go:build unix

package server

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestAgentStoppedInARealShell(t *testing.T) {
	tr := track(t)
	s := startServer(t, pty.Native{})
	c, _ := s.attach(80, 24)
	l, _, agent, _ := shellLaunch(t, tr)
	l.Command = append(l.Command, "-i")
	pane := c.space(l).Pane
	c.typeText(pane, envProgram+"=agent "+agent+"\r")
	c.waitStatus(pane, "claude", api.AgentIdle)
	c.typeText(pane, "work\r")
	c.waitStatus(pane, "claude", api.AgentWorking)

	inFront := func(want bool) {
		t.Helper()
		testutil.WaitFor(t, deadline, "the look at the foreground", func() bool {
			p := s.pane(pane)
			p.infoMu.Lock()
			defer p.infoMu.Unlock()
			return p.tracker.Behind() != want
		})
	}
	for range 2 {
		c.typeText(pane, "\x1a") // ctrl+z
		inFront(false)
		c.typeText(pane, "echo in' 'between\r")
		c.waitScreen(pane, "in between")
		c.typeText(pane, "fg\r")
		inFront(true)
		c.typeText(pane, "work\r")
		c.waitScreen(pane, "esc to interrupt")
	}
	c.mu.Lock()
	worked := false
	for _, e := range c.events {
		if e.name != state.EvPaneUpdated || e.Pane != pane || e.Info == nil {
			continue
		}
		worked = worked || e.Info.AgentStatus == api.AgentWorking
		// An agent that has drawn nothing yet may rest, but is not done.
		if known := []string{api.AgentWorking, api.AgentIdle}; worked &&
			(e.Info.Agent != "claude" || !slices.Contains(known, e.Info.AgentStatus)) {
			t.Errorf("while stopped and continued: %q %q", e.Info.Agent, e.Info.AgentStatus)
		}
	}
	c.mu.Unlock()
	if n := s.finished(pane); n != 0 {
		t.Errorf("finished %d times", n)
	}

	c.waitStatus(pane, "claude", api.AgentWorking)
	c.typeText(pane, "\x1a")
	inFront(false)
	c.typeText(pane, "kill -9 %1\r")
	c.waitStatus(pane, "", "")
}
