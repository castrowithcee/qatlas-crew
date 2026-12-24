package holder

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const deadline = 60 * time.Second // long because the machine may be busy

var addrCounter atomic.Int32

// testAddr returns an address that is unique and short enough for a socket.
func testAddr(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("qcrew-holder-test-%d-%d", os.Getpid(), addrCounter.Add(1))
	}
	dir, err := os.MkdirTemp("/tmp", "qh")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "s")
}

// waitCh waits for a value or the closing of ch.
func waitCh[T any](t *testing.T, ch <-chan T, what string) (v T) {
	t.Helper()
	select {
	case v = <-ch:
	case <-time.After(deadline):
		t.Fatalf("timed out waiting for %s", what)
	}
	return v
}

// startHost serves in this process. The channel is closed when Serve returns,
// which the test's end enforces.
func startHost(t *testing.T, opts HostOptions) (string, <-chan struct{}) {
	t.Helper()
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		if err := Serve(ctx, l, opts); err != nil {
			t.Errorf("Serve: %v", err)
		}
	}()
	t.Cleanup(func() {
		cancel()
		waitCh(t, ended, "the end of the host")
	})
	return addr, ended
}

func dialHost(t *testing.T, addr string) *Client {
	t.Helper()
	c, err := Connect(addr, "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

// fakes starts terminals the test controls. Command[0] is their name.
type fakes struct {
	mu    sync.Mutex
	terms map[string]*fakeTerm
	hold  chan struct{} // the start of "held" sends and then receives on it
}

func (f *fakes) Start(o pty.Options) (pty.Terminal, error) {
	if o.Command[0] == "held" {
		f.hold <- struct{}{}
		<-f.hold
	}
	if o.Command[0] == "missing" {
		return nil, &os.PathError{Op: "start", Path: "missing", Err: os.ErrNotExist}
	}
	r, w := io.Pipe()
	t := &fakeTerm{out: w, in: r, exited: make(chan struct{}), dir: o.Dir}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.terms == nil {
		f.terms = map[string]*fakeTerm{}
	}
	f.terms[o.Command[0]] = t
	return t, nil
}

func (f *fakes) term(name string) *fakeTerm {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.terms[name]
}

type fakeTerm struct {
	out *io.PipeWriter
	in  *io.PipeReader
	dir string

	mu     sync.Mutex
	input  []byte
	full   bool
	exited chan struct{}
	once   sync.Once
	res    pty.Result
}

// print returns once the host has stored s: it then asks for more.
func (f *fakeTerm) print(s string) {
	_, _ = f.out.Write([]byte(s))
	_, _ = f.out.Write(nil)
}

func (f *fakeTerm) exit(res pty.Result) { f.once.Do(func() { f.res = res; close(f.exited) }) }

func (f *fakeTerm) ended() bool {
	select {
	case <-f.exited:
		return true
	default:
		return false
	}
}

func (f *fakeTerm) setFull(full bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.full = full
}

func (f *fakeTerm) typed() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.input)
}

func (f *fakeTerm) Read(p []byte) (int, error) { return f.in.Read(p) }

func (f *fakeTerm) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case f.ended():
		return 0, pty.ErrClosed
	case f.full:
		return 0, pty.ErrInputFull
	}
	f.input = append(f.input, p...)
	return len(p), nil
}

func (f *fakeTerm) Resize(s pty.Size) error {
	switch {
	case s.Cols == 0 || s.Rows == 0:
		return errors.New("pty: invalid size")
	case f.ended():
		return pty.ErrClosed
	}
	return nil
}

func (f *fakeTerm) Foreground() (pty.Process, error) {
	job, err := f.ForegroundJob()
	if err != nil {
		return pty.Process{}, err
	}
	return job[0], nil
}

func (f *fakeTerm) Others() ([]pty.Process, error) {
	if f.ended() {
		return nil, pty.ErrNoForeground
	}
	return []pty.Process{{Name: "sleep", Args: []string{"sleep", "9"}}}, nil
}

func (f *fakeTerm) ForegroundJob() ([]pty.Process, error) {
	if f.ended() {
		return nil, pty.ErrNoForeground
	}
	return []pty.Process{{Name: "sh", Args: []string{"-sh"}, Own: true}, {Name: "vi", Args: []string{"vi", "a b"}}}, nil
}

func (f *fakeTerm) Place(id pty.ProcessID) (pty.Place, error) {
	if id == (pty.ProcessID{PID: 7, Start: 1}) {
		return pty.Behind, nil
	}
	return pty.Gone, nil
}

func (f *fakeTerm) Dir() string { return f.dir }

func (f *fakeTerm) Kill() error {
	f.exit(pty.Result{ExitCode: -1, Signal: 1})
	return f.out.Close()
}

func (f *fakeTerm) Wait() (pty.Result, error) {
	<-f.exited
	return f.res, nil
}

// output collects what a terminal prints until Read fails.
type output struct {
	mu   sync.Mutex
	text strings.Builder
	err  error
}

func readAll(term *Terminal, before string) *output {
	o := &output{}
	o.text.WriteString(before)
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := term.Read(b)
			o.mu.Lock()
			o.text.Write(b[:n])
			o.err = err
			o.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return o
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.String()
}

func (o *output) failure() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.err
}

func (o *output) wait(t *testing.T, want string) {
	t.Helper()
	if !testutil.Wait(deadline, func() bool { return strings.Contains(o.String(), want) }) {
		t.Fatalf("no %q in the output, last: %.200q", want, tail(o.String(), 200))
	}
}

func tail(s string, n int) string { return s[max(0, len(s)-n):] }

// readText reads exactly n bytes.
func readText(t *testing.T, term *Terminal, n int) string {
	t.Helper()
	got := make(chan string, 1)
	go func() {
		b := make([]byte, n)
		m, err := io.ReadFull(term, b)
		if err != nil {
			t.Errorf("Read: %v", err)
		}
		got <- string(b[:m])
	}()
	return waitCh(t, got, "output")
}

// text joins the output of a replay.
func (r *Replay) text() string {
	var b strings.Builder
	for _, s := range r.Steps {
		b.Write(s.Data)
	}
	return b.String()
}

func attach(t *testing.T, c *Client, key string) (*Terminal, *Replay) {
	t.Helper()
	term, r, err := c.Attach(key)
	if err != nil {
		t.Fatal(err)
	}
	return term, r
}

func startFake(t *testing.T, c *Client, name string) *Terminal {
	t.Helper()
	term, err := c.Start(name, pty.Options{Command: []string{name}})
	if err != nil {
		t.Fatal(err)
	}
	return term
}

func keys(t *testing.T, c *Client) []string {
	t.Helper()
	ps, err := c.List()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range ps {
		out = append(out, p.Key)
	}
	slices.Sort(out)
	return out
}
