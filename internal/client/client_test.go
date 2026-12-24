package client

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const deadline = 30 * time.Second

func attach(t *testing.T, setup func(*state.Session)) (*clienttest.Server, *Client) {
	t.Helper()
	s, conn := clienttest.Start(t, setup)
	c, err := Attach(conn, api.Size{Cols: 80, Rows: 24}, "/work")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return s, c
}

func oneSpace(s *state.Session) { s.NewSpace("one", "") }

// settle takes in everything until the server has answered all requests.
func settle(t *testing.T, c *Client) {
	t.Helper()
	for range 3 { // answers may cause further requests
		answered := false
		c.Call(api.MethodStateGet, nil, func(json.RawMessage, error) { answered = true })
		testutil.WaitFor(t, deadline, "the answers", func() bool {
			if err := c.Sync(); err != nil {
				t.Fatal(err)
			}
			return answered
		})
	}
}

func TestAttachCreatesTheFirstSpace(t *testing.T) {
	s, c := attach(t, nil)
	settle(t, c)
	sp, tab := c.Tab()
	if tab == nil || c.Focused() != tab.PaneIDs()[0] || len(c.Spaces()) != 1 || c.Spaces()[0] != sp {
		t.Fatalf("no space to look at: %v", c.Spaces())
	}
	got := s.Requests()
	if len(got) != 1 || !strings.Contains(got[0].Params, `"dir":"/work"`) {
		t.Errorf("got %v", got)
	}

	s, c = attach(t, oneSpace)
	settle(t, c)
	if got := s.Requests(); len(got) != 0 || c.Focused() == "" {
		t.Errorf("a session with a space got %v", got)
	}
}

func TestAttachFails(t *testing.T) {
	for _, code := range []string{api.CodeInvalid, ""} {
		s, conn := clienttest.Start(t, nil)
		s.Refuse(api.MethodClientAttach, code)
		if code == "" {
			s.Close()
		}
		c, err := Attach(conn, api.Size{Cols: 80, Rows: 24}, "")
		if err == nil || c != nil || (code == "") != errors.Is(err, ErrClosed) {
			t.Errorf("code %q: %v", code, err)
		}
	}
	s, conn := clienttest.Start(t, nil)
	s.Refuse(api.MethodSpaceCreate, api.CodeInternal)
	c, err := Attach(conn, api.Size{Cols: 80, Rows: 24}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := waitEnd(t, c); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("without a first space: %v", err)
	}
}

func waitEnd(t *testing.T, c *Client) (err error) {
	t.Helper()
	for err == nil {
		select {
		case <-c.Wake():
			err = c.Sync()
		case <-time.After(deadline):
			t.Fatal("the client does not notice the end")
		}
	}
	return err
}

// What the user does after a request that moves the focus must go to where the
// focus is then.
func TestOrderedWaitsForTheFocus(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	first := c.Focused()
	var seen []state.ID
	look := func() { seen = append(seen, c.Focused()) }
	c.Ordered(look)
	c.Act(api.MethodPaneSplit, api.PaneSplit{Pane: first, Direction: api.Right, Focus: true})
	c.Ordered(look)
	c.Ordered(func() {
		look()
		c.Act(api.MethodPaneFocusDirection, api.PaneDirection{Pane: c.Focused(), Direction: api.Left})
	})
	c.Ordered(look)
	settle(t, c)
	if len(seen) != 4 || seen[0] != first || seen[1] == first || seen[2] != seen[1] || seen[3] != first {
		t.Errorf("focus was %v, first is %s", seen, first)
	}
	want := []string{api.MethodPaneSplit, api.MethodPaneFocusDirection}
	if got := clienttest.Methods(s.Requests()); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestSendLatest(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	for i := range 100 {
		c.SendLatest("scroll", api.MethodPaneScrollTo, api.PaneScrollTo{Offset: i})
	}
	settle(t, c)
	got := s.Requests()
	if len(got) != 2 || !strings.Contains(got[0].Params, `"offset":0`) || !strings.Contains(got[1].Params, `"offset":99`) {
		t.Errorf("got %v", got)
	}

	for i := range 3 {
		c.SendLatest("mouse", "move", i)
	}
	c.Flush("mouse")
	c.Send("press", nil)
	settle(t, c)
	if got := clienttest.Methods(s.Requests()); !slices.Equal(got, []string{"move", "move", "press"}) {
		t.Errorf("got %v", got)
	}
}

func TestStateFollowsOtherClients(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	pane := c.Focused()
	s.Change(func(st *state.Session) {
		if err := st.RenameSpace(st.Spaces[0].ID, "new name"); err != nil {
			t.Error(err)
		}
		if _, err := st.SplitPane(pane, state.Right, 0); err != nil {
			t.Error(err)
		}
	})
	testutil.WaitFor(t, deadline, "the new state", func() bool {
		if err := c.Sync(); err != nil {
			t.Fatal(err)
		}
		_, tab := c.Tab()
		return c.Spaces()[0].Name == "new name" && len(tab.PaneIDs()) == 2
	})
	s.Describe(api.Pane{ID: pane, Status: api.StatusRunning, Title: "vim"})
	testutil.WaitFor(t, deadline, "the title", func() bool { return c.Sync() == nil && c.Pane(pane).Title == "vim" })
	s.Change(func(st *state.Session) {
		if err := st.ClosePane(pane); err != nil {
			t.Error(err)
		}
	})
	testutil.WaitFor(t, deadline, "the new focus", func() bool { return c.Sync() == nil && c.Focused() != pane })
}

func TestScreenGapAsksForAFullOne(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	pane := c.Focused()
	s.Show(pane, clienttest.Screen(4, 1, "one"))
	s.Show(pane, clienttest.Screen(4, 1, "one"))
	delta := proto.Screen{Delta: true, Base: 1, Cols: 4, Rows: 1, Status: proto.Status{Scroll: proto.Scroll{Total: 1}}}
	s.Show(pane, delta)
	s.Show(pane, delta)
	settle(t, c)
	if got := clienttest.Methods(s.Requests()); !slices.Equal(got, []string{proto.MethodScreenResync}) {
		t.Errorf("got %v", got)
	}
	s.Show(pane, clienttest.Screen(4, 1, "two"))
	settle(t, c)
	if got := c.Screen(pane).Cells[0].Text; got != "t" {
		t.Errorf("the screen starts with %q", got)
	}
}

func TestRefused(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	for _, code := range []string{api.CodeNotFound, api.CodeNotRunning, api.CodeStopping, api.CodePaneBusy} {
		s.Refuse("gone", code)
		c.Send("gone", nil)
		settle(t, c)
		if got := c.Refused(); got != "" {
			t.Errorf("%s: complains %q", code, got)
		}
	}
	s.Refuse("full", api.CodeInputFull)
	c.Send("full", nil)
	settle(t, c)
	if got := c.Refused(); got != "refused" {
		t.Errorf("got %q", got)
	}
	if got := c.Refused(); got != "" {
		t.Errorf("reported twice: %q", got)
	}
}

func TestConnectionEnds(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	s.Close()
	if err := waitEnd(t, c); !errors.Is(err, ErrClosed) {
		t.Errorf("got %v", err)
	}
	c.Send("anything", nil)
}

func TestPanicEndsTheConnection(t *testing.T) {
	_, c := attach(t, oneSpace)
	settle(t, c)
	func() {
		defer c.guard()
		panic("broken")
	}()
	if err := waitEnd(t, c); err == nil || !strings.Contains(err.Error(), "broken") {
		t.Errorf("got %v", err)
	}
}

// Detaching right after typing must not lose what was typed.
func TestCloseSendsTheLastInput(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	for i := range 200 {
		c.Send("key", strconv.Itoa(i))
	}
	c.Close()
	c.Send("late", nil)
	n := 0
	testutil.WaitFor(t, deadline, "the last key", func() bool {
		n += len(s.Requests())
		return n >= 200
	})
}

func TestSpaceName(t *testing.T) {
	for dir, want := range map[string]string{
		"": "", "/": "", "/work/app": "app", `/work/a\b`: `a\b`, `C:\`: "", `C:\Users\me`: "me", `C:/Users/me`: "me",
		"/work/a\nb": "", "/work/" + strings.Repeat("x", 257): "",
	} {
		if got := SpaceName(dir); got != want {
			t.Errorf("%q: %q, want %q", dir, got, want)
		}
	}
}

// Whoever waits for an answer learns that none will come, and nothing is held
// back any more.
func TestGiveUp(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	s.Answer("slow", func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
	var got []error
	note := func(_ json.RawMessage, err error) { got = append(got, err) }
	c.Call("slow", nil, note)
	c.Ask("slow", nil, note)
	held := false
	c.Ordered(func() { held = true })
	c.GiveUp()
	if len(got) != 0 {
		t.Fatalf("gave up while connected: %v", got)
	}
	c.Close()
	c.GiveUp()
	c.Call("late", nil, note)
	if len(got) != 3 || slices.ContainsFunc(got, func(err error) bool { return !errors.Is(err, ErrClosed) }) || held {
		t.Errorf("got %v, held back ran: %t", got, held)
	}
	ran := false
	c.Ordered(func() { ran = true })
	if !ran || len(c.Spaces()) != 1 {
		t.Error("the client is of no use any more")
	}
}

func TestNone(t *testing.T) {
	c := None()
	c.SendLatest("size", api.MethodClientResize, api.Size{})
	c.Act(api.MethodPaneFocusLast, nil)
	c.RunCommand(api.CommandRun{}, func(_ api.CommandStarted, err error) {
		if !errors.Is(err, ErrClosed) {
			t.Error(err)
		}
	})
	ran := false
	c.Ordered(func() { ran = true })
	c.GiveUp()
	c.Close()
	if sp, tab := c.Tab(); sp != nil || tab != nil || c.Focused() != "" || !ran || !errors.Is(c.Sync(), ErrClosed) {
		t.Error("it is not empty")
	}
}
