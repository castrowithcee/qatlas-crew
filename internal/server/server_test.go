package server

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestPaneConnectsProgramAndScreen(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, st := s.attach(80, 24)
	if len(st.Spaces) != 0 || st.View == nil || st.View.Tab != "" {
		t.Fatalf("first state: %+v", st)
	}
	dir := t.TempDir()
	made := c.space(api.Launch{Command: []string{"the-command", "arg"}, Dir: dir, Env: []string{"A=b"}})
	term := fake.next(t)
	if o := term.opts; strings.Join(o.Command, " ") != "the-command arg" || o.Dir != dir || o.Env[0] != "A=b" ||
		o.Version != "test" || o.Size != (pty.Size{Cols: 79, Rows: 24}).WithCell(0, 0) {
		t.Errorf("options %+v", o)
	}
	other := filepath.Join(dir, "x")
	term.print(t, "hello \x1b[31mred\x1b[0m\x1b[6n")
	term.print(t, "\x1b]2;my\x01")
	term.print(t, "\x1b]2;my title\x1b\\\x1b]7;"+other+"\x1b\\")
	c.waitScreen(made.Pane, "hello red")
	term.waitInput(t, "\x1b[1;10R")
	c.waitEvent(state.EvPaneUpdated, func(e api.Event) bool {
		return e.Pane == made.Pane && e.Info.Title == "my title" && e.Info.Dir == other &&
			e.Info.Status == api.StatusRunning
	})
	c.typeText(made.Pane, "ls\r")
	term.waitInput(t, "ls\r")

	term.mu.Lock()
	term.full = true
	term.mu.Unlock()
	c.wantCode(api.CodeInputFull, api.MethodPaneInput, api.PaneInput{Pane: made.Pane, Data: []byte("x")})

	term.exit(pty.Result{ExitCode: 3})
	c.waitEvent(state.EvPaneExited, func(e api.Event) bool { return e.Pane == made.Pane && e.Code == 3 })
	c.waitEvent(state.EvSpaceClosed, func(e api.Event) bool { return e.Space == made.Space })
	if !term.isKilled() {
		t.Error("the rest of the program's session was not ended")
	}
	s.log.lacks(t, "hello", "my title", dir, "the-command", "A=b", "ls")
}

// Programs get one column less than their room, which the scrollbar takes.
func TestSizeFollowsTheClientThatActs(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	a, _ := s.attach(100, 30)
	made := a.space(api.Launch{})
	term := fake.next(t)
	term.waitSize(t, 99, 30)
	b, _ := s.attach(60, 20)
	term.waitSize(t, 59, 20)
	a.typeText(made.Pane, "x")
	term.waitSize(t, 99, 30)
	b.must(api.MethodClientResize, api.Size{Cols: 70, Rows: 20}, nil)
	var st api.State
	b.must(api.MethodStateGet, nil, &st)
	if tab := st.Spaces[0].Tabs[0]; tab.Cols != 100 || tab.Rows != 30 {
		t.Errorf("a client that only looks on changed the size to %dx%d", tab.Cols, tab.Rows)
	}
	b.must(api.MethodPaneFocus, api.Target{ID: made.Pane}, nil)
	term.waitSize(t, 69, 20)
	a.must(api.MethodTabSelect, api.Target{ID: made.Tab}, nil)
	term.waitSize(t, 99, 30)
	b.must(api.MethodPaneFocus, api.Target{ID: made.Pane}, nil)
	term.waitSize(t, 69, 20)

	var second api.Created
	b.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Right}, &second)
	term.waitSize(t, 33, 20) // half, less the line between the stacks
	b.conn.Close()           // the space goes to the client that still sees it
	term.waitSize(t, 48, 30)
	a.must(api.MethodPaneClose, api.Target{ID: second.Pane}, nil)
	term.waitSize(t, 99, 30)
	a.waitEvent(state.EvTabResized, func(e api.Event) bool { return e.Tab == made.Tab })
}

func TestFailedStartKeepsThePane(t *testing.T) {
	fake := newFake()
	fake.err = &os.PathError{Op: "fork/exec", Path: "/secret/prog", Err: syscall.ENOENT}
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{Command: []string{"/secret/prog"}})
	c.waitScreen(made.Pane, "could not be started: fork/exec /secret/prog")
	c.wantCode(api.CodeNotRunning, api.MethodPaneInput, api.PaneInput{Pane: made.Pane, Data: []byte("x")})
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	if len(st.Panes) != 1 || st.Panes[0].Status != api.StatusFailed || st.Panes[0].Error == "" {
		t.Errorf("panes %+v", st.Panes)
	}
	s.log.lacks(t, "secret")
}

func TestSlowStart(t *testing.T) {
	fake := newFake()
	fake.gate = make(chan struct{})
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	first := c.space(api.Launch{})
	c.typeText(first.Pane, "early ")
	c.typeText(first.Pane, "bird")
	c.wantCode(api.CodeInputFull, api.MethodPaneInput, api.PaneInput{Pane: first.Pane, Data: make([]byte, maxEarly)})
	second := c.space(api.Launch{})
	c.must(api.MethodPaneClose, api.Target{ID: second.Pane}, nil)
	close(fake.gate)
	kept, closed := fake.next(t), fake.next(t)
	testutil.WaitFor(t, deadline, "the closed pane's program to end", func() bool {
		if closed.isKilled() {
			return true
		}
		if kept.isKilled() {
			kept, closed = closed, kept
		}
		return false
	})
	kept.waitInput(t, "early bird")
}

func (f *fakeTerm) isKilled() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.killed
}

func TestTabStartsInTheDirectoryOfTheFocusedPane(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	dir := t.TempDir()
	made := c.space(api.Launch{Dir: dir})
	fake.next(t)
	c.must(api.MethodTabCreate, api.TabCreate{Space: made.Space}, nil)
	if got := fake.next(t).opts.Dir; got != dir {
		t.Errorf("the tab started in %q, want %q", got, dir)
	}
	other := s.connect() // looks at nothing
	other.must(api.MethodTabCreate, api.TabCreate{Space: made.Space}, nil)
	if got := fake.next(t).opts.Dir; got != dir {
		t.Errorf("the tab of a client without a view started in %q, want %q", got, dir)
	}
}

func TestSplitStartsInTheDirectoryOfThePane(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	dir := t.TempDir()
	made := c.space(api.Launch{Dir: dir})
	term := fake.next(t)
	split := api.PaneSplit{Pane: made.Pane, Direction: api.Down}
	c.must(api.MethodPaneSplit, split, nil)
	if got := fake.next(t).opts.Dir; got != dir {
		t.Errorf("split started in %q, want %q", got, dir)
	}
	gone := filepath.Join(dir, "gone")
	term.print(t, "\x1b]7;"+gone+"\x1b\\")
	c.waitEvent(state.EvPaneUpdated, func(e api.Event) bool { return e.Info != nil && e.Info.Dir == gone })
	c.must(api.MethodPaneSplit, split, nil)
	if got := fake.next(t).opts.Dir; got != "" {
		t.Errorf("split started in %q, which does not exist", got)
	}
}

func TestBadRequestsAreRefused(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c := s.connect()
	c.wantCode(api.CodeUnknownMethod, "no.such", nil)
	c.wantCode(api.CodeInvalid, api.MethodStateGet, "text")
	c.wantCode(api.CodeInvalid, api.MethodTabClose, map[string]any{"id": 5})
	for _, size := range []api.Size{{}, {Cols: -1, Rows: 5}, {Cols: 5000, Rows: 5}, {Cols: 4096, Rows: 4096}} {
		c.wantCode(api.CodeInvalid, api.MethodClientAttach, size)
	}
	c.wantCode(api.CodeNotAttached, api.MethodClientResize, api.Size{Cols: 5, Rows: 5})
	c.wantCode(api.CodeNotAttached, api.MethodTabSelect, api.Target{ID: "tb_1"})
	c.wantCode(api.CodeNotAttached, api.MethodSpaceCreate, api.SpaceCreate{Focus: true})
	c.wantCode(api.CodeNotAttached, proto.MethodScreenResync, api.Target{ID: "pn_1"})
	for _, bad := range []api.Launch{
		{Command: []string{""}}, {Command: []string{"a", "b\x00"}}, {Dir: "relative"}, {Dir: "/a\x1b[2J"},
		{Env: []string{"=x"}}, {Env: []string{"novalue"}}, {Env: make([]string, maxLaunchList+1)},
	} {
		c.wantCode(api.CodeInvalid, api.MethodSpaceCreate, api.SpaceCreate{Launch: bad})
	}
	for _, name := range []string{"a\nb", strings.Repeat("x", maxName+1)} {
		c.wantCode(api.CodeInvalid, api.MethodSpaceCreate, api.SpaceCreate{Name: name})
	}
	long := state.ID(strings.Repeat("\"\n", 100_000)) // quoted in the error text
	c.wantCode(api.CodeNotFound, api.MethodPaneClose, api.Target{ID: long})
	var made api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{Name: "ok"}, &made)
	c.wantCode(api.CodeInvalid, api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: "aslant"})
	c.wantCode(api.CodeNotFound, api.MethodTabCreate, api.TabCreate{Space: "sp_nope"})
	c.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil)
	c.wantCode(api.CodeNotFound, proto.MethodScreenResync, api.Target{ID: long})
	c.wantCode(api.CodeNotFound, api.MethodPaneInput, api.PaneInput{Pane: "pn_nope"})
}

func TestBrokenClientEndsAlone(t *testing.T) {
	s := startServer(t, newFake())
	good, _ := s.attach(80, 24)
	for name, garbage := range map[string]string{
		"unknown type": "\x00\x00\x00\x01\x63x",
		"oversize":     "\xff\xff\xff\xff\x01",
		"bad json":     "\x00\x00\x00\x05\x01{nope",
		"no request":   "\x00\x00\x00\x1c\x01" + `{"kind":"response","id":123}`,
	} {
		rw, err := proto.Dial(s.addr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := proto.ClientHandshake(rw, proto.Hello{Version: 1, MinVersion: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(rw, garbage); err != nil {
			t.Fatal(err)
		}
		ended := make(chan struct{})
		go func() { io.Copy(io.Discard, rw); close(ended) }()
		wait(t, "the end of the connection after "+name, ended)
		rw.Close()
	}
	good.must(api.MethodStateGet, nil, nil)
}

func TestScreensAreChangesUntilResync(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	plain := s.connect() // takes no deltas
	plain.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.print(t, "one")
	c.waitScreen(made.Pane, "one")
	term.print(t, "\r\ntwo")
	c.waitScreen(made.Pane, "two")
	plain.waitScreen(made.Pane, "two")
	fs := c.framesOf(made.Pane)
	if fs[0].delta || !fs[len(fs)-1].delta {
		t.Errorf("frames %+v", fs)
	}
	c.must(proto.MethodScreenResync, api.Target{ID: made.Pane}, nil)
	testutil.WaitFor(t, deadline, "a full screen", func() bool {
		now := c.framesOf(made.Pane)
		return len(now) > len(fs) && !now[len(now)-1].delta
	})
	c.must(api.MethodClientResize, api.Size{Cols: 90, Rows: 24}, nil)
	term.waitSize(t, 89, 24)
	term.print(t, "\r\nthree")
	c.waitScreen(made.Pane, "three")
	plain.waitScreen(made.Pane, "three")
	for _, f := range plain.framesOf(made.Pane) {
		if f.delta {
			t.Error("delta without the capability")
		}
	}
}

func TestFramesKeepTheirDistance(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	start := time.Now()
	for len(c.framesOf(made.Pane)) < 10 {
		term.print(t, "x")
		if time.Since(start) > deadline {
			t.Fatal("too few frames")
		}
	}
	// Receive times jitter, so this compares the whole span.
	fs := c.framesOf(made.Pane)
	if span := fs[len(fs)-1].at.Sub(start); span < time.Duration(len(fs)-2)*frameGap {
		t.Errorf("%d frames within %s", len(fs), span)
	}
}

func TestOnlyTheActiveTabIsSent(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	first := c.space(api.Launch{})
	one := fake.next(t)
	var second api.Created
	c.must(api.MethodTabCreate, api.TabCreate{Space: first.Space, Focus: true}, &second)
	two := fake.next(t)
	two.print(t, "second")
	c.waitScreen(second.Pane, "second")
	before := len(c.framesOf(first.Pane))
	one.print(t, "hidden")
	one.print(t, "") // the pane has taken it
	two.print(t, " more")
	c.waitScreen(second.Pane, "second more")
	if got := len(c.framesOf(first.Pane)); got != before {
		t.Error("a hidden pane was sent")
	}
	c.must(api.MethodTabSelect, api.Target{ID: first.Tab}, nil)
	c.waitScreen(first.Pane, "hidden")
	c.must(api.MethodSpaceSelect, api.Target{ID: first.Space}, nil)
	c.must(api.MethodTabClose, api.Target{ID: first.Tab}, nil)
	two.print(t, "!")
	c.waitScreen(second.Pane, "second more!")
	c.must(api.MethodSpaceClose, api.Target{ID: first.Space}, nil)
	testutil.WaitFor(t, deadline, "both programs to end", func() bool { return one.isKilled() && two.isKilled() })
}

func TestEventsAreNumberedWithoutGap(t *testing.T) {
	s := startServer(t, newFake())
	c, st := s.attach(80, 24)
	other := s.connect()
	for range 5 {
		var made api.Created
		other.must(api.MethodSpaceCreate, api.SpaceCreate{}, &made)
		other.must(api.MethodSpaceClose, api.Target{ID: made.Space}, nil)
	}
	last := c.space(api.Launch{})
	c.waitEvent(state.EvSpaceCreated, func(e api.Event) bool { return e.Space == last.Space })
	c.mu.Lock()
	defer c.mu.Unlock()
	next := st.Seq + 1
	for i, e := range c.events {
		if e.name == api.EventPaneGit {
			continue // not part of the event log
		}
		if e.seq != next {
			t.Fatalf("event %d (%s) has number %d, want %d, the state had %d", i, e.name, e.seq, next, st.Seq)
		}
		next++
	}
	if len(other.events) != 0 {
		t.Error("a client that is not attached got events")
	}
}

func TestLostEventsBecomeAReset(t *testing.T) {
	s := New(Options{})
	s.session.NewSpace("", "")
	pane := s.session.Spaces[0].Tabs[0].PaneIDs()[0]
	for range 5000 {
		if err := s.session.NotePane(pane, state.EvPaneUpdated, 0); err != nil {
			t.Fatal(err)
		}
	}
	c := s.newClient(nil)
	n := s.fetch(c, &book{})
	if len(n.events) != 1 || n.events[0].Method != api.EventReset || n.events[0].Seq != s.session.EventSeq {
		t.Errorf("events %+v", n.events)
	}
	if n = s.fetch(c, &book{}); len(n.events) != 0 {
		t.Errorf("events after the reset: %+v", n.events)
	}
}

func TestProgramHoldsItsScreen(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.print(t, "ready")
	c.waitScreen(made.Pane, "ready")
	p := s.pane(made.Pane)
	p.mu.Lock()
	p.heldUntil = time.Now().Add(time.Hour) // the hold begins, without its limit
	p.mu.Unlock()
	term.print(t, "\x1b[?2026h half")
	term.print(t, "\x1b[?2026h half")
	p.mu.Lock()
	base := p.grid.revision
	p.mu.Unlock()
	can := proto.Agreed{Capabilities: []string{proto.CapScreenDelta}}
	if f, _ := p.frame(&shown{revision: base}, can); f != nil {
		t.Errorf("a half drawn screen was sent: %+v", f)
	}
	term.print(t, " done\x1b[?2026l")
	c.waitScreen(made.Pane, "ready half half done")
}

// flakyListener fails once before it works.
type flakyListener struct {
	proto.Listener
	failed bool
}

func (f *flakyListener) Accept() (io.ReadWriteCloser, error) {
	if !f.failed {
		f.failed = true
		return nil, errors.New("too many open files")
	}
	return f.Listener.Accept()
}

func TestFailedAcceptIsRetried(t *testing.T) {
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	s := serveOn(t, newFake(), addr, &flakyListener{Listener: l}, nil)
	s.connect().must(api.MethodStateGet, nil, nil)
}

func TestLargestScreenFitsAFrame(t *testing.T) {
	cluster := "e" + strings.Repeat("\u0301", 15)
	for _, size := range [][2]int{{500, 260}, {31, 4096}, {4096, 31}} {
		cols, rows := size[0], size[1]
		g := &grid{cols: cols, revision: 2, resized: 1}
		cells := make([]proto.Cell, cols)
		for i := range cells {
			cells[i] = proto.Cell{Text: cluster, Attrs: proto.AttrUnderline, Underline: proto.UnderlineCurly,
				Link: "https://example.invalid/x"}
		}
		for range rows {
			g.lines = append(g.lines, gridLine{cells, 2})
		}
		for _, base := range []uint64{0, 1} {
			f := g.since("pn_1", base, true)
			if _, err := proto.EncodeScreen(f); !errors.Is(err, proto.ErrFrameTooLarge) {
				t.Errorf("%dx%d: %v, the test needs a larger screen", cols, rows, err)
			}
			shortenText(f)
			if _, err := proto.EncodeScreen(f); err != nil {
				t.Errorf("%dx%d from %d: %v", cols, rows, base, err)
			}
		}
		if cells[0].Text != cluster {
			t.Error("shortening changed the grid")
		}
	}
}

func TestEveryMethodAnswersWithJSON(t *testing.T) {
	s := startServer(t, newFake())
	c := s.connect()
	for name := range methods {
		if name == api.MethodServerStop {
			continue
		}
		var e *proto.Error
		if err := c.call(name, json.RawMessage(`{}`), nil); err != nil && !errors.As(err, &e) {
			t.Errorf("%s: %v", name, err)
		} else if e != nil && e.Code == api.CodeInternal {
			t.Errorf("%s: internal error", name)
		}
	}
}

func TestTheServerNamesItsSystem(t *testing.T) {
	c := startServer(t, newFake()).connect()
	if got := c.conn.Agreed().PeerOS; got != runtime.GOOS {
		t.Errorf("the server names %q, want %q", got, runtime.GOOS)
	}
}
