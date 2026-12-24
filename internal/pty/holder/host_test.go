package holder

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestReplayAfterCheckpoint(t *testing.T) {
	f := &fakes{}
	addr, _ := startHost(t, HostOptions{Starter: f, Version: "9.9.9"})
	c := dialHost(t, addr)
	if c.HostVersion() != "9.9.9" {
		t.Errorf("host version %q", c.HostVersion())
	}
	first := startFake(t, c, "a")
	fake := f.term("a")
	fake.print("one")
	if got := readText(t, first, 3); got != "one" || first.Position() != 3 {
		t.Fatalf("%q at %d", got, first.Position())
	}
	if err := first.Checkpoint(4, []byte("S"), pty.Size{Cols: 80, Rows: 24}); !errors.Is(err, ErrPosition) {
		t.Fatalf("checkpoint of the future: %v", err)
	}
	if err := first.Checkpoint(3, []byte("S"), pty.Size{Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	if err := first.Checkpoint(3, make([]byte, MaxState+1), pty.Size{Cols: 80, Rows: 24}); !errors.Is(err, ErrStateTooLarge) {
		t.Fatalf("large checkpoint: %v", err)
	}
	first.Detach()
	fake.print("two")
	if err := dialResize(c, "a", 100); err != nil { // by a client that leaves again
		t.Fatal(err)
	}
	fake.print("three")

	second, r := attach(t, c, "a")
	if got := r.String(); got != "S@3{80 24}:two{100 24}three" || r.End != 11 || r.Withheld {
		t.Fatalf("replay %s, end %d, withheld %v", got, r.End, r.Withheld)
	}
	fake.print("four")
	if got := readText(t, second, 4); got != "four" || second.Position() != 15 {
		t.Fatalf("live %q at %d", got, second.Position())
	}
	if err := second.Kill(); err != nil {
		t.Fatal(err)
	}
	if left := keys(t, c); len(left) != 0 {
		t.Errorf("programs left: %v", left)
	}
}

func dialResize(c *Client, key string, cols uint16) error {
	term, _, err := c.Attach(key)
	if err != nil {
		return err
	}
	defer term.Detach()
	return errors.Join(term.Confirm(), term.Resize(pty.Size{Cols: cols, Rows: 24}))
}

func TestHistoryGapIsReported(t *testing.T) {
	const limit = 64 << 10
	f := &fakes{}
	addr, _ := startHost(t, HostOptions{Starter: f, History: limit})
	c := dialHost(t, addr)
	term := startFake(t, c, "a")
	f.term("a").print("begin")
	readText(t, term, 5)
	if err := term.Checkpoint(5, []byte("S"), pty.Size{Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	term.Detach()
	all := pattern(300 << 10)
	f.term("a").print(all)
	term, r := attach(t, c, "a")
	defer term.Kill()
	if string(r.State) != "S" || r.Pos != 5 || r.Lost == 0 {
		t.Fatalf("state %q at %d, lost %d", r.State, r.Pos, r.Lost)
	}
	got := r.text()
	if len(got) < limit || len(got) > 2*limit || !strings.HasSuffix(all, got) || r.Pos+r.Lost+uint64(len(got)) != r.End {
		t.Fatalf("%d bytes after a gap of %d, end %d", len(got), r.Lost, r.End)
	}
}

// pattern returns n bytes in which every part is different.
func pattern(n int) string {
	b := make([]byte, 0, n+8)
	for i := uint32(0); len(b) < n; i++ {
		b = binary.BigEndian.AppendUint32(b, i*2654435761)
	}
	return string(b[:n])
}

// A client that dies of the replay must not get it again.
func TestReplayIsWithheldUntilConfirmed(t *testing.T) {
	f := &fakes{}
	addr, _ := startHost(t, HostOptions{Starter: f})
	c := dialHost(t, addr)
	startFake(t, c, "a")
	fake := f.term("a")
	fake.print("poison")
	for round, want := range []struct {
		text     string
		withheld bool
		confirm  bool
	}{
		{"poison", false, false},
		{"", true, false},
		{"after1", false, true},
		{"after1after2", false, true},
		{"after1after2after3", false, false},
		{"", true, false},
	} {
		term, r := attach(t, c, "a")
		if r.text() != want.text || r.Withheld != want.withheld || len(r.State) > 0 {
			t.Fatalf("round %d: %v, withheld %v", round, r, r.Withheld)
		}
		if want.withheld && r.Lost != r.End {
			t.Errorf("round %d: lost %d of %d", round, r.Lost, r.End)
		}
		if want.confirm {
			if err := term.Confirm(); err != nil {
				t.Fatal(err)
			}
		}
		if round > 0 {
			fake.print("after" + string(rune('0'+round)))
			readText(t, term, 6)
		}
		term.Detach()
	}
}

func TestNewClientReplacesOld(t *testing.T) {
	f := &fakes{}
	addr, _ := startHost(t, HostOptions{Starter: f})
	c := dialHost(t, addr)
	old := startFake(t, c, "a")
	out := readAll(old, "")
	f.term("a").print("one")
	out.wait(t, "one")
	term, r := attach(t, dialHost(t, addr), "a")
	if r.text() != "one" {
		t.Errorf("replay %v", r)
	}
	if _, err := old.Wait(); !errors.Is(err, ErrDisconnected) {
		t.Errorf("Wait of the old: %v", err)
	}
	testutil.WaitFor(t, deadline, "the old reader to end", func() bool { return out.failure() != nil })
	testutil.WaitFor(t, deadline, "the old writer to fail", func() bool {
		_, err := old.Write([]byte("x"))
		return errors.Is(err, pty.ErrClosed) && errors.Is(err, ErrDisconnected)
	})
	if err := out.failure(); !errors.Is(err, ErrDisconnected) {
		t.Errorf("Read of the old: %v", err)
	}
	if err := old.Resize(pty.Size{Cols: 9, Rows: 9}); !errors.Is(err, pty.ErrClosed) {
		t.Errorf("Resize of the old: %v", err)
	}
	if err := old.Kill(); !errors.Is(err, ErrDisconnected) {
		t.Errorf("Kill of the old: %v", err)
	}
	if _, err := term.Write([]byte("new")); err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, deadline, "input of the new client", func() bool { return strings.HasSuffix(f.term("a").typed(), "new") })
}

// A reader that does not read slows its own program down and nothing else. It
// gets all output in the end, and without it the program goes on.
func TestSlowReaderHoldsUpOnlyItsProgram(t *testing.T) {
	f := &fakes{}
	addr, _ := startHost(t, HostOptions{Starter: f})
	c := dialHost(t, addr)
	slow, fast := startFake(t, c, "slow"), startFake(t, c, "fast")
	all := pattern(3 << 20)
	flood := func(name string) <-chan struct{} {
		done := make(chan struct{})
		go func() { defer close(done); f.term(name).print(all) }()
		return done
	}
	slowDone := flood("slow")
	fastDone := flood("fast")
	if got := readText(t, fast, len(all)); got != all {
		t.Fatal("the output of the fast program is damaged")
	}
	waitCh(t, fastDone, "the fast program")
	select {
	case <-slowDone:
		t.Fatal("output nobody read did not slow its program down")
	default:
	}
	if _, err := slow.Foreground(); err != nil {
		t.Errorf("requests beside unread output: %v", err)
	}
	if got := readText(t, slow, len(all)); got != all {
		t.Fatal("the output of the slow program is damaged")
	}
	waitCh(t, slowDone, "the slow program")

	slowDone = flood("slow")
	slow.Detach()
	waitCh(t, slowDone, "the program without a client")
}

func TestInputQueue(t *testing.T) {
	f := &fakes{}
	addr, _ := startHost(t, HostOptions{Starter: f})
	c := dialHost(t, addr)
	term := startFake(t, c, "a")
	f.term("a").setFull(true)
	if _, err := term.Write(make([]byte, pty.InputQueueBytes+1)); !errors.Is(err, pty.ErrInputFull) {
		t.Fatalf("input beyond the limit: %v", err)
	}
	var want strings.Builder
	for i := 0; ; i++ {
		b := []byte{byte('a' + i%26)}
		_, err := term.Write(b)
		if errors.Is(err, pty.ErrInputFull) {
			break
		}
		if err != nil || i > pty.InputQueueSize {
			t.Fatalf("write %d: %v", i, err)
		}
		want.Write(b)
	}
	if want.Len() != pty.InputQueueSize {
		t.Errorf("the queue took %d writes", want.Len())
	}
	if err := term.Resize(pty.Size{Cols: 9, Rows: 9}); err != nil {
		t.Errorf("Resize beside a full queue: %v", err)
	}
	f.term("a").setFull(false)
	testutil.WaitFor(t, deadline, "all input", func() bool { return f.term("a").typed() == want.String() })
	testutil.WaitFor(t, deadline, "room for input", func() bool { _, err := term.Write([]byte("x")); return err == nil })
}

func TestKeysAndStartErrors(t *testing.T) {
	f := &fakes{}
	addr, _ := startHost(t, HostOptions{Starter: f})
	c := dialHost(t, addr)
	a := startFake(t, c, "a")
	startFake(t, c, "b")
	if _, err := c.Start("a", pty.Options{Command: []string{"x"}}); !errors.Is(err, ErrKeyInUse) {
		t.Errorf("second program: %v", err)
	}
	if term, err := c.Starter("m").Start(pty.Options{Command: []string{"missing"}}); term != nil || err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("missing program: %v %v", term, err)
	}
	if _, err := c.Start("", pty.Options{Command: []string{"x"}}); err == nil {
		t.Error("empty key accepted")
	}
	if _, _, err := c.Attach("nobody"); !errors.Is(err, ErrNoProgram) {
		t.Errorf("attach to nothing: %v", err)
	}
	if got := keys(t, c); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("programs %v", got)
	}
	if err := a.Kill(); err != nil {
		t.Fatal(err)
	}
	if res, err := a.Wait(); err != nil || res != (pty.Result{ExitCode: -1, Signal: 1}) {
		t.Errorf("Wait after Kill: %+v %v", res, err)
	}
	if _, err := a.Read(make([]byte, 1)); err != io.EOF {
		t.Errorf("Read after Kill: %v", err)
	}
	startFake(t, c, "a") // the key is free again
}

func TestDirectoryIsTheCallers(t *testing.T) {
	f := &fakes{}
	addr, _ := startHost(t, HostOptions{Starter: f})
	term := startFake(t, dialHost(t, addr), "a")
	if wd, err := os.Getwd(); err != nil || term.Dir() != wd {
		t.Errorf("directory %q, want %q (%v)", term.Dir(), wd, err)
	}
}

func TestIdleHostEnds(t *testing.T) {
	const idle = 50 * time.Millisecond
	f := &fakes{}
	addr, ended := startHost(t, HostOptions{Starter: f, IdleTimeout: idle})
	c := dialHost(t, addr)
	over := func() bool {
		select {
		case <-ended:
			return true
		default:
			return false
		}
	}
	if testutil.Wait(5*idle, over) {
		t.Fatal("ended although a client was connected")
	}
	term := startFake(t, c, "a")
	term.Detach()
	c.Close()
	if testutil.Wait(5*idle, over) {
		t.Fatal("ended although it held a program")
	}
	f.term("a").exit(pty.Result{ExitCode: 3})
	if testutil.Wait(5*idle, over) {
		t.Fatal("ended although nobody had seen the result")
	}
	c = dialHost(t, addr)
	if ps, err := c.List(); err != nil || len(ps) != 1 || !ps[0].Ended || ps[0].Result.ExitCode != 3 {
		t.Fatalf("programs %+v, %v", ps, err)
	}
	term, _ = attach(t, c, "a")
	if res, err := term.Wait(); err != nil || res.ExitCode != 3 {
		t.Fatalf("Wait: %+v %v", res, err)
	}
	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	c.Close()
	waitCh(t, ended, "the idle host to end")
}

func TestStopWaitsForAStartingProgram(t *testing.T) {
	f := &fakes{hold: make(chan struct{})}
	addr, ended := startHost(t, HostOptions{Starter: f})
	c := dialHost(t, addr)
	started, stopped := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := c.Start("a", pty.Options{Command: []string{"held"}})
		started <- err
	}()
	waitCh(t, f.hold, "the start to begin")
	go func() { stopped <- c.Stop() }()
	testutil.WaitFor(t, deadline, "the host to refuse programs", func() bool {
		_, err := c.Start("b", pty.Options{Command: []string{"b"}})
		return err != nil && !errors.Is(err, ErrKeyInUse)
	})
	close(f.hold)
	// The host can end before its answer has been read.
	if err := waitCh(t, started, "the start"); !errors.Is(err, ErrStopping) && !errors.Is(err, ErrDisconnected) {
		t.Errorf("Start: %v", err)
	}
	if err := waitCh(t, stopped, "the stop"); err != nil {
		t.Errorf("Stop: %v", err)
	}
	waitCh(t, ended, "the end of the host")
	if !f.term("held").ended() {
		t.Error("the starting program was left")
	}
	if _, err := Connect(addr, "test"); err == nil {
		t.Error("the address is still served")
	}
}

// rawConn negotiates and then lets the test send anything.
func rawConn(t *testing.T, addr string) *conn {
	t.Helper()
	rw, err := proto.Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	c := &conn{rw: rw}
	t.Cleanup(c.close)
	if _, err := c.hello("raw"); err != nil {
		t.Fatal(err)
	}
	return c
}

// faults are what a client may do wrong. closes tells whether the host ends the
// connection. Otherwise it goes on.
var faults = map[string]struct {
	closes bool
	do     func(*conn)
}{

	"huge frame":        {true, func(c *conn) { _, _ = c.rw.Write([]byte{0xff, 0xff, 0xff, 0xff, 1}) }},
	"not JSON":          {true, func(c *conn) { _ = c.write(frameControl, []byte("{")) }},
	"wrong field type":  {true, func(c *conn) { _ = c.write(frameControl, []byte(`{"op":"list","id":"x"}`)) }},
	"input without one": {true, func(c *conn) { _ = c.write(frameInput, []byte("x")) }},
	"start of nothing":  {true, func(c *conn) { _ = c.send(&message{Op: "start", ID: 2, Key: "n"}) }},
	"two programs": {true, func(c *conn) {
		_ = c.send(&message{Op: "attach", ID: 2, Key: "a"})
		_ = c.send(&message{Op: "attach", ID: 3, Key: "a"})
	}},
	"input flood": {true, func(c *conn) {
		_ = c.send(&message{Op: "attach", ID: 2, Key: "a"})
		for range 2 * pty.InputQueueSize {
			_ = c.write(frameInput, []byte("x"))
		}
	}},
	"large input": {true, func(c *conn) {
		_ = c.send(&message{Op: "attach", ID: 2, Key: "a"})
		_ = c.write(frameInput, make([]byte, pty.InputQueueBytes+1))
	}},
	"unknown frame":   {false, func(c *conn) { _ = c.write(99, []byte("x")) }},
	"null":            {false, func(c *conn) { _ = c.write(frameControl, []byte("null")) }},
	"resize of none":  {false, func(c *conn) { _ = c.send(&message{Op: "resize", ID: 2, Size: &wireSize{Cols: 80, Rows: 24}}) }},
	"no size":         {false, func(c *conn) { attached(c, &message{Op: "resize"}) }},
	"unknown request": {false, func(c *conn) { attached(c, &message{Op: "future"}) }},
	"wild ack":        {false, func(c *conn) { attached(c, &message{Op: "ack", Pos: 1 << 63}) }},
	"wild checkpoint": {false, func(c *conn) {
		attached(c, &message{Op: "checkpoint", Pos: 1 << 63, Size: &wireSize{Cols: 80, Rows: 24}})
	}},
	"no state": {false, func(c *conn) { attached(c, &message{Op: "checkpoint", Size: &wireSize{Cols: 80, Rows: 24}}) }},
}

// reaction asks the host for something and returns nil if it answers.
func reaction(t *testing.T, c *conn) error {
	t.Helper()
	result := make(chan error, 1)
	go func() {
		_ = c.send(&message{Op: "list", ID: 100})
		for {
			ft, b, err := c.read(maxFrame)
			if err != nil {
				result <- err
				return
			}
			if ft != frameControl {
				continue
			}
			if m, err := decode(b); err != nil || m.ID == 100 {
				result <- err
				return
			}
		}
	}()
	return waitCh(t, result, "the host's reaction")
}

func TestFaultyClients(t *testing.T) {
	f := &fakes{}
	addr, _ := startHost(t, HostOptions{Starter: f})
	c := dialHost(t, addr)
	startFake(t, c, "a").Detach()
	fake := f.term("a")
	fake.print("text")
	fake.setFull(true)
	for name, tt := range faults {
		t.Run(name, func(t *testing.T) {
			raw := rawConn(t, addr)
			tt.do(raw)
			if err := reaction(t, raw); (err != nil) != tt.closes {
				t.Errorf("connection ended with %v", err)
			}
			if got := keys(t, c); !slices.Equal(got, []string{"a"}) {
				t.Errorf("programs %v", got)
			}
		})
	}
	fake.print("more")
	term, _ := attach(t, c, "a")
	fake.print("live")
	if got := readText(t, term, 4); got != "live" {
		t.Errorf("read %q", got)
	}
}

func attached(c *conn, m *message) {
	_ = c.send(&message{Op: "attach", ID: 2, Key: "a"})
	m.ID = 3
	_ = c.send(m)
}

// panics is a program whose directory cannot be asked for.
type panics struct{ *fakeTerm }

func (panics) Dir() string { panic("test") }

type panicStarter struct{ fakes }

func (s *panicStarter) Start(o pty.Options) (pty.Terminal, error) {
	if o.Command[0] == "worst" {
		panic("test")
	}
	term, err := s.fakes.Start(o)
	return panics{term.(*fakeTerm)}, err
}

func TestFaultEndsOnlyItsConnection(t *testing.T) {
	addr, _ := startHost(t, HostOptions{Starter: &panicStarter{}})
	c := dialHost(t, addr)
	term := startFake(t, c, "a")
	if dir := term.Dir(); dir != "" {
		t.Errorf("Dir = %q", dir)
	}
	if _, err := c.Start("w", pty.Options{Command: []string{"worst"}}); err == nil {
		t.Error("no error from a starter that panics")
	}
	if got := keys(t, c); !slices.Equal(got, []string{"a"}) {
		t.Errorf("programs %v", got)
	}
}
