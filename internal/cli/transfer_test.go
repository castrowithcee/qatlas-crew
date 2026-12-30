package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/server"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// These tests copy between two servers in this process, over lines with a delay. Only here may a test use both the
// client and the server.

// station is a machine: a server and the way to it.
type station struct {
	t     *testing.T
	name  string
	addr  string
	delay time.Duration // of the line, in each direction
	cut   atomic.Int64  // bytes to the server after which the line breaks once, 0 for never
	lines atomic.Int32  // open ones
	dials atomic.Int32
}

var stations atomic.Int32

func newStation(t *testing.T, delay time.Duration, change ...func(*server.Options)) *station {
	t.Helper()
	s := &station{t: t, name: fmt.Sprintf("m%d", stations.Add(1)), delay: delay}
	if s.addr = fmt.Sprintf("qcrew-transfer-test-%d-%s", os.Getpid(), s.name); runtime.GOOS != "windows" {
		dir, err := os.MkdirTemp("/tmp", "qt") // a socket needs a short path
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		s.addr = filepath.Join(dir, "s")
	}
	l, err := proto.Listen(s.addr)
	if err != nil {
		t.Fatal(err)
	}
	o := server.Options{Starter: echoes{}, Version: "test", Environ: []string{"HOME=" + t.TempDir()}}
	for _, fn := range change {
		fn(&o)
	}
	srv := server.New(o)
	ended := make(chan error, 1)
	go func() { ended <- srv.Serve(l) }()
	t.Cleanup(func() {
		srv.Stop()
		if err := <-ended; err != nil {
			t.Error(err)
		}
	})
	return s
}

func (s *station) connect(caps ...string) *proto.Conn {
	s.t.Helper()
	conn, err := s.dial(caps...)
	if err != nil {
		s.t.Fatal(err)
	}
	return conn
}

func (s *station) dial(caps ...string) (*proto.Conn, error) {
	rw, err := proto.Dial(s.addr)
	if err != nil {
		return nil, err
	}
	s.lines.Add(1)
	s.dials.Add(1)
	conn, err := proto.ClientHandshake(newLine(rw, s), proto.Hello{Version: proto.Version, MinVersion: proto.MinVersion, Capabilities: caps, Program: "test"})
	return conn, err
}

func (s *station) at(root string) transfer.Place {
	return transfer.Place{Machine: s.name, Name: s.name, At: api.FilesAt{Root: root},
		Open: func(context.Context) (transfer.Side, error) {
			conn, err := s.dial(proto.CapTransfer, proto.CapFileSums, proto.CapFilesReadable)
			if err != nil {
				return nil, err
			}
			return transfer.Over(conn)
		}}
}

// line delays what goes through it, in both directions, without making less fit into it.
type line struct {
	rw       io.ReadWriteCloser
	s        *station
	out, in  chan late
	rest     []byte
	closed   chan struct{}
	closing  atomic.Bool
	sent     int64
	breaksAt int64
}

type late struct {
	data []byte
	due  time.Time
}

func newLine(rw io.ReadWriteCloser, s *station) *line {
	l := &line{rw: rw, s: s, out: make(chan late, 4096), in: make(chan late, 4096), closed: make(chan struct{}), breaksAt: s.cut.Swap(0)}
	go func() {
		for {
			select {
			case p := <-l.out:
				if l.wait(p); l.breaks(len(p.data)) {
					return
				}
				if _, err := rw.Write(p.data); err != nil {
					return
				}
			case <-l.closed:
				return
			}
		}
	}()
	go func() {
		defer close(l.in)
		for {
			buf := make([]byte, 64<<10)
			n, err := rw.Read(buf)
			if err != nil {
				return
			}
			select {
			case l.in <- late{buf[:n], time.Now().Add(s.delay)}:
			case <-l.closed:
				return
			}
		}
	}()
	return l
}

func (l *line) breaks(n int) bool {
	l.sent += int64(n)
	if l.breaksAt == 0 || l.sent < l.breaksAt {
		return false
	}
	_ = l.Close()
	return true
}

func (l *line) wait(p late) {
	if d := time.Until(p.due); d > 0 {
		select {
		case <-time.After(d):
		case <-l.closed:
		}
	}
}

func (l *line) Write(p []byte) (int, error) {
	select {
	case l.out <- late{slices.Clone(p), time.Now().Add(l.s.delay)}:
		return len(p), nil
	case <-l.closed:
		return 0, io.ErrClosedPipe
	}
}

func (l *line) Read(p []byte) (int, error) {
	if len(l.rest) == 0 {
		next, ok := <-l.in
		if !ok {
			return 0, io.EOF
		}
		l.wait(next)
		l.rest = next.data
	}
	n := copy(p, l.rest)
	l.rest = l.rest[n:]
	return n, nil
}

func (l *line) Close() error {
	if !l.closing.CompareAndSwap(false, true) {
		return nil
	}
	close(l.closed)
	l.s.lines.Add(-1)
	return l.rw.Close()
}

// echoes starts programs that write back what is typed.
type echoes struct{}

type echo struct {
	pty.Terminal // nil: nothing else is asked of it
	typed        chan []byte
	gone         chan struct{}
	over         atomic.Bool
}

func (echoes) Start(pty.Options) (pty.Terminal, error) {
	return &echo{typed: make(chan []byte, 100), gone: make(chan struct{})}, nil
}

func (e *echo) Write(p []byte) (int, error) { e.typed <- slices.Clone(p); return len(p), nil }

func (e *echo) Read(p []byte) (int, error) {
	select {
	case b := <-e.typed:
		return copy(p, b), nil
	case <-e.gone:
		return 0, io.EOF
	}
}

func (e *echo) Kill() error {
	if e.over.CompareAndSwap(false, true) {
		close(e.gone)
	}
	return nil
}

func (e *echo) Wait() (pty.Result, error)              { <-e.gone; return pty.Result{}, nil }
func (e *echo) Resize(pty.Size) error                  { return nil }
func (e *echo) Foreground() (pty.Process, error)       { return pty.Process{}, pty.ErrNoForeground }
func (e *echo) ForegroundJob() ([]pty.Process, error)  { return nil, pty.ErrNoForeground }
func (e *echo) Place(pty.ProcessID) (pty.Place, error) { return pty.Gone, nil }
func (e *echo) Others() ([]pty.Process, error)         { return nil, nil }
func (e *echo) Dir() string                            { return "" }

func newTransfers(t *testing.T, all ...*station) *transfer.Manager {
	m := transfer.New()
	t.Cleanup(func() {
		m.Close()
		for _, s := range all {
			if n := s.lines.Load(); n != 0 {
				t.Errorf("%d connections to %s are left", n, s.name)
			}
		}
	})
	return m
}

// await waits until the job is over or asks something, only by what Wake tells.
func await(t *testing.T, m *transfer.Manager, id int) transfer.Job {
	t.Helper()
	limit := time.After(deadline)
	for {
		all := m.Jobs()
		if i := slices.IndexFunc(all, func(j transfer.Job) bool { return j.ID == id }); all[i].State.Over() || all[i].State == transfer.Asking {
			return all[i]
		}
		select {
		case <-m.Wake():
		case <-limit:
			t.Fatalf("the transfer does not end: %+v", all)
		}
	}
}

// snapshot describes everything below dir: kind, content, time and the right to run it.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		info, err := os.Lstat(p) // the listing of Windows is late with the time of a folder
		if err != nil {
			return err
		}
		said := fmt.Sprint(d.Type(), info.ModTime().UnixMicro())
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			said = "link " + target
		case !d.IsDir():
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			said += fmt.Sprint(info.Mode()&0o100, len(b), rapid(b))
		}
		rel, err := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = said
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func rapid(b []byte) (sum uint64) {
	for _, c := range b {
		sum = sum*1099511628211 ^ uint64(c)
	}
	return sum
}

func same(t *testing.T, what string, got, want map[string]string) {
	t.Helper()
	for p, w := range want {
		if got[p] != w {
			t.Errorf("%s: %s is %q, want %q", what, p, got[p], w)
		}
	}
	for p := range got {
		if want[p] == "" {
			t.Errorf("%s: %s should not be there", what, p)
		}
	}
}

func fill(t *testing.T, path string, size int, seed uint64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, size)
	r := rand.NewChaCha8([32]byte{byte(seed), byte(seed >> 8), 1})
	_, _ = r.Read(b)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func finished(t *testing.T, j transfer.Job) {
	t.Helper()
	if j.State != transfer.Done || j.Trouble != 0 || j.EntriesDone != j.Entries || j.BytesDone != j.Bytes {
		t.Fatalf("%+v", j)
	}
}

func TestTransferTree(t *testing.T) {
	a, b := newStation(t, 20*time.Millisecond), newStation(t, 20*time.Millisecond)
	from, to := t.TempDir(), t.TempDir()
	tree := filepath.Join(from, "tree")
	fill(t, filepath.Join(tree, "deep", "er", "ünï cöde.txt"), 100, 1)
	fill(t, filepath.Join(tree, "empty file"), 0, 1)
	fill(t, filepath.Join(tree, "large"), 3<<20+17, 2)
	fill(t, filepath.Join(tree, "run.sh"), 9, 3)
	if err := errors.Join(os.Chmod(filepath.Join(tree, "run.sh"), 0o755), os.MkdirAll(filepath.Join(tree, "none", "at all"), 0o755),
		os.WriteFile(filepath.Join(tree, "zeros"), make([]byte, 700<<10), 0o644)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("deep/er", filepath.Join(tree, "link")); err == nil {
		_ = os.Symlink("/nowhere/at/all", filepath.Join(tree, "deep", "broken link"))
	}
	old := time.Unix(1_600_000_000, 123_456_000)
	for _, p := range []string{"run.sh", "large", "deep/er", "none/at all", "deep", "none", "."} { // folders last
		if err := os.Chtimes(filepath.Join(tree, filepath.FromSlash(p)), old, old); err != nil {
			t.Fatal(err)
		}
	}
	m := newTransfers(t, a, b)
	want := snapshot(t, from)
	finished(t, await(t, m, m.Start(transfer.Order{From: a.at(from), To: b.at(to), Paths: []string{"tree", "tree/large"}})))
	same(t, "another machine", snapshot(t, to), want)

	// The same machine, into the folder itself.
	id := m.Start(transfer.Order{From: a.at(from), To: a.at(from), Paths: []string{"tree"}})
	if j := await(t, m, id); j.State != transfer.Asking || len(j.Taken) != 1 || j.Taken[0] != (transfer.Taken{Name: "tree", Kind: api.FileKindDir}) {
		t.Fatalf("%+v", j)
	}
	testutil.WaitFor(t, deadline, "no connection while nothing goes on", func() bool { return a.lines.Load() == 0 })
	m.Answer(id, transfer.KeepBoth)
	finished(t, await(t, m, id))
	same(t, "beside itself", snapshot(t, filepath.Join(from, "tree 2")), snapshot(t, tree))

	finished(t, await(t, m, m.Start(transfer.Order{From: a.at(from), To: a.at(tree), Paths: []string{"tree 2"}})))
	inner := m.Start(transfer.Order{From: a.at(from), To: a.at(filepath.Join(tree, "none")), Paths: []string{"tree"}})
	finished(t, await(t, m, inner))
	if _, err := os.Stat(filepath.Join(tree, "none", "tree", "none", "tree")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a folder in itself has no end: %v", err)
	}
}

func TestTransferAnswers(t *testing.T) {
	a, b := newStation(t, 0), newStation(t, 0)
	for _, c := range []struct {
		choice transfer.Choice
		want   map[string]string
	}{
		{transfer.KeepBoth, map[string]string{"f.txt": "old", "f 2.txt": "new", "d/same": "old", "d/other": "old", "d 2/same": "new", "free": "new"}},
		{transfer.Replace, map[string]string{"f.txt": "new", "d/same": "new", "d/other": "old", "free": "new"}},
		{transfer.Skip, map[string]string{"f.txt": "old", "d/same": "old", "d/other": "old", "free": "new"}},
	} {
		from, to := t.TempDir(), t.TempDir()
		write := func(dir, text string, names ...string) {
			for _, n := range names {
				p := filepath.Join(dir, filepath.FromSlash(n))
				if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o644)); err != nil {
					t.Fatal(err)
				}
			}
		}
		write(from, "new", "f.txt", "d/same", "free")
		write(to, "old", "f.txt", "d/same", "d/other")
		m := newTransfers(t, a, b)
		id := m.Start(transfer.Order{From: a.at(from), To: b.at(to), Paths: []string{"f.txt", "d", "free"}})
		if j := await(t, m, id); j.State != transfer.Asking || len(j.Taken) != 2 {
			t.Fatalf("%+v", j)
		}
		m.Answer(id, c.choice)
		finished(t, await(t, m, id))
		got := map[string]string{}
		for p := range snapshot(t, to) {
			if text, err := os.ReadFile(filepath.Join(to, filepath.FromSlash(p))); err == nil {
				got[p] = string(text)
			}
		}
		same(t, fmt.Sprint("choice ", c.choice), got, c.want)
	}
}

// One round trip after the other for each file would take more than eight minutes on this line.
func TestTransferManySmallFiles(t *testing.T) {
	a, b := newStation(t, 25*time.Millisecond), newStation(t, 25*time.Millisecond)
	from, to := t.TempDir(), t.TempDir()
	const count = 5000
	for i := range count {
		fill(t, filepath.Join(from, "many", fmt.Sprint(i%50), fmt.Sprintf("%d.txt", i)), 1+i%3000, uint64(i))
	}
	m := newTransfers(t, a, b)
	start := time.Now()
	j := await(t, m, m.Start(transfer.Order{From: a.at(from), To: b.at(to), Paths: []string{"many"}}))
	took := time.Since(start)
	finished(t, j)
	if j.Entries != count+51 {
		t.Errorf("%d entries", j.Entries)
	}
	same(t, "many files", snapshot(t, to), snapshot(t, from))
	if t.Logf("%d files in %v", count, took); took > time.Minute {
		t.Errorf("%d files took %v", count, took)
	}
}

// wholeFiles waits until no file in dir is on its way, and returns the others, which all have to be of this size.
func wholeFiles(t *testing.T, dir string, size int64) (there []os.FileInfo) {
	t.Helper()
	testutil.WaitFor(t, deadline, "nothing half", func() bool {
		there = nil
		found, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range found {
			info, err := d.Info()
			if err != nil || strings.HasPrefix(d.Name(), ".") {
				return false
			}
			if info.Size() != size {
				t.Fatalf("%s has %d bytes", d.Name(), info.Size())
			}
			there = append(there, info)
		}
		return true
	})
	return there
}

func TestTransferGoesOnAfterALoss(t *testing.T) {
	a, b := newStation(t, 5*time.Millisecond), newStation(t, 5*time.Millisecond)
	from, to := t.TempDir(), t.TempDir()
	for i := range 300 {
		fill(t, filepath.Join(from, "d", fmt.Sprintf("%03d", i)), 20_000, uint64(i))
	}
	fill(t, filepath.Join(from, "d", "z large"), 12<<20, 9)
	want := snapshot(t, from)
	m := newTransfers(t, a, b)
	b.cut.Store(11 << 20) // all small files, base64, and a part of the large one
	id := m.Start(transfer.Order{From: a.at(from), To: b.at(to), Paths: []string{"d"}})
	j := await(t, m, id)
	var why *transfer.Error
	if j.State != transfer.Failed || !errors.Is(j.Err, transfer.ErrLost) || !errors.As(j.Err, &why) || why.Machine != b.name {
		t.Fatalf("%+v", j)
	}
	there := wholeFiles(t, filepath.Join(to, "d"), 20_000)
	if len(there) == 0 {
		t.Fatal("nothing was copied before the loss")
	}
	m.Retry(id)
	finished(t, await(t, m, id))
	same(t, "after the second try", snapshot(t, to), want)
	for _, before := range there {
		if now, err := os.Stat(filepath.Join(to, "d", before.Name())); err != nil || !os.SameFile(before, now) {
			t.Errorf("%s was copied again", before.Name())
		}
	}
}

func TestTransferStopped(t *testing.T) {
	a, b := newStation(t, 5*time.Millisecond), newStation(t, 5*time.Millisecond)
	from, to := t.TempDir(), t.TempDir()
	fill(t, filepath.Join(from, "large"), 12<<20, 9)
	m := newTransfers(t, a, b)
	id := m.Start(transfer.Order{From: a.at(from), To: b.at(to), Paths: []string{"large"}})
	testutil.WaitFor(t, deadline, "the first bytes", func() bool { return m.Jobs()[0].BytesDone > 0 })
	m.Stop(id)
	if j := await(t, m, id); j.State != transfer.Stopped && j.State != transfer.Done {
		t.Errorf("%+v", j)
	}
	wholeFiles(t, to, 12<<20)
	m.Retry(id)
	finished(t, await(t, m, id))
	same(t, "after the second try", snapshot(t, to), snapshot(t, from))
}

// More than 32 bits can count, as a file with holes, which only Linux is sure to read and write without a real disk full.
func TestTransferLargeFile(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("holes may take real space here")
	}
	a, b := newStation(t, 0), newStation(t, 0)
	from, to := t.TempDir(), t.TempDir()
	const size = 4<<30 + 3<<20 + 5
	f, err := os.Create(filepath.Join(from, "disk.img"))
	if err != nil {
		t.Fatal(err)
	}
	marks := map[int64]string{0: "start", 4<<30 - 2: "over the edge", size - 3: "end"}
	for at, text := range marks {
		if _, err := f.WriteAt([]byte(text), at); err != nil {
			t.Skip(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	m := newTransfers(t, a, b)
	start := time.Now()
	finished(t, await(t, m, m.Start(transfer.Order{From: a.at(from), To: b.at(to), Paths: []string{"disk.img"}})))
	t.Logf("took %v", time.Since(start))
	if f, err = os.Open(filepath.Join(to, "disk.img")); err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.Size() != size {
		t.Fatalf("%v %v", info, err)
	}
	for at, text := range marks {
		got := make([]byte, len(text))
		if _, err := f.ReadAt(got, at); err != nil || string(got) != text {
			t.Errorf("at %d: %q %v", at, got, err)
		}
	}
}

// press types a key for the time that it is to stand on the screen, and returns how long that took.
func press(t *testing.T, c *client.Client, keys int) time.Duration {
	t.Helper()
	start, limit := time.Now(), time.After(deadline)
	c.Send(api.MethodPaneInput, api.PaneInput{Pane: c.Focused(), Data: []byte("x")})
	for {
		if err := c.Sync(); err != nil {
			t.Fatal(err)
		}
		seen := 0
		for _, cell := range c.Screen(c.Focused()).Cells {
			seen += strings.Count(cell.Text, "x")
		}
		if seen == keys {
			return time.Since(start)
		}
		select {
		case <-c.Wake():
		case <-limit:
			t.Fatal("no echo")
		}
	}
}

// Keys and their echo do not wait for a transfer of the same machine.
func TestKeysDuringATransfer(t *testing.T) {
	a := newStation(t, 0)
	from, to := t.TempDir(), t.TempDir()
	fill(t, filepath.Join(from, "large"), 96<<20, 1)
	c, err := client.Attach(a.connect(clientCapabilities...), api.Size{Cols: 200, Rows: 50}, from)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	testutil.WaitFor(t, deadline, "a pane", func() bool { return c.Sync() == nil && c.Focused() != "" && c.Screen(c.Focused()) != nil })
	median := func(all []time.Duration) time.Duration { slices.Sort(all); return all[len(all)/2] }
	var before, during []time.Duration
	for range 20 {
		before = append(before, press(t, c, len(before)+1))
	}
	m := newTransfers(t)
	id := m.Start(transfer.Order{From: a.at(from), To: a.at(to), Paths: []string{"large"}})
	testutil.WaitFor(t, deadline, "the first bytes", func() bool { return m.Jobs()[0].BytesDone > 0 })
	for m.Jobs()[0].State == transfer.Copying && len(during) < 5000 {
		during = append(during, press(t, c, len(before)+len(during)+1))
	}
	finished(t, await(t, m, id))
	if len(during) < 10 {
		t.Skipf("the transfer was over after %d keys", len(during))
	}
	n := len(during)
	middle, alone := median(during), median(before)
	t.Logf("a key takes %v alone and %v during a transfer, at most %v, %d keys", alone, middle, during[n-1], n)
	if middle > alone+50*time.Millisecond {
		t.Errorf("a key takes %v during a transfer, %v without", middle, alone)
	}
}
