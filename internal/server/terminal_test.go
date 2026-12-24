package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// direct opens the terminal of a pane on a connection of its own.
func (s *testServer) direct(method string, params any) *testClient {
	s.t.Helper()
	c := s.connect(proto.CapScreenDelta)
	c.must(method, params, nil)
	return c
}

func (s *testServer) takenSize(t *testing.T, term *fakeTerm, cols, rows uint16) {
	t.Helper()
	testutil.WaitFor(t, deadline, "the size", func() bool {
		term.mu.Lock()
		defer term.mu.Unlock()
		return term.size.Cols == cols && term.size.Rows == rows
	})
}

func TestTerminalObserve(t *testing.T) {
	s, c, made, term := script(t)
	ui, _ := s.attach(80, 24)
	var split api.Created
	ui.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Right, Focus: true}, &split)
	term.say(t, "hello")
	var before, after api.State
	ui.must(api.MethodStateGet, nil, &before)
	term.mu.Lock()
	size := term.size
	term.mu.Unlock()

	o := s.direct(api.MethodTerminalObserve, api.Target{ID: made.Pane})
	o.waitScreen(made.Pane, "hello")
	for method, params := range map[string]any{
		api.MethodTerminalInput:  api.TerminalInput{Data: []byte("x")},
		api.MethodTerminalResize: api.Size{Cols: 10, Rows: 5},
		api.MethodTerminalMouse:  api.TerminalMouse{},
		api.MethodTerminalScroll: api.TerminalScroll{Direction: api.Up, Lines: 1},
	} {
		o.wantCode(api.CodeInvalid, method, params)
	}
	o.wantCode(api.CodeInvalid, api.MethodTerminalObserve, api.Target{ID: made.Pane})
	c.wantCode(api.CodeNotFound, api.MethodTerminalObserve, api.Target{ID: "pn_nope"})
	ui.must(api.MethodStateGet, nil, &after)
	term.mu.Lock()
	defer term.mu.Unlock()
	if term.size != size || term.input.Len() != 0 || after.View.Pane != before.View.Pane {
		t.Errorf("observing changed the pane: size %v, input %q, view %v", term.size, term.input.String(), after.View)
	}
}

func TestTerminalControl(t *testing.T) {
	s, c, made, term := script(t)
	ui, _ := s.attach(80, 24)
	term.say(t, "hello")
	term.mu.Lock()
	wanted := term.size
	term.mu.Unlock()

	open := api.TerminalOpen{Pane: made.Pane, Cols: 100, Rows: 30}
	first := s.direct(api.MethodTerminalControl, open)
	s.takenSize(t, term, 100, 30)
	first.waitScreen(made.Pane, "hello")
	// The others do not take the size back while it is controlled.
	ui.must(api.MethodClientResize, api.Size{Cols: 60, Rows: 20}, nil)
	ui.must(api.MethodClientResize, api.Size{Cols: 80, Rows: 24}, nil)
	c.wantCode(api.CodeInvalid, api.MethodTerminalControl, open)
	s.takenSize(t, term, 100, 30)

	first.must(api.MethodTerminalInput, api.TerminalInput{Data: []byte("\x1b[200~ab\x1b[201~")}, nil)
	term.waitInput(t, "ab")
	if got := term.taken(); got != "ab" {
		t.Errorf("paste without the mode of the program: %q", got)
	}
	term.say(t, "\x1b[?2004h")
	first.must(api.MethodTerminalInput, api.TerminalInput{Data: []byte("\x1b[200~c\x1b[201~")}, nil)
	term.waitInput(t, "\x1b[200~c\x1b[201~")
	first.must(api.MethodTerminalResize, api.Size{Cols: 90, Rows: 25}, nil)
	s.takenSize(t, term, 90, 25)
	// A program that wants no mouse gets none.
	first.must(api.MethodTerminalMouse, api.TerminalMouse{Button: api.ButtonLeft, Col: 1, Row: 1}, nil)
	term.say(t, "\x1b[?1000h\x1b[?1006h")
	first.must(api.MethodTerminalMouse, api.TerminalMouse{Button: api.ButtonLeft, Col: 2, Row: 3}, nil)
	term.waitInput(t, "\x1b[<0;3;4M")
	first.must(api.MethodTerminalScroll, api.TerminalScroll{Direction: api.Down, Lines: 3}, nil)
	term.waitInput(t, "\x1b[<65;1;1M")
	term.say(t, "\x1b[?1049h")
	first.must(api.MethodTerminalScroll, api.TerminalScroll{
		Direction: api.Up, Lines: 9, Source: api.ScrollPageKey}, nil)
	term.waitInput(t, "\x1b[5~")

	open.Takeover, open.Cols = true, 110
	second := s.direct(api.MethodTerminalAttach, open)
	first.waitEvent(api.EventTerminalClosed, func(e api.Event) bool { return e.Text == "terminal attach taken over" })
	first.wantCode(api.CodeInvalid, api.MethodTerminalInput, api.TerminalInput{Data: []byte("x")})
	s.takenSize(t, term, 110, 30)
	term.say(t, "\x1b[?1049l") // the alternate screen has no scrollbar column
	second.must(api.MethodTerminalRelease, nil, nil)
	s.takenSize(t, term, wanted.Cols, wanted.Rows)
}

// Losing the connection hands the size back as a release does, and the end of
// the pane ends what shows it.
func TestTerminalEnds(t *testing.T) {
	s, c, made, term := script(t)
	s.attach(80, 24)
	term.mu.Lock()
	wanted := term.size
	term.mu.Unlock()
	gone := s.direct(api.MethodTerminalControl, api.TerminalOpen{Pane: made.Pane, Cols: 40, Rows: 10})
	s.takenSize(t, term, 40, 10)
	gone.conn.Close()
	s.takenSize(t, term, wanted.Cols, wanted.Rows)

	o := s.direct(api.MethodTerminalObserve, api.Target{ID: made.Pane})
	c.must(api.MethodPaneClose, api.Target{ID: made.Pane}, nil)
	o.waitEvent(api.EventTerminalClosed, func(e api.Event) bool { return e.Pane == made.Pane })
}

func TestWindowTitleOfScripts(t *testing.T) {
	_, c, _, _ := script(t)
	var out api.WindowTitleResult
	c.must(api.MethodWindowTitleSet, api.WindowTitle{Title: " a\x1b]0;b\x07 "}, &out)
	if out.Changed || out.Reason != api.TitleNoClient {
		t.Errorf("without a client: %+v", out)
	}
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	if st.WindowTitle != "a]0;b" {
		t.Errorf("title = %q", st.WindowTitle)
	}
	c.wantCode(api.CodeInvalid, api.MethodWindowTitleSet, api.WindowTitle{Title: "\x07"})
	c.must(api.MethodWindowTitleClear, nil, nil)
	st = api.State{}
	c.must(api.MethodStateGet, nil, &st)
	if st.WindowTitle != "" {
		t.Errorf("title after clearing = %q", st.WindowTitle)
	}
	c.must(api.MethodEventsWait, api.EventsWait{Event: state.EvWindowTitle, After: new(uint64)}, nil)
}
