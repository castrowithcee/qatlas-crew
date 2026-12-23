package server

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func (c *testClient) eventCount(name string) (n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.events {
		if e.name == name {
			n++
		}
	}
	return n
}

func TestBellReachesTheClientThatActs(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	other, _ := s.attach(80, 24)
	c.typeText(pane, "x")
	term.print(t, "\a")
	if e := c.waitEvent(api.EventBell, func(api.Event) bool { return true }); e.Pane != pane {
		t.Errorf("bell %+v", e)
	}
	term.print(t, "done")
	other.waitScreen(pane, "done")
	if n := other.eventCount(api.EventBell); n != 0 {
		t.Errorf("the other client got %d bells", n)
	}
	c.conn.Close()
	wait(t, "the client to leave", c.ended)
	testutil.WaitFor(t, deadline, "the server to notice", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.active == nil
	})
	term.print(t, "\a")
	other.waitEvent(api.EventBell, func(api.Event) bool { return true })
}

func TestManyBellsHoldUpNobody(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	other, _ := s.attach(80, 24)
	c.typeText(pane, "x")
	started := time.Now()
	const writes = 200
	for range writes {
		term.print(t, strings.Repeat("\a", 1000))
	}
	term.print(t, "done")
	c.waitScreen(pane, "done")
	other.waitScreen(pane, "done")
	most := int(time.Since(started)/bellGap) + 1
	if n := c.eventCount(api.EventBell); n < 1 || n > most {
		t.Errorf("%d bells for %d, want 1 to %d", n, writes*1000, most)
	}
}

func TestBellWithoutAClientIsDropped(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	c.conn.Close()
	wait(t, "the client to leave", c.ended)
	testutil.WaitFor(t, deadline, "the server to notice", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.active == nil
	})
	term.print(t, "\aquiet")
	term.print(t, ".") // taken once the bell is dealt with
	next, _ := s.attach(80, 24)
	next.waitScreen(pane, "quiet")
	if n := next.eventCount(api.EventBell); n != 0 {
		t.Errorf("a later client got %d bells", n)
	}
}
