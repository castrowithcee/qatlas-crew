package server

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/pty/holder"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// holding is a holder in this process, for several servers in turn.
type holding struct {
	t    *testing.T
	addr string
	dir  string // where the servers save the session
}

func startHolder(t *testing.T, starter pty.Starter, history int) *holding {
	t.Helper()
	h := &holding{t: t, addr: testAddr(t), dir: t.TempDir()}
	l, err := proto.Listen(h.addr)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		if err := holder.Serve(ctx, l, holder.HostOptions{Starter: starter, History: history}); err != nil {
			t.Errorf("holder: %v", err)
		}
	}()
	t.Cleanup(func() {
		cancel()
		wait(t, "the holder to end", ended)
	})
	return h
}

func (h *holding) connect() (*holder.Client, error) { return holder.Connect(h.addr, "test") }

func (h *holding) client() *holder.Client {
	h.t.Helper()
	c, err := h.connect()
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(c.Close)
	return c
}

func (h *holding) server(change ...func(*Options)) *testServer {
	h.t.Helper()
	addr := testAddr(h.t)
	l, err := proto.Listen(addr)
	if err != nil {
		h.t.Fatal(err)
	}
	return serveOn(h.t, nil, addr, l, nil, append([]func(*Options){func(o *Options) {
		o.Holder, o.StateDir, o.SaveEvery = h.connect, h.dir, time.Hour
	}}, change...)...)
}

// leave ends the server but not the programs.
func (s *testServer) leave() {
	s.t.Helper()
	s.Leave()
	s.stop()
}

func (f *fakeTerm) typed() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.input.String()
}

func (c *testClient) state() (st api.State) {
	c.t.Helper()
	c.must(api.MethodStateGet, nil, &st)
	return st
}

// modes is what a full screen agent switches on, with an alternate screen in
// front of a main one.
const modes = "main text\x1b]2;the title\x07\x1b[?2004h\x1b[?1049h\x1b[2J\x1b[Hfront "

// waitRunning waits until the next server calls the program running. It shows
// the screen before that.
func waitRunning(t *testing.T, c *testClient) {
	t.Helper()
	testutil.WaitFor(t, deadline, "the program to run on", func() bool {
		return c.state().Panes[0].Status == api.StatusRunning
	})
}

// checkModes checks that what modes switched on is still on.
func checkModes(t *testing.T, c *testClient, pane state.ID, term *fakeTerm) {
	t.Helper()
	if info := c.state().Panes[0]; info.Title != "the title" || info.Status != api.StatusRunning {
		t.Errorf("pane %+v", info)
	}
	c.must(api.MethodPanePaste, api.PanePaste{Pane: pane, Text: "pasted"}, nil)
	term.waitInput(t, "\x1b[200~pasted\x1b[201~")
	term.print(t, "\x1b[?1049l")
	c.waitScreen(pane, "main text")
}

func TestNextServerContinuesPrograms(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server()
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.print(t, modes+"\x1b[6n")
	term.waitInput(t, "R") // the cursor position
	c.waitScreen(made.Pane, "front")
	s.leave()

	// None of this may happen again, or late.
	term.print(t, "meanwhile\x1b[6n\a\x1b]52;c;Y29weQ==\x07")
	term.print(t, ".")
	replies := term.typed()
	s = h.server()
	c, _ = s.attach(80, 24)
	c.waitScreen(made.Pane, "front meanwhile.")
	waitRunning(t, c)
	if got := term.typed(); got != replies {
		t.Errorf("the repetition was answered: %q after %q", got, replies)
	}
	c.typeText(made.Pane, "hello")
	term.waitInput(t, "hello")
	checkModes(t, c, made.Pane, term)
	term.print(t, "\x1b[6n")
	testutil.WaitFor(t, deadline, "a new reply", func() bool { return strings.HasSuffix(term.typed(), "R") })
	c.mu.Lock()
	for _, e := range c.events {
		if e.name == api.EventClipboard || e.name == api.EventBell {
			t.Errorf("%s happened again", e.name)
		}
	}
	c.mu.Unlock()
	if len(fake.started) > 0 || term.killed {
		t.Errorf("%d new programs, killed %v", len(fake.started), term.killed)
	}
	s.stop()
	if !term.killed {
		t.Error("the program is left after a stop")
	}
}

func TestCheckpointKeepsScreenAndModes(t *testing.T) {
	const history = 1 << 20
	fake := newFake()
	h := startHolder(t, fake, history)
	s := h.server()
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.print(t, modes)
	s.mu.Lock()
	p := s.panes[made.Pane]
	s.mu.Unlock()
	saved := func() uint64 {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.trail.saved
	}
	line := strings.Repeat("\x1b[32mx\x1b[m", 2000)
	for total := 0; total < 4*history; {
		before := saved()
		for range checkpointEvery/len(line) + 2 {
			term.print(t, "\x1b[2;1H"+line)
			total += len(line)
		}
		testutil.WaitFor(t, deadline, "a checkpoint", func() bool { return saved() > before })
	}
	term.print(t, "\x1b[Hlast ")
	term.print(t, ".")
	s.leave()

	s = h.server()
	c, _ = s.attach(80, 24)
	c.waitScreen(made.Pane, "last .")
	waitRunning(t, c)
	checkModes(t, c, made.Pane, term)
	if log := s.log.String(); !strings.Contains(log, "lost=0 withheld=false") {
		t.Errorf("log:\n%s", log)
	}
}

// waitRedraw waits until the program is told another size and then the right
// one again.
func waitRedraw(t *testing.T, term *fakeTerm, cols, rows uint16) {
	t.Helper()
	term.waitSize(t, cols, rows-1)
	term.waitSize(t, cols, rows)
}

func TestLostOutputMakesTheProgramRedraw(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 64<<10)
	s := h.server()
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.waitSize(t, 79, 24)
	s.leave()
	for i := range 20_000 {
		term.print(t, fmt.Sprintf("\x1b[32mline %d\x1b[m\r\n", i))
	}
	s = h.server()
	waitRedraw(t, term, 79, 24)
	c, _ = s.attach(80, 24)
	c.waitScreen(made.Pane, "line 19999")
}

// A server that dies while it repeats the output is not killed by it again.
func TestCrashDuringTheRepetition(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server()
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.waitSize(t, 79, 24)
	term.print(t, "deadly")
	s.leave()
	dying, _, err := h.client().Attach(string(made.Pane))
	if err != nil {
		t.Fatal(err)
	}
	dying.Detach()

	s = h.server()
	waitRedraw(t, term, 79, 24)
	term.print(t, "drawn anew")
	c, _ = s.attach(80, 24)
	c.waitScreen(made.Pane, "drawn anew")
	if strings.Contains(c.screen(made.Pane), "deadly") || !strings.Contains(s.log.String(), "withheld=true") {
		t.Errorf("screen:\n%s\nlog:\n%s", c.screen(made.Pane), s.log)
	}
}

func TestProgramThatEndedMeanwhileClosesItsPane(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server()
	c, _ := s.attach(80, 24)
	c.space(api.Launch{})
	term := fake.next(t)
	s.leave()
	term.exit(pty.Result{ExitCode: 3})

	s = h.server()
	c, _ = s.attach(80, 24)
	testutil.WaitFor(t, deadline, "the pane to close", func() bool { return len(c.state().Panes) == 0 })
	h.waitKeys()
	if len(fake.started) > 0 {
		t.Error("the program was started again")
	}
}

// waitKeys waits until the holder has only these programs.
func (h *holding) waitKeys(want ...string) {
	h.t.Helper()
	c := h.client()
	testutil.WaitFor(h.t, deadline, fmt.Sprintf("the programs %v", want), func() bool {
		programs, err := c.List()
		if err != nil {
			h.t.Fatal(err)
		}
		var keys []string
		for _, p := range programs {
			keys = append(keys, p.Key)
		}
		return slices.Equal(keys, want)
	})
}

// Programs the saved session does not know get a pane, those that have ended
// are forgotten.
func TestProgramWithoutAPane(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 0)
	c := h.client()
	for _, key := range []string{"pn_zz", "pn_zy"} {
		term, err := c.Start(key, pty.Options{Command: []string{"agent"}})
		if err != nil {
			t.Fatal(err)
		}
		if key == "pn_zz" {
			fake.next(t).print(t, "work of "+key)
		} else {
			fake.next(t).exit(pty.Result{})
			if _, err := term.Wait(); err != nil {
				t.Fatal(err)
			}
		}
		term.Detach()
	}
	s := h.server()
	h.waitKeys("pn_zz")
	cl, st := s.attach(80, 24)
	if len(st.Spaces) != 1 || st.Spaces[0].Name != recoveredSpace {
		t.Fatalf("spaces %s", encode(st.Spaces))
	}
	cl.waitScreen("pn_zz", "work of pn_zz")
	if made := cl.space(api.Launch{}); made.Pane <= "pn_zz" && len(made.Pane) == len("pn_zz") {
		t.Errorf("the new pane is %s", made.Pane)
	}
}

// A pane whose connection breaks is neither closed nor forgotten, and closing
// it ends the program.
func TestLostConnectionKeepsThePane(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server()
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	other, _, err := h.client().Attach(string(made.Pane)) // takes the program away
	if err != nil {
		t.Fatal(err)
	}
	c.waitScreen(made.Pane, "connection to the program was lost")
	if st := c.state(); len(st.Panes) != 1 || st.Panes[0].Status != api.StatusFailed {
		t.Errorf("panes %+v", st.Panes)
	}
	other.Detach()
	if term.killed {
		t.Error("the program was ended")
	}
	c.must(api.MethodPaneClose, api.Target{ID: made.Pane}, nil)
	h.waitKeys()
	if !term.killed {
		t.Error("the program is left")
	}
}

// starterFunc is a pty.Starter.
type starterFunc func(pty.Options) (pty.Terminal, error)

func (f starterFunc) Start(o pty.Options) (pty.Terminal, error) { return f(o) }

func TestPaneIsSavedBeforeItsProgramStarts(t *testing.T) {
	fake := newFake()
	var h *holding
	missing := make(chan string, 10)
	h = startHolder(t, starterFunc(func(o pty.Options) (pty.Terminal, error) {
		for _, kv := range o.Env {
			if id, ok := strings.CutPrefix(kv, "QCREW_PANE_ID="); ok && !strings.Contains(savedState(h.dir), `"`+id+`"`) {
				missing <- id
			}
		}
		return fake.Start(o)
	}), 0)
	s := h.server()
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	for range 3 {
		c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Right}, nil)
	}
	for range 4 {
		fake.next(t)
	}
	if len(missing) > 0 {
		t.Errorf("%d panes were not saved, such as %s", len(missing), <-missing)
	}
}

func TestHandoverNeedsAHolder(t *testing.T) {
	s := startServer(t, newFake())
	s.connect().wantCode(api.CodeInvalid, api.MethodServerHandover, nil)
	h := startHolder(t, newFake(), 0)
	held := h.server()
	c := held.connect()
	c.must(api.MethodServerHandover, nil, nil)
	wait(t, "the connection to end", c.ended)
	wait(t, "Serve to return", held.ended)
	h.client() // still there
}
