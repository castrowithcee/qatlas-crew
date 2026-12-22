package server

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// say prints and returns once the pane has taken it.
func (f *fakeTerm) say(t *testing.T, s string) {
	t.Helper()
	f.print(t, s)
	f.print(t, "")
}

// script starts a pane without a view, as a command does.
func script(t *testing.T) (*testServer, *testClient, api.Created, *fakeTerm) {
	t.Helper()
	starter := newFake()
	s := startServer(t, starter)
	c := s.connect()
	var made api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, &made)
	return s, c, made, starter.next(t)
}

type answer struct {
	match api.PaneMatch
	err   error
}

// waiting sends pane.wait and returns once the server has registered it.
func (s *testServer) waiting(c *testClient, p api.PaneWait) <-chan answer {
	s.t.Helper()
	before := s.waiters(p)
	ch := make(chan answer, 1)
	go func() {
		var a answer
		a.err = c.call(api.MethodPaneWait, p, &a.match)
		ch <- a
	}()
	testutil.WaitFor(s.t, deadline, "the wait", func() bool { return s.waiters(p) > before })
	return ch
}

func (s *testServer) waiters(p api.PaneWait) int {
	pn := s.pane(p.Pane)
	if pn == nil {
		return 0
	}
	pn.mu.Lock()
	defer pn.mu.Unlock()
	return len(pn.auto.waiters)
}

func (c *testClient) match(p api.PaneWait) (m api.PaneMatch) {
	c.t.Helper()
	c.must(api.MethodPaneWait, p, &m)
	return m
}

func codeOf(err error) string {
	var e *proto.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestPaneRead(t *testing.T) {
	_, c, made, term := script(t)
	long := strings.Repeat("x", 100)
	term.say(t, "first\r\n"+strings.Repeat("filler\r\n", 40)+"\x1b[32mgreen\x1b[0m\r\n"+long)
	read := func(p api.PaneRead) (out api.PaneText) {
		t.Helper()
		p.Pane = made.Pane
		c.must(api.MethodPaneRead, p, &out)
		return out
	}
	screen := read(api.PaneRead{})
	if strings.Contains(screen.Text, "first") || !strings.Contains(screen.Text, "green\nxxx") || screen.Position == 0 {
		t.Errorf("screen: %+v", screen)
	}
	if got := read(api.PaneRead{Source: api.SourceHistory}).Text; !strings.HasPrefix(got, "first\nfiller") {
		t.Errorf("history: %q", got)
	}
	if got := read(api.PaneRead{Lines: 3, Unwrap: true}).Text; got != "filler\ngreen\n"+long {
		t.Errorf("unwrapped: %q", got)
	}
	width := state.DefaultCols - 1 // the last column is the scrollbar's
	if got := read(api.PaneRead{Lines: 2}).Text; got != long[:width]+"\n"+long[width:] {
		t.Errorf("wrapped: %q", got)
	}
	c.wantCode(api.CodeInvalid, api.MethodPaneRead, api.PaneRead{Pane: made.Pane, Source: "all"})
	c.wantCode(api.CodeNotFound, api.MethodPaneRead, api.PaneRead{Pane: "nope"})
}

func TestWaitSeesWhatCameSinceTheInput(t *testing.T) {
	_, c, made, term := script(t)
	term.say(t, "result: 1\r\n$ ")
	c.typeText(made.Pane, "run\r")
	wait := api.PaneWait{Pane: made.Pane, Regex: `result: \d`, TimeoutMS: 1}
	// The same text stood there before the input.
	c.wantCode(api.CodeTimeout, api.MethodPaneWait, wait)
	// Printed and scrolled out before anyone waits.
	term.say(t, "run\r\nresult: 2\r\n"+strings.Repeat("filler\r\n", 100))
	wait.TimeoutMS = 0
	m := c.match(wait)
	if !m.Matched || m.Line != "result: 2" || m.Lost {
		t.Fatalf("match: %+v", m)
	}
	// The position goes on behind the match.
	term.say(t, "result: 3\r\n")
	wait.After = &m.Position
	if m = c.match(wait); m.Line != "result: 3" {
		t.Errorf("after the first match: %+v", m)
	}
}

func TestWaitCountsTheStartOfAScriptedPane(t *testing.T) {
	_, c, made, term := script(t)
	term.say(t, "ready\r\n"+strings.Repeat("filler\r\n", 100))
	if m := c.match(api.PaneWait{Pane: made.Pane, Text: "ready"}); m.Line != "ready" {
		t.Errorf("match: %+v", m)
	}
}

func TestWaitWithoutInputCountsTheScreen(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	viewer, _ := s.attach(80, 24)
	made := viewer.space(api.Launch{})
	term := starter.next(t)
	term.say(t, "gone\r\n"+strings.Repeat("filler\r\n", 100)+"here\r\n")
	c := s.connect()
	if m := c.match(api.PaneWait{Pane: made.Pane, Text: "here"}); m.Line != "here" {
		t.Errorf("match: %+v", m)
	}
	c.wantCode(api.CodeTimeout, api.MethodPaneWait, api.PaneWait{Pane: made.Pane, Text: "gone", TimeoutMS: 1})
	// Typing in an attached client does not move the start.
	viewer.typeText(made.Pane, "x")
	if m := c.match(api.PaneWait{Pane: made.Pane, Text: "here"}); !m.Matched {
		t.Errorf("after typing: %+v", m)
	}
}

func TestWaitSeesAPartlyRedrawnLine(t *testing.T) {
	s, c, made, term := script(t)
	term.say(t, "\x1b[2J\x1b[1;1Hstate: busy\x1b[2;1Hdone before")
	c.typeText(made.Pane, "go")
	// What stood there does not count, even if its line changes.
	term.say(t, "\x1b[2;12H!")
	c.wantCode(api.CodeTimeout, api.MethodPaneWait, api.PaneWait{Pane: made.Pane, Text: "before", TimeoutMS: 1})
	ch := s.waiting(c, api.PaneWait{Pane: made.Pane, Text: "state: done"})
	term.say(t, "\x1b[1;8Hdone")
	if a := <-ch; a.err != nil || a.match.Line != "state: done" {
		t.Errorf("match: %+v", a)
	}
}

func TestWaitKeepsTheConnectionUsable(t *testing.T) {
	s, c, made, term := script(t)
	ch := s.waiting(c, api.PaneWait{Pane: made.Pane, Text: "later"})
	c.must(api.MethodStateGet, nil, nil)
	term.say(t, "lat")
	term.say(t, "er")
	if a := <-ch; a.err != nil || a.match.Line != "later" {
		t.Errorf("match: %+v", a)
	}
}

func TestWaitEndsWithThePane(t *testing.T) {
	for name, end := range map[string]func(*testClient, api.Created, *fakeTerm){
		"exit": func(_ *testClient, _ api.Created, term *fakeTerm) { term.exit(pty.Result{}) },
		"close": func(c *testClient, m api.Created, _ *fakeTerm) {
			c.must(api.MethodPaneClose, api.Target{ID: m.Pane}, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, c, made, term := script(t)
			ch := s.waiting(c, api.PaneWait{Pane: made.Pane, Text: "never"})
			end(c, made, term)
			if a := <-ch; codeOf(a.err) != api.CodePaneEnded {
				t.Errorf("wait: %+v", a)
			}
		})
	}
}

func TestWaitFindsTheLastOutput(t *testing.T) {
	s, c, made, term := script(t)
	ch := s.waiting(c, api.PaneWait{Pane: made.Pane, Text: "bye"})
	term.print(t, "bye")
	term.print(t, "")
	term.exit(pty.Result{})
	if a := <-ch; a.err != nil || !a.match.Matched {
		t.Errorf("wait: %+v", a)
	}
}

func TestWaitSaysWhatIsLost(t *testing.T) {
	_, c, made, term := script(t)
	c.typeText(made.Pane, "go")
	term.say(t, "early\r\n")
	chunk := strings.Repeat(strings.Repeat("z", 78)+"\r\n", 400)
	for range 12 {
		term.say(t, chunk)
	}
	m := c.match(api.PaneWait{Pane: made.Pane, Text: "early"})
	if m.Matched || !m.Lost || m.Position == 0 {
		t.Fatalf("match: %+v", m)
	}
	if m = c.match(api.PaneWait{Pane: made.Pane, Text: "zz"}); !m.Matched || !m.Lost {
		t.Errorf("match in the rest: %+v", m)
	}
}

func TestWaitArguments(t *testing.T) {
	s, c, made, term := script(t)
	ahead := uint64(1 << 40)
	for _, p := range []api.PaneWait{
		{Pane: made.Pane},
		{Pane: made.Pane, Text: "a", Regex: "b"},
		{Pane: made.Pane, Regex: "("},
		{Pane: made.Pane, Text: "a\nb"},
		{Pane: made.Pane, Text: "a", TimeoutMS: -1},
		{Pane: made.Pane, Text: "a", After: &ahead},
	} {
		c.wantCode(api.CodeInvalid, api.MethodPaneWait, p)
	}
	c.wantCode(api.CodeNotFound, api.MethodPaneWait, api.PaneWait{Pane: "nope", Text: "a"})

	// A wait ends with its connection.
	other := s.connect()
	ch := s.waiting(other, api.PaneWait{Pane: made.Pane, Text: "secret-pattern"})
	other.conn.Close()
	<-ch
	testutil.WaitFor(t, deadline, "the wait to end", func() bool {
		return s.waiters(api.PaneWait{Pane: made.Pane}) == 0
	})
	term.say(t, "secret-output")
	s.log.lacks(t, "secret")
}
