package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func (c *testClient) link(pane state.ID, col int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v := c.views[pane]; v != nil && v.Screen() != nil {
		return v.Screen().Cells[col].Link
	}
	return ""
}

// The form ls --hyperlink writes reaches a client that takes links.
func TestLinksReachTheClient(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c := s.connect(proto.CapScreenDelta, proto.CapScreenLinks)
	c.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil)
	pane := c.space(api.Launch{}).Pane
	term := fake.next(t)
	testutil.WaitFor(t, deadline, "the program", func() bool { return c.state().Panes[0].Status == api.StatusRunning })
	term.print(t, "\x1b]8;;file://host.invalid/tmp/a\x07a\x1b]8;;\x07 \x1b]8;;https://example.invalid/ü\x1b\\b\x1b]8;;\x1b\\")
	testutil.WaitFor(t, deadline, "the links", func() bool {
		return c.link(pane, 0) == "file://host.invalid/tmp/a" && c.link(pane, 1) == "" &&
			c.link(pane, 2) == "https://example.invalid/%C3%BC"
	})
}

func TestWireLink(t *testing.T) {
	for in, want := range map[string]string{
		"http://a/x": "http://a/x", "http://a/\x1b": "", "http://a/\u009c": "", "http://a/é": "http://a/%C3%A9",
	} {
		if got := wireLink(in); got != want {
			t.Errorf("wireLink(%q) = %q, want %q", in, got, want)
		}
	}
}
