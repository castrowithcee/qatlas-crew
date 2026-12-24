package server

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func history(c *testClient, pane state.ID) string {
	c.t.Helper()
	var out api.PaneText
	c.must(api.MethodPaneRead, api.PaneRead{Pane: pane, Source: api.SourceHistory}, &out)
	return out.Text
}

// wantCleared checks that of the old output only the typed line is left.
func wantCleared(c *testClient, pane state.ID) {
	c.t.Helper()
	if text := history(c, pane); strings.Contains(text, "old") || !strings.Contains(text, "$ typed") {
		c.t.Errorf("text %q", text)
	}
}

// clears is how often the client was told that the pane was cleared.
func (c *testClient) clears(pane state.ID) (n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.events {
		if e.name == state.EvPaneCleared && e.Pane == pane {
			n++
		}
	}
	return n
}

func TestPaneClearOnTheAlternateScreen(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := starter.next(t)
	term.print(t, "main\x1b[?1049halt app")
	c.waitScreen(made.Pane, "alt app")
	c.must(api.MethodPaneClear, api.Target{ID: made.Pane}, nil)
	// Events come before the screens that follow them.
	term.print(t, " more")
	c.waitScreen(made.Pane, "alt app more")
	if n := c.clears(made.Pane); n != 0 {
		t.Errorf("%d events", n)
	}
}

func TestPaneClear(t *testing.T) {
	t.Log("measuring the checks")
	old := strings.Repeat("old\r\n", 40)
	for name, tc := range map[string]struct{ before, after string }{
		"at once":                     {"", ""},
		"after an unfinished control": {"\x1b[", "m"},
	} {
		t.Run(name, func(t *testing.T) {
			fake := newFake()
			h := startHolder(t, fake, 0)
			s := h.server()
			c, _ := s.attach(80, 24)
			made := c.space(api.Launch{})
			term := fake.next(t)
			term.print(t, old+"$ typed"+tc.before)
			c.waitScreen(made.Pane, "$ typed")
			input := term.typed()
			c.must(api.MethodPaneClear, api.Target{ID: made.Pane}, nil)
			testutil.WaitFor(t, deadline, "the event", func() bool { return c.clears(made.Pane) == 1 })
			if got := term.typed(); got != input {
				t.Errorf("the program got %q", got)
			}
			after := uint64(0)
			err := c.call(api.MethodPaneWait, api.PaneWait{Pane: made.Pane, Text: "old", After: &after, TimeoutMS: 1}, nil)
			var refused *proto.Error
			if !errors.As(err, &refused) || refused.Code != api.CodeTimeout {
				t.Errorf("wait: %v", err)
			}
			if tc.after != "" {
				term.print(t, tc.after+" done")
				c.waitScreen(made.Pane, "$ typed done")
			}
			wantCleared(c, made.Pane)

			// The next server takes over while this one is still there, as
			// after a crash: nothing is saved on the way out.
			next := h.server()
			c, _ = next.attach(80, 24)
			c.waitScreen(made.Pane, "$ typed")
			wantCleared(c, made.Pane)
		})
	}
}
