package client

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func put(t *testing.T, c *Client, background bool) {
	t.Helper()
	err := errors.New("no answer")
	c.SetBackground(background, func(e error) { err = e })
	settle(t, c)
	if err != nil {
		t.Fatalf("background %v: %v", background, err)
	}
}

func TestBackgroundAndBack(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	pane := c.Focused()
	full := clienttest.Screen(4, 1, "one")
	images := func() {
		s.Show(pane, full)
		s.Place(proto.Placements{Pane: string(pane), Revision: 1, List: []proto.ImagePlacement{{Key: 7}}})
		s.Pixels(chunk(pane, 0, 1, 2, 3))
	}
	images()
	s.Notification(api.Notification{ID: 1})
	settle(t, c)

	put(t, c, true)
	if c.Screen(pane) != nil || c.Placements(pane) != nil || c.Focused() != "" || c.Notifications() != nil {
		t.Error("the client kept what it saw")
	}
	s.SetAgents(c.Spaces()[0].ID, api.AgentBlocked)
	s.Describe(api.Pane{ID: pane, Status: api.StatusRunning, Agent: "claude", AgentStatus: api.AgentBlocked})
	s.Change(func(st *state.Session) { st.NewSpace("two", "") })
	settle(t, c)
	if c.Pane(pane).AgentStatus != api.AgentBlocked || c.AgentStatus(c.Spaces()[0].ID) != api.AgentBlocked ||
		len(c.Spaces()) != 2 {
		t.Error("the client does not follow the session")
	}

	put(t, c, false)
	if c.Focused() != pane {
		t.Errorf("back at %q, was at %q", c.Focused(), pane)
	}
	images() // from the start, which the client must not take for a continuation
	s.Pixels(chunk(pane, 3, 4, 5, 6))
	settle(t, c)
	if _, ok := c.Picture(pane, 7); !ok || c.Screen(pane) == nil {
		t.Error("the screen or the image is missing")
	}
}

func TestAttachBackground(t *testing.T) {
	s, conn := clienttest.Start(t, nil)
	c, err := AttachBackground(conn, api.Size{Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	settle(t, c)
	if got := s.Requests(); len(got) != 0 || len(c.Spaces()) != 0 {
		t.Errorf("the client asked for %v", got)
	}
	s.Change(oneSpace)
	testutil.WaitFor(t, deadline, "the space", func() bool {
		if err := c.Sync(); err != nil {
			t.Fatal(err)
		}
		return len(c.Spaces()) == 1
	})
	if c.Focused() != "" {
		t.Error("a client in the background looks at a pane")
	}
	put(t, c, false)
	if c.Focused() == "" {
		t.Error("the client sees nothing in the foreground")
	}
}

func TestOlderServerHasNoBackground(t *testing.T) {
	s, conn := clienttest.Start(t, oneSpace, proto.CapBackground)
	if _, err := AttachBackground(conn, api.Size{Cols: 80, Rows: 24}); !errors.Is(err, ErrNoBackground) {
		t.Fatalf("got %v", err)
	}
	c, err := Attach(conn, api.Size{Cols: 80, Rows: 24}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	c.SetBackground(true, func(e error) { err = e })
	settle(t, c)
	if got := s.Requests(); !errors.Is(err, ErrNoBackground) || len(got) != 0 || c.Focused() == "" {
		t.Errorf("got %v, asked for %v", err, got)
	}
}
