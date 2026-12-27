// The first two tests are adapted from herdr
// (src/server/headless/tests/surface_interest.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// behind connects a client that starts in the background.
func (s *testServer) behind(cols, rows int) (*testClient, api.State) {
	s.t.Helper()
	c := s.connect(proto.CapScreenDelta, proto.CapScreenImages, proto.CapNotify, proto.CapBackground)
	var st api.State
	c.must(api.MethodClientAttach, api.ClientAttach{Size: api.Size{Cols: cols, Rows: rows}, Background: true}, &st)
	return c, st
}

// toBackground returns how many frames had come when the server answered.
func (c *testClient) toBackground() int {
	c.t.Helper()
	c.must(api.MethodClientBackground, api.ClientBackground{Background: true}, nil)
	return c.forget()
}

// forget drops what a client in the background does not have any more.
func (c *testClient) forget() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.views, c.images = map[state.ID]*proto.View{}, proto.ImageStore{}
	return c.before
}

func (c *testClient) toFront() (st api.State) {
	c.t.Helper()
	c.must(api.MethodClientBackground, api.ClientBackground{}, &st)
	return st
}

// drewNothing waits until the client was told two changes of a pane, each in a
// round of its own, and wants no frame since. A frame for output before would
// have come in the first round.
func (c *testClient) drewNothing(term *fakeTerm, pane state.ID, since int) {
	c.t.Helper()
	for _, status := range []string{"working", "blocked"} {
		term.print(c.t, report(status))
		c.waitStatus(pane, "claude", status)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.drawn != since {
		c.t.Errorf("%d frames in the background", c.drawn-since)
	}
}

// wantSize checks the size a pane is to have. The server decides it before it
// answers.
func (s *testServer) wantSize(what string, pane state.ID, cols, rows int) {
	s.t.Helper()
	p := s.pane(pane)
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	if int(p.want.Cols) != cols || int(p.want.Rows) != rows {
		s.t.Errorf("%s: size %dx%d, want %dx%d", what, p.want.Cols, p.want.Rows, cols, rows)
	}
}

func (s *testServer) waitClients(n int) {
	s.t.Helper()
	testutil.WaitFor(s.t, deadline, fmt.Sprintf("%d clients", n), func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.clients) == n
	})
}

// As herdr's metadata_only_shell_is_isolated_until_surface_activation.
func TestClientInTheBackgroundIsIsolated(t *testing.T) {
	s, _, _, term, pane := onePane(t)
	c, st := s.behind(101, 37)
	if st.View != nil || len(st.Panes) != 1 {
		t.Errorf("the state shows %+v", st.View)
	}
	s.wantSize("a client in the background", pane, 80, 24)
	term.say(t, "running output")
	c.drewNothing(term, pane, 0)
	for method, params := range map[string]any{
		api.MethodPaneInput:     api.PaneInput{Pane: pane, Data: []byte("blocked")},
		api.MethodPaneFocus:     api.Target{ID: pane},
		api.MethodPaneFocusLast: nil,
		api.MethodSpaceCreate:   api.SpaceCreate{Focus: true},
		api.MethodCommandRun:    api.CommandRun{Pane: pane, Type: api.CommandInPane, Command: "tool"},
	} {
		c.wantCode(api.CodeBackground, method, params)
	}
	if got := term.typed(); got != "" {
		t.Errorf("the program got %q", got)
	}

	if st = c.toFront(); st.View == nil || st.View.Pane != pane {
		t.Fatalf("in the foreground it sees %+v", st.View)
	}
	s.wantSize("in the foreground", pane, 101, 37)
	c.waitScreen(pane, "running output")
	testutil.WaitFor(t, deadline, "the size", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.views[pane].Screen().Rows == 37
	})

	since := c.toBackground()
	term.say(t, "\r\nREACTIVATED")
	c.drewNothing(term, pane, since)
	c.toFront()
	c.waitScreen(pane, "REACTIVATED")
	if f := c.framesOf(pane); f[since].delta {
		t.Error("the first frame in the foreground is a change")
	}
}

// As herdr's background_surface_activation_preserves_focused_viewer_geometry
// and focused_surface_reassertion_reclaims_tab_geometry.
func TestForegroundWithoutFocusLeavesTheSize(t *testing.T) {
	s, _, _, _, pane := onePane(t)
	c, _ := s.behind(100, 35)
	c.must(api.MethodClientFocus, api.ClientFocus{Focused: false}, nil)
	c.toFront()
	s.wantSize("somebody else is at the tab", pane, 80, 24)
	c.must(api.MethodClientFocus, api.ClientFocus{Focused: true}, nil)
	c.toFront()
	s.wantSize("with the focus", pane, 100, 35)
}

func TestSizeWithClientsInTheBackground(t *testing.T) {
	s, _, old, _, pane := onePane(t) // old knows no background
	a, _ := s.behind(100, 30)
	b, _ := s.behind(60, 20)
	b.must(api.MethodClientResize, api.Size{Cols: 50, Rows: 10, Cell: state.Cell{Width: 9, Height: 18}}, nil)
	s.wantSize("one in the foreground", pane, 80, 24)
	a.toFront()
	s.wantSize("another one came", pane, 100, 30)
	a.toBackground()
	s.wantSize("it went, the one left decides", pane, 80, 24)

	old.conn.Close()
	s.waitClients(2)
	s.wantSize("two in the background", pane, 80, 24)
	b.must(api.MethodClientResize, api.Size{Cols: 40, Rows: 10}, nil)
	script := s.connect()
	script.must(api.MethodSpaceCreate, api.SpaceCreate{}, nil) // brings all panes in line
	s.wantSize("a resize in the background", pane, 80, 24)
	script.wantCode(api.CodeNotAttached, api.MethodPaneFocus, api.Target{ID: pane})
	b.toFront()
	s.wantSize("the first one back", pane, 40, 10)
	b.toBackground()
	s.wantSize("and gone again", pane, 40, 10)
}

// While a program prints without a pause, no frame comes after the answer, and
// back in the foreground the screen starts over.
func TestSwitchDuringOutput(t *testing.T) {
	p := newImagePane(t)
	c, _ := p.s.behind(80, 24)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			case p.term.out <- fmt.Sprintf("\x1b[Hline %d %s", i, pixel(1+i%3, red)):
			}
		}
	}()
	for range 20 {
		c.toFront()
		testutil.WaitFor(t, deadline, "a frame", func() bool { return c.screen(p.id) != "" })
		since := c.toBackground()
		c.drewNothing(p.term, p.id, since)
	}
	close(stop)
	wait(t, "the output to stop", stopped)
	p.term.say(t, "\x1b[2J\x1b[Hend"+deleteAll)
	c.toFront()
	c.waitScreen(p.id, "end")
}

func TestImageAcrossTheBackground(t *testing.T) {
	p := newImagePane(t)
	stopped, resume := p.stopAtPixels()
	p.term.flood(t, bigImage(1, bigSide, 1))
	wait(t, "pixels", stopped)
	gone := make(chan error, 1)
	go func() { gone <- p.call(api.MethodClientBackground, api.ClientBackground{Background: true}, nil) }()
	testutil.WaitFor(t, deadline, "the change while pixels are on their way", func() bool {
		p.s.mu.Lock()
		defer p.s.mu.Unlock()
		for c := range p.s.clients {
			if c.background {
				return true
			}
		}
		return false
	})
	resume()
	if err := <-gone; err != nil {
		t.Fatal(err)
	}
	since := p.forget()
	p.drewNothing(p.term, p.id, since)
	const size = 3 * bigSide * bigSide
	if _, all := p.received(0); all >= size {
		t.Error("all of the image was sent")
	}
	p.toFront()
	p.waitWhole(p.id, size, 0)
}

func TestProgramsTurnToTheForeground(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	c.must(api.MethodClientTheme, darkTheme, nil)
	testutil.WaitFor(t, deadline, "the colors", func() bool {
		return answers(t, term, askColors) == colorAnswers(darkTheme)
	})
	behind, _ := s.behind(80, 24)
	behind.toFront()
	var other api.Created
	behind.must(api.MethodSpaceCreate, api.SpaceCreate{}, &other)
	since := behind.toBackground() // acted last

	behind.must(api.MethodClientFocus, api.ClientFocus{Focused: true}, nil)
	behind.must(api.MethodClientTheme, lightTheme, nil)
	if got := answers(t, term, askColors); got != colorAnswers(darkTheme) {
		t.Errorf("colors %q", got)
	}
	term.print(t, "\x1b]52;c;aGVsbG8=\x07\a")
	c.waitEvent(api.EventClipboard, anyEvent)
	c.waitEvent(api.EventBell, anyEvent)
	script := s.connect()
	script.must(api.MethodPaneFocus, api.Target{ID: other.Pane}, nil)
	if st := c.state(); st.View.Pane != other.Pane {
		t.Errorf("a script moved nobody to %s: %+v", other.Pane, st.View)
	}
	c.must(api.MethodPaneFocus, api.Target{ID: pane}, nil)

	// Alone it is no target either.
	c.conn.Close()
	s.waitClients(2)
	if s.pane(pane).isFocused() {
		t.Error("the pane has the focus of a client in the background")
	}
	behind.must(api.MethodClientTheme, lightTheme, nil)
	if got := answers(t, term, askColors); got != colorAnswers(darkTheme) {
		t.Errorf("colors %q without a client in the foreground", got)
	}
	term.print(t, "\x1b]52;c;aGVsbG8=\x07\a")
	behind.drewNothing(term, pane, since)
	if behind.eventCount(api.EventClipboard)+behind.eventCount(api.EventBell) != 0 {
		t.Error("a client in the background was a target")
	}
	behind.toFront()
	testutil.WaitFor(t, deadline, "the colors of the foreground", func() bool {
		return answers(t, term, askColors) == colorAnswers(lightTheme)
	})
}

func TestNotificationAndBackground(t *testing.T) {
	s := notifying(t)
	c, _ := s.behind(80, 24)
	script := s.connect()
	wantReason(t, askNotification(script, api.NotificationShow{Title: "nobody"}), api.NotifyNoClient)
	c.toFront()
	done := askNotification(script, api.NotificationShow{Title: "waits"})
	n := c.notification(1)
	c.toBackground()
	wantReason(t, done, api.NotifyNoClient)
	c.wantCode(api.CodeNotFound, api.MethodNotificationAnswer,
		api.NotificationAnswer{ID: n.ID, Reason: api.NotifyShown})
	c.toFront()
	done = askNotification(script, api.NotificationShow{Title: "again"})
	n = c.notification(2)
	c.must(api.MethodNotificationAnswer, api.NotificationAnswer{ID: n.ID, Reason: api.NotifyShown}, nil)
	wantReason(t, done, api.NotifyShown)
}

func TestAgentIsNotSeenFromTheBackground(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	made := api.Created{Pane: pane}
	st := c.state()
	made.Space, made.Tab = st.View.Space, st.View.Tab
	behind, _ := s.behind(80, 24)
	c.toBackground()
	term.print(t, report("working"))
	term.print(t, report("idle"))
	for _, o := range []*testClient{c, behind} {
		o.waitStatus(pane, "claude", api.AgentDone)
	}
	script := s.connect()
	script.wantState("nobody looked", made, "done done done")
	if got := statusIn(behind.toFront(), made); got != "idle idle idle" {
		t.Errorf("status %q in the foreground", got)
	}
	script.wantState("somebody looked", made, "idle idle idle")
}

func TestGitReachesTheBackground(t *testing.T) {
	repo := newTestRepo(t)
	s := startServer(t, newFake())
	c, _ := s.behind(80, 24)
	var made api.Created
	s.connect().must(api.MethodSpaceCreate, api.SpaceCreate{Launch: api.Launch{Dir: repo}}, &made)
	c.waitEvent(state.EvSpaceGit, func(e api.Event) bool { return e.Space == made.Space && e.Git != nil })
	if n := c.eventCount(api.EventPaneGit); n != 0 {
		t.Errorf("%d reports about a pane it does not look at", n)
	}
	c.toFront()
	c.waitEvent(api.EventPaneGit, func(e api.Event) bool { return e.PaneGit.Pane == made.Pane })
}

func TestPopupAndCopyModeAcrossTheBackground(t *testing.T) {
	s, fake, c, term, pane := onePane(t)
	term.say(t, "one\r\ntwo\r\nthree")
	for _, do := range []string{api.CopyStart, "up"} {
		c.must(api.MethodPaneCopyMode, api.PaneCopy{Pane: pane, Do: do}, nil)
	}
	popup := run(c, pane, api.CommandInPopup).Pane
	inPopup := fake.next(t)
	inPopup.say(t, "first")
	c.waitScreen(popup, "first")

	since := c.toBackground()
	inPopup.say(t, "\r\nsecond")
	c.drewNothing(term, pane, since)
	s.mu.Lock()
	for o := range s.clients {
		if o.popup != nil && o.popup.isFocused() {
			t.Error("the popup has the focus")
		}
	}
	s.mu.Unlock()
	if inPopup.isKilled() {
		t.Error("the popup ended")
	}
	c.toFront()
	c.waitScreen(popup, "second")
	c.waitScreenStatus(pane, "the cursor of the program", func(st proto.Status) bool { return st.Cursor.Y == 2 })
	inPopup.exit(pty.Result{})
	c.waitEvent(api.EventCommandEnded, func(e api.Event) bool { return e.Pane == popup })
}

func TestPlaceAfterTheBackground(t *testing.T) {
	s, _, a, _, first := onePane(t)
	late, _ := s.behind(80, 24)
	second := a.space(api.Launch{})
	a.toBackground()
	b, _ := s.attach(80, 24)
	b.must(api.MethodPaneFocus, api.Target{ID: first}, nil)
	if got := a.toFront().View; got.Pane != second.Pane {
		t.Errorf("back at %+v, want %s", got, second.Pane)
	}
	b.typeText(first, "x")
	if got := late.toFront().View; got.Pane != first {
		t.Errorf("the first time at %+v, want %s", got, first)
	}
	s.connect().wantCode(api.CodeNotAttached, api.MethodClientBackground, api.ClientBackground{})
}

// The answer of git may come after the client went.
func TestWorktreeOpensInTheBackground(t *testing.T) {
	c, at, _, trees := treeSpace(t)
	before := c.state().View
	c.toBackground()
	made := addTree(t, c, at, "topic", true, filepath.Join(trees, "new"))
	if got := c.toFront().View; !reflect.DeepEqual(got, before) || got.Pane == made.Pane {
		t.Errorf("the view went from %+v to %+v", before, got)
	}
}

// A peer that asks for a screen right before it goes must not be told off.
func TestResyncInTheBackground(t *testing.T) {
	_, _, c, term, pane := onePane(t)
	since := c.toBackground()
	var e *proto.Error
	if err := c.call(proto.MethodScreenResync, api.Target{ID: pane}, nil); errors.As(err, &e) {
		t.Errorf("refused with %s", e.Code)
	}
	c.drewNothing(term, pane, since)
}
