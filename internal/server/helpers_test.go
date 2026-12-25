package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// deadline bounds every wait. It is long because the machine may be busy.
const deadline = 60 * time.Second

var addrCounter atomic.Int32

// testAddr returns a unique local address. Socket paths must stay short, so it
// does not use the test's own directory.
func testAddr(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("qcrew-server-test-%d-%d", os.Getpid(), addrCounter.Add(1))
	}
	dir, err := os.MkdirTemp("/tmp", "qs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "s")
}

// logBuffer collects the server's log.
type logBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func (l *logBuffer) lacks(t *testing.T, contents ...string) {
	t.Helper()
	for _, c := range contents {
		if strings.Contains(l.String(), c) {
			t.Errorf("the log holds %q:\n%s", c, l)
		}
	}
}

// testServer is a server on a local address. It is stopped at the end of the
// test at the latest.
type testServer struct {
	*Server
	t       *testing.T
	addr    string
	log     *logBuffer
	cleaned atomic.Bool
	ended   chan struct{}
	err     error // valid once ended is closed
}

func startServer(t *testing.T, starter pty.Starter) *testServer {
	t.Helper()
	return startServerWith(t, starter, nil)
}

func startServerWith(t *testing.T, starter pty.Starter, agents *agent.Catalog) *testServer {
	t.Helper()
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	return serveOn(t, starter, addr, l, agents)
}

func serveOn(t *testing.T, starter pty.Starter, addr string, l proto.Listener, agents *agent.Catalog,
	change ...func(*Options),
) *testServer {
	s := &testServer{t: t, addr: addr, log: &logBuffer{}, ended: make(chan struct{})}
	o := Options{
		Starter: starter, Version: "test", Logger: slog.New(slog.NewTextHandler(s.log, nil)),
		Cleanup: func() { s.cleaned.Store(true) }, Agents: agents,
		// Integrations must never reach the real home, also in a test that forgets it.
		Environ: []string{"HOME=" + t.TempDir()},
		// Nor may a test reach sudo.
		Sudo: SudoOptions{Starter: noSudo{}},
	}
	for _, fn := range change {
		fn(&o)
	}
	s.Server = New(o)
	go func() {
		defer close(s.ended)
		s.err = s.Serve(l)
	}()
	t.Cleanup(s.stop)
	return s
}

// noSudo starts nothing.
type noSudo struct{}

func (noSudo) Start(context.Context, string, io.Writer) (io.ReadWriteCloser, error) {
	return nil, errors.New("this test has no sudo")
}

func (s *testServer) stop() {
	s.t.Helper()
	s.Stop()
	wait(s.t, "the server to stop", s.ended)
	if s.err != nil {
		s.t.Errorf("Serve: %v", s.err)
	}
	if err := s.session.Validate(); err != nil {
		s.t.Errorf("session: %v", err)
	}
	if strings.Contains(s.log.String(), "internal error") {
		s.t.Errorf("log:\n%s", s.log)
	}
}

func wait(t *testing.T, what string, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(deadline):
		t.Fatalf("timed out waiting for %s", what)
	}
}

type event struct {
	seq  uint64
	name string
	api.Event
}

type frame struct {
	pane  state.ID
	delta bool
	at    time.Time
}

// testClient speaks the protocol and keeps what it is told.
type testClient struct {
	t     *testing.T
	conn  *proto.Conn
	ended chan struct{}

	mu      sync.Mutex
	lastID  uint64
	replies map[uint64]chan *proto.Message
	asked   map[uint64]*proto.Message // requests without an answer yet
	views   map[state.ID]*proto.View
	events  []event
	frames  []frame
	images  proto.ImageStore
	pixels  map[uint64]int // bytes received of each image
	lists   int            // of placements
	drawn   int            // frames of any kind that show something
	before  int            // drawn, as of the last answer
	stop    func()         // runs once after the next pixels, before anything else is read
}

func (s *testServer) connect(caps ...string) *testClient {
	s.t.Helper()
	rw, err := proto.Dial(s.addr)
	if err != nil {
		s.t.Fatal(err)
	}
	conn, err := proto.ClientHandshake(rw, proto.Hello{Version: 1, MinVersion: 1, Capabilities: caps, Program: "test"})
	if err != nil {
		s.t.Fatal(err)
	}
	c := &testClient{t: s.t, conn: conn, ended: make(chan struct{}),
		replies: map[uint64]chan *proto.Message{}, asked: map[uint64]*proto.Message{}, views: map[state.ID]*proto.View{}, pixels: map[uint64]int{}}
	go c.read()
	s.t.Cleanup(func() { conn.Close() })
	return c
}

// attach connects a client that can take deltas and attaches it.
func (s *testServer) attach(cols, rows int) (*testClient, api.State) {
	s.t.Helper()
	c := s.connect(proto.CapScreenDelta, proto.CapAllKeys, proto.CapScreenMatches)
	var st api.State
	c.must(api.MethodClientAttach, api.Size{Cols: cols, Rows: rows}, &st)
	return c, st
}

func (c *testClient) read() {
	defer close(c.ended)
	for {
		in, err := c.conn.Recv()
		if err != nil {
			return
		}
		c.mu.Lock()
		if in.Message == nil {
			c.drawn++
		}
		if in.Screen != nil {
			c.takeScreen(in.Screen)
		} else if in.Message == nil {
			c.takeImages(in)
		} else {
			c.takeMessage(in.Message)
		}
		stop := c.stop
		if in.Image == nil {
			stop = nil
		} else {
			c.stop = nil
		}
		c.mu.Unlock()
		if stop != nil {
			stop()
		}
	}
}

func (c *testClient) takeScreen(f *proto.Screen) {
	id := state.ID(f.Pane)
	if c.views[id] == nil {
		c.views[id] = &proto.View{}
	}
	if err := c.views[id].Apply(f); err != nil {
		c.t.Errorf("frame of %s: %v", id, err)
	}
	c.frames = append(c.frames, frame{id, f.Delta, time.Now()})
}

func (c *testClient) takeMessage(m *proto.Message) {
	checkSchema(c.t, m, c.asked[m.ID])
	delete(c.asked, m.ID)
	if m.Kind == proto.KindResponse {
		c.before = c.drawn
		c.replies[m.ID] <- m
		delete(c.replies, m.ID)
		return
	}
	e := event{seq: m.Seq, name: m.Method}
	if len(m.Params) > 0 { // state.reset has none
		if err := json.Unmarshal(m.Params, &e.Event); err != nil {
			c.t.Errorf("event %s: %v", m.Method, err)
		}
	}
	c.events = append(c.events, e)
}

// call runs a method. A failure reported by the server is a *proto.Error.
func (c *testClient) call(method string, params, result any) error {
	c.t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		c.t.Fatal(err)
	}
	ch := make(chan *proto.Message, 1)
	c.mu.Lock()
	c.lastID++
	id := c.lastID
	c.replies[id] = ch
	request := &proto.Message{Kind: proto.KindRequest, ID: id, Method: method, Params: raw}
	c.asked[id] = request
	c.mu.Unlock()
	if err := c.conn.Send(request); err != nil {
		return err
	}
	select {
	case m := <-ch:
		if m.Error != nil {
			return m.Error
		}
		if result != nil {
			if err := json.Unmarshal(m.Result, result); err != nil {
				c.t.Fatalf("%s: %v", method, err)
			}
		}
		return nil
	case <-c.ended:
		return errors.New("connection ended")
	case <-time.After(deadline):
		c.t.Fatalf("no answer to %s", method)
		return nil
	}
}

func (c *testClient) must(method string, params, result any) {
	c.t.Helper()
	if err := c.call(method, params, result); err != nil {
		c.t.Fatalf("%s: %v", method, err)
	}
}

func (c *testClient) wantCode(code, method string, params any) {
	c.t.Helper()
	var e *proto.Error
	if err := c.call(method, params, nil); !errors.As(err, &e) || e.Code != code {
		c.t.Errorf("%s(%+v) = %v, want code %s", method, params, err, code)
	}
}

// space creates a space, shows it to the client and returns what was made.
func (c *testClient) space(l api.Launch) (made api.Created) {
	c.t.Helper()
	c.must(api.MethodSpaceCreate, api.SpaceCreate{Focus: true, Launch: l}, &made)
	return made
}

func (c *testClient) typeText(pane state.ID, text string) {
	c.t.Helper()
	c.must(api.MethodPaneInput, api.PaneInput{Pane: pane, Data: []byte(text)}, nil)
}

// screen returns the text of a pane as the client knows it.
func (c *testClient) screen(pane state.ID) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.views[pane]
	if v == nil || v.Screen() == nil {
		return ""
	}
	var b strings.Builder
	for i, cell := range v.Screen().Cells {
		if i > 0 && i%int(v.Screen().Cols) == 0 {
			b.WriteByte('\n')
		}
		if cell.Text == "" {
			b.WriteByte(' ')
		}
		b.WriteString(cell.Text)
	}
	return b.String()
}

func (c *testClient) waitScreen(pane state.ID, want string) {
	c.t.Helper()
	if !testutil.Wait(deadline, func() bool { return strings.Contains(c.screen(pane), want) }) {
		c.t.Fatalf("pane %s never showed %q:\n%s", pane, want, c.screen(pane))
	}
}

func (c *testClient) waitEvent(name string, match func(api.Event) bool) (found api.Event) {
	c.t.Helper()
	testutil.WaitFor(c.t, deadline, "event "+name, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		for _, e := range c.events {
			if e.name == name && match(e.Event) {
				found = e.Event
				return true
			}
		}
		return false
	})
	return found
}

// framesOf returns the frames of a pane so far.
func (c *testClient) framesOf(pane state.ID) (out []frame) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, f := range c.frames {
		if f.pane == pane {
			out = append(out, f)
		}
	}
	return out
}

// fakeStarter starts programs that the test plays.
type fakeStarter struct {
	gate    chan struct{} // if set, Start waits for it
	err     error
	started chan *fakeTerm
}

func newFake() *fakeStarter { return &fakeStarter{started: make(chan *fakeTerm, 100)} }

func (f *fakeStarter) Start(o pty.Options) (pty.Terminal, error) {
	if f.gate != nil {
		<-f.gate
	}
	if f.err != nil {
		return nil, f.err
	}
	t := &fakeTerm{opts: o, size: o.Size, out: make(chan string), gone: make(chan struct{})}
	f.started <- t
	return t, nil
}

func (f *fakeStarter) next(t *testing.T) *fakeTerm {
	t.Helper()
	select {
	case term := <-f.started:
		return term
	case <-time.After(deadline):
		t.Fatal("no program was started")
		return nil
	}
}

type fakeTerm struct {
	opts pty.Options
	out  chan string
	gone chan struct{}
	once sync.Once

	mu     sync.Mutex
	input  strings.Builder
	dir    string // as the system tells it
	size   pty.Size
	sizes  int // changes of the size
	full   bool
	killed bool
	result pty.Result
	others []pty.Process
	job    []pty.Process
	places map[pty.ProcessID]pty.Place
	looks  int // at the foreground
}

// print returns once the pane has taken the output before this one.
func (f *fakeTerm) print(t *testing.T, s string) {
	t.Helper()
	select {
	case f.out <- s:
	case <-time.After(deadline):
		t.Fatal("the pane does not read")
	}
}

func (f *fakeTerm) exit(r pty.Result) {
	f.once.Do(func() { f.result = r; close(f.gone) })
}

func (f *fakeTerm) Read(p []byte) (int, error) {
	select {
	case s := <-f.out:
		return copy(p, s), nil
	case <-f.gone:
		return 0, errors.New("EOF")
	}
}

func (f *fakeTerm) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.full {
		return 0, pty.ErrInputFull
	}
	return f.input.Write(p)
}

func (f *fakeTerm) Resize(s pty.Size) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.size = s
	f.sizes++
	return nil
}

func (f *fakeTerm) resizes() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sizes
}

// front puts programs into the foreground.
func (f *fakeTerm) front(job ...pty.Process) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.job = job
}

func (f *fakeTerm) Foreground() (pty.Process, error) {
	job, err := f.ForegroundJob()
	if err != nil {
		return pty.Process{}, err
	}
	return job[0], nil
}

// place says where a process is that is not in the foreground job. Without
// that it is gone.
func (f *fakeTerm) place(id pty.ProcessID, place pty.Place) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.places = map[pty.ProcessID]pty.Place{id: place}
}

func (f *fakeTerm) Place(id pty.ProcessID) (pty.Place, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if place, ok := f.places[id]; ok {
		return place, nil
	}
	return pty.Gone, nil
}

func (f *fakeTerm) Others() ([]pty.Process, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.others, nil
}

func (f *fakeTerm) ForegroundJob() ([]pty.Process, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.looks++
	if len(f.job) == 0 {
		return nil, pty.ErrNoForeground
	}
	return f.job, nil
}

func (f *fakeTerm) Dir() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dir
}

func (f *fakeTerm) setDir(dir string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dir = dir
}

func (f *fakeTerm) Kill() error {
	f.mu.Lock()
	f.killed = true
	f.mu.Unlock()
	f.exit(pty.Result{ExitCode: -1, Signal: 9})
	return nil
}

func (f *fakeTerm) Wait() (pty.Result, error) { <-f.gone; return f.result, nil }

func (f *fakeTerm) waitInput(t *testing.T, want string) {
	t.Helper()
	testutil.WaitFor(t, deadline, "input "+want, func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return strings.Contains(f.input.String(), want)
	})
}

func (f *fakeTerm) waitSize(t *testing.T, cols, rows uint16) {
	t.Helper()
	testutil.WaitFor(t, deadline, fmt.Sprintf("size %dx%d", cols, rows), func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.size.Cols == cols && f.size.Rows == rows
	})
}
