package server

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// The tests in this file run real programs in real terminals. The program is
// the test binary itself, so that they are the same on every system.

const (
	envProgram = "QCREW_TEST_PROGRAM"
	envTracker = "QCREW_TEST_TRACKER"
	envWrapped = "QCREW_TEST_WRAPPED"
)

func TestMain(m *testing.M) {
	if name := os.Getenv(envProgram); name != "" {
		if err := playProgram(name); err != nil {
			fmt.Println("test program:", err)
			os.Exit(1)
		}
		return
	}
	// Use the ConPTY of the system, so that no test touches the data directory.
	os.Setenv("QCREW_CONPTY_DIR", "none")
	hidden, err := hideSudo()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(hidden)
	os.Exit(code)
}

// hideSudo puts a sudo that does nothing before the real one, whatever a test forgets. It returns its folder.
func hideSudo() (string, error) {
	dir, err := os.MkdirTemp("", "qcrew-sudo")
	if err != nil {
		return "", err
	}
	os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir, os.WriteFile(filepath.Join(dir, "sudo"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
}

// systemPrograms are test programs of one operating system.
var systemPrograms = map[string]func() error{}

// playProgram runs in a pane. Its connection to the tracker ends with the
// process, however that ends.
func playProgram(name string) error {
	life, err := proto.Dial(os.Getenv(envTracker))
	if err != nil {
		return err
	}
	defer life.Close()
	if _, err := life.Write([]byte{1}); err != nil {
		return err
	}
	if play := systemPrograms[name]; play != nil {
		return play()
	}
	switch name {
	case "count":
		for i := 1; ; i++ {
			fmt.Printf("count=%d.\r\n", i)
			time.Sleep(10 * time.Millisecond)
		}
	case "echo":
		fmt.Println("ready.")
		in := bufio.NewScanner(os.Stdin)
		for in.Scan() {
			fmt.Printf("got:%s.\n", in.Text())
		}
		return in.Err()
	case "agent":
		return playAgent()
	case "family", "wrapper":
		path, next := os.Args[0], "hang"
		if name == "wrapper" {
			path, next = os.Getenv(envWrapped), "agent"
		}
		child := exec.Command(path)
		child.Env = append(os.Environ(), envProgram+"="+next)
		child.Stdin, child.Stdout, child.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			return err
		}
	case "hang":
	default:
		return errors.New("unknown name " + name)
	}
	fmt.Println(name + " up.")
	for { // never reads its input
		time.Sleep(time.Hour)
	}
}

// tracker knows which test programs are alive.
type tracker struct {
	addr string
	mu   sync.Mutex
	seen int
	live int
}

// track returns a tracker. At the end of the test it proves that no program is
// left. Call it before startServer, so that the check runs after the stop.
func track(t *testing.T) *tracker {
	t.Helper()
	tr := &tracker{addr: testAddr(t)}
	l, err := proto.Listen(tr.addr)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			rw, err := l.Accept()
			if err != nil {
				return
			}
			go tr.follow(rw)
		}
	}()
	t.Cleanup(func() {
		tr.waitLive(t, 0)
		l.Close()
	})
	return tr
}

func (tr *tracker) follow(rw io.ReadWriteCloser) {
	defer rw.Close()
	if _, err := rw.Read(make([]byte, 1)); err != nil {
		return
	}
	tr.add(1)
	_, _ = io.Copy(io.Discard, rw)
	tr.add(-1)
}

func (tr *tracker) add(n int) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tr.live += n
	tr.seen += max(n, 0)
}

func (tr *tracker) waitLive(t *testing.T, n int) {
	t.Helper()
	testutil.WaitFor(t, deadline, fmt.Sprintf("%d live programs", n), func() bool {
		tr.mu.Lock()
		defer tr.mu.Unlock()
		return tr.live == n
	})
}

func (tr *tracker) launch(name string) api.Launch {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return api.Launch{Command: []string{exe}, Env: []string{envProgram + "=" + name, envTracker + "=" + tr.addr}}
}

var countRE = regexp.MustCompile(`count=(\d+)\.`)

// count returns the highest number the client sees in a "count" pane.
func (c *testClient) count(pane state.ID) (n int) {
	for _, m := range countRE.FindAllStringSubmatch(c.screen(pane), -1) {
		v, _ := strconv.Atoi(m[1])
		n = max(n, v)
	}
	return n
}

func (c *testClient) waitCount(pane state.ID, above int) int {
	c.t.Helper()
	testutil.WaitFor(c.t, deadline, fmt.Sprintf("a count above %d", above), func() bool { return c.count(pane) > above })
	return c.count(pane)
}

func TestProgramSurvivesALostClient(t *testing.T) {
	tr := track(t)
	s := startServer(t, pty.Native{})
	c, _ := s.attach(80, 24)
	made := c.space(tr.launch("count"))
	last := c.waitCount(made.Pane, 3)
	c.conn.Close() // without a word, as after a crash
	testutil.WaitFor(t, deadline, "the server to notice", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.clients) == 0
	})
	again, st := s.attach(80, 24)
	if len(st.Panes) != 1 || st.Panes[0].ID != made.Pane || st.View.Pane != made.Pane {
		t.Fatalf("state after the return: %+v", st)
	}
	again.waitCount(made.Pane, last+3)
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if tr.seen != 1 {
		t.Errorf("%d programs were started", tr.seen)
	}
}

func TestClientsSeeDifferentTabs(t *testing.T) {
	tr := track(t)
	s := startServer(t, pty.Native{})
	a, _ := s.attach(80, 24)
	first := a.space(tr.launch("echo"))
	b, _ := s.attach(100, 30)
	var second api.Created
	b.must(api.MethodTabCreate, api.TabCreate{Space: first.Space, Focus: true, Launch: tr.launch("echo")}, &second)
	a.waitScreen(first.Pane, "ready.")
	b.waitScreen(second.Pane, "ready.")
	a.typeText(first.Pane, "alpha\r")
	b.typeText(second.Pane, "beta\r")
	a.waitScreen(first.Pane, "got:alpha.")
	b.waitScreen(second.Pane, "got:beta.")
	if len(a.framesOf(second.Pane)) != 0 || strings.Contains(b.screen(first.Pane), "alpha") {
		t.Error("a client was sent the other one's tab")
	}
}

func TestStuckProgramHoldsUpNobody(t *testing.T) {
	tr := track(t)
	s := startServer(t, pty.Native{})
	c, _ := s.attach(80, 24)
	stuck := c.space(tr.launch("hang"))
	c.waitScreen(stuck.Pane, "hang up.")
	var other api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: stuck.Pane, Direction: api.Right, Launch: tr.launch("echo")}, &other)
	c.waitScreen(other.Pane, "ready.")
	// More than the input queue holds. Whether it fills up depends on how much
	// the system's terminal takes itself.
	part := []byte(strings.Repeat("x", 64<<10))
	for range pty.InputQueueBytes/len(part) + 16 {
		err := c.call(api.MethodPaneInput, api.PaneInput{Pane: stuck.Pane, Data: part}, nil)
		var e *proto.Error
		if err != nil && (!errors.As(err, &e) || e.Code != api.CodeInputFull) {
			t.Fatal(err)
		}
	}
	c.typeText(other.Pane, "alive\r")
	c.waitScreen(other.Pane, "got:alive.")
	c.must(api.MethodPaneClose, api.Target{ID: stuck.Pane}, nil)
	tr.waitLive(t, 1)
}

func TestClientThatDoesNotReadHoldsUpNobody(t *testing.T) {
	tr := track(t)
	s := startServer(t, pty.Native{})
	c, _ := s.attach(200, 100)
	made := c.space(tr.launch("count"))
	c.waitCount(made.Pane, 0)

	rw, err := proto.Dial(s.addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rw.Close() })
	deaf, err := proto.ClientHandshake(rw, proto.Hello{Version: 1, MinVersion: 1}) // full screens only
	if err != nil {
		t.Fatal(err)
	}
	if err := deaf.Send(&proto.Message{Kind: proto.KindRequest, ID: 1, Method: api.MethodClientAttach,
		Params: encode(api.Size{Cols: 200, Rows: 100})}); err != nil {
		t.Fatal(err)
	}
	c.waitEvent(state.EvClientJoined, func(e api.Event) bool { return e.Client != "" })
	last := c.count(made.Pane)
	for range 20 {
		last = c.waitCount(made.Pane, last+3)
	}
	c.must(api.MethodPaneFocus, api.Target{ID: made.Pane}, nil)
}

func TestStopLeavesNothing(t *testing.T) {
	tr := track(t)
	s := startServer(t, pty.Native{})
	c, _ := s.attach(80, 24)
	family := c.space(tr.launch("family"))
	c.waitScreen(family.Pane, "family up.")
	hidden := c.space(tr.launch("count"))
	c.waitCount(hidden.Pane, 0)
	tr.waitLive(t, 3)
	c.must(api.MethodServerStop, nil, nil)
	wait(t, "the connection to end", c.ended)
	if !s.cleaned.Load() {
		t.Error("the connection ended before the cleanup")
	}
	if rw, err := proto.Dial(s.addr); err == nil {
		rw.Close()
		t.Error("the address still answers")
	}
	wait(t, "Serve to return", s.ended)
	tr.waitLive(t, 0)
}

func TestProgramThatEndsClosesItsPane(t *testing.T) {
	tr := track(t)
	s := startServer(t, pty.Native{})
	c, _ := s.attach(80, 24)
	made := c.space(tr.launch("no such program"))
	e := c.waitEvent(state.EvPaneExited, func(e api.Event) bool { return e.Pane == made.Pane })
	if e.Code != 1 {
		t.Errorf("exit status %d", e.Code)
	}
	c.waitEvent(state.EvSpaceClosed, func(e api.Event) bool { return e.Space == made.Space })
}
