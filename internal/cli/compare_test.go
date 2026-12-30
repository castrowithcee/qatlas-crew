package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/treediff"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	differ "github.com/castrowithcee/qatlas-crew/internal/client/compare"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// These compare folders of servers in this process, on the same machine and on two, one behind a line with a delay.
func eachPair(t *testing.T, test func(t *testing.T, left, right *station)) {
	t.Run("same machine", func(t *testing.T) {
		s := newStation(t, 0)
		test(t, s, s)
	})
	t.Run("two machines", func(t *testing.T) { test(t, newStation(t, 0), newStation(t, 2*time.Millisecond)) })
}

func compared(t *testing.T, c *differ.Comparison) differ.Status {
	t.Helper()
	deadline := time.After(20 * time.Second)
	for {
		if s := c.Status(); s.State.Over() {
			c.Stop()
			return s
		}
		select {
		case <-c.Wake():
		case <-deadline:
			t.Fatal("the comparison does not end")
		}
	}
}

var everyState = []treediff.State{treediff.Same, treediff.Maybe, treediff.Different, treediff.OnlyLeft,
	treediff.OnlyRight, treediff.Unread}

func found(c *differ.Comparison) map[string]treediff.Entry {
	out := map[string]treediff.Entry{}
	entries, _ := c.Entries(1000, everyState...)
	for _, e := range entries {
		out[e.Path] = e
	}
	return out
}

// dated writes a file with a time that depends only on hour.
func dated(t *testing.T, name, content string, hour int) {
	t.Helper()
	put(t, name, content)
	at := time.Date(2030, 1, 2, hour, 4, 5, 123456789, time.UTC)
	if err := os.Chtimes(name, at, at); err != nil {
		t.Fatal(err)
	}
}

// spied counts what is read of the files of a machine.
type spied struct {
	spiedSide
	reads *atomic.Int32
}

type spiedSide interface {
	transfer.Side
	CanCompare() bool
	Folder(context.Context, api.FilesList) (api.FileList, error)
	Sum(context.Context, api.FilesSum) (api.FileSums, error)
	Readable(context.Context, api.FilesSum) (api.FileSums, error)
}

func (s spied) Read(ctx context.Context, p api.TransferRead) (api.TransferContents, error) {
	s.reads.Add(1)
	return s.spiedSide.Read(ctx, p)
}

func spy(p transfer.Place, reads *atomic.Int32) transfer.Place {
	open := p.Open
	p.Open = func(ctx context.Context) (transfer.Side, error) {
		side, err := open(ctx)
		if err != nil {
			return nil, err
		}
		return spied{side.(spiedSide), reads}, nil
	}
	return p
}

func twoTrees(t *testing.T) (a, b string) {
	t.Helper()
	a, b = t.TempDir(), t.TempDir()
	for _, f := range []struct {
		name, left, right string
		leftAt, rightAt   int
	}{
		{"same", "abc", "abc", 1, 1},
		{"sub/touched", "abc", "abc", 1, 2},
		{"sub/edited", "abc", "abd", 1, 2},
		{"longer", "abc", "abcd", 1, 1},
		{"sub/deep/left", "x", "", 1, 0},
		{"right", "", "x", 0, 1},
		{"kind", "x", "", 1, 0},
		{"kind/inner", "", "x", 0, 1},
	} {
		if f.leftAt > 0 {
			dated(t, filepath.Join(a, f.name), f.left, f.leftAt)
		}
		if f.rightAt > 0 {
			dated(t, filepath.Join(b, f.name), f.right, f.rightAt)
		}
	}
	return a, b
}

// linkApart makes a link on both sides that leads elsewhere on each, where the system allows that.
func linkApart(t *testing.T, a, b string) bool {
	t.Helper()
	if runtime.GOOS == "windows" {
		return false
	}
	if err := errors.Join(os.Symlink("same", filepath.Join(a, "to")), os.Symlink("longer", filepath.Join(b, "to"))); err != nil {
		t.Fatal(err)
	}
	return true
}

// bothContents reads the file name of both sides, "abc" on the left and "abd" on the right.
func bothContents(t *testing.T, c *differ.Comparison, name string) {
	t.Helper()
	for side, want := range []string{"abc", "abd"} {
		data, err := c.Content(context.Background(), side, name)
		if string(data) != want || err != nil {
			t.Errorf("side %d: %q %v", side, data, err)
		}
	}
}

func below(s *station, root, name string) transfer.Place {
	p := s.at(root)
	p.At.Path = name
	return p
}

func TestCompareFolders(t *testing.T) {
	eachPair(t, func(t *testing.T, left, right *station) {
		a, b := twoTrees(t)
		linked := linkApart(t, a, b)
		var reads atomic.Int32
		c := differ.Start(spy(left.at(a), &reads), spy(right.at(b), &reads))
		if s := compared(t, c); s.State != differ.Done || s.Err != nil {
			t.Fatalf("%+v", s)
		}
		got := found(c)
		want := map[string]treediff.State{
			"same": treediff.Same, "sub/touched": treediff.Same, "sub/edited": treediff.Different,
			"longer": treediff.Different, "sub/deep": treediff.OnlyLeft, "right": treediff.OnlyRight,
			"kind": treediff.Different,
		}
		if linked {
			want["to"] = treediff.Different
		}
		if len(got) != len(want) {
			t.Errorf("%d entries: %v", len(got), got)
		}
		counts := [6]int{}
		for name, state := range want {
			counts[state]++
			if got[name].State != state {
				t.Errorf("%s: state %d, want %d (%v)", name, got[name].State, state, got[name].Errs)
			}
		}
		if s := c.Status(); s.Counts != counts {
			t.Errorf("counts %v, want %v", s.Counts, counts)
		}
		if !got["sub/touched"].Checked || got["same"].Checked || got["sub/edited"].Why != treediff.ByContent {
			t.Errorf("by content: %+v %+v", got["sub/touched"], got["sub/edited"])
		}
		if n := reads.Load(); n != 0 {
			t.Errorf("%d reads of content", n)
		}
		bothContents(t, c, "sub/edited")
		if n := left.lines.Load() + right.lines.Load(); n != 0 {
			t.Errorf("%d connections are left", n)
		}
	})
}

func TestCompareSelectedFoldersAndFiles(t *testing.T) {
	eachPair(t, func(t *testing.T, left, right *station) {
		a, b := twoTrees(t)
		c := differ.Start(below(left, a, "sub"), below(right, b, "sub"))
		if s := compared(t, c); s.State != differ.Done || s.Counts[treediff.Different] != 1 || found(c)["edited"].Path == "" {
			t.Errorf("folders: %+v %v", s, found(c))
		}

		dated(t, filepath.Join(b, "other"), "abd", 2)
		c = differ.Start(below(left, a, "sub/touched"), below(right, b, "other"))
		s := compared(t, c)
		if got := found(c); s.State != differ.Done || len(got) != 1 || got["touched"].State != treediff.Different {
			t.Fatalf("files: %+v %v", s, got)
		}
		bothContents(t, c, "touched")

		put(t, filepath.Join(a, "big"), strings.Repeat("x", differ.MaxContent+1))
		c = differ.Start(below(left, a, "big"), below(right, b, "other"))
		compared(t, c)
		if _, err := c.Content(context.Background(), treediff.Left, "big"); !errors.Is(err, differ.ErrTooLarge) {
			t.Errorf("a large file: %v", err)
		}
	})
}

func TestCompareWhatIsNotThere(t *testing.T) {
	eachPair(t, func(t *testing.T, left, right *station) {
		a, b := twoTrees(t)
		folder := below(left, a, "sub")
		if s := compared(t, differ.Start(folder, below(right, b, "right"))); !errors.Is(s.Err, differ.ErrKinds) {
			t.Errorf("a folder and a file: %+v", s)
		}
		var failure *differ.Error
		s := compared(t, differ.Start(left.at(a), right.at(filepath.Join(b, "gone"))))
		if s.State != differ.Failed || !errors.As(s.Err, &failure) || failure.Side != treediff.Right {
			t.Errorf("no folder: %+v", s)
		}
		s = compared(t, differ.Start(below(left, a, "gone"), right.at(b)))
		if !errors.Is(s.Err, fsys.ErrNotExist) {
			t.Errorf("nothing there: %+v", s)
		}
	})
}

func TestCompareWhatCannotBeRead(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs an entry that the user may not read")
	}
	eachPair(t, func(t *testing.T, left, right *station) {
		a, b := t.TempDir(), t.TempDir()
		for hour, root := range []string{a, b} {
			dated(t, filepath.Join(root, "locked/in"), "x", 1)
			dated(t, filepath.Join(root, "secret"), "abc", hour+1)
		}
		for _, name := range []string{filepath.Join(a, "locked"), filepath.Join(b, "secret")} {
			if err := os.Chmod(name, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(name, 0o700) })
		}
		c := differ.Start(left.at(a), right.at(b))
		s := compared(t, c)
		got := found(c)
		if s.State != differ.Done || s.Counts[treediff.Unread] != 2 || s.Counts[treediff.Same] != 0 {
			t.Errorf("%+v %v", s, got)
		}
		for name, side := range map[string]int{"locked": treediff.Left, "secret": treediff.Right} {
			if got[name].Errs[side] == nil || got[name].Errs[1-side] != nil {
				t.Errorf("%s: %v", name, got[name].Errs)
			}
		}
	})
}

func TestCompareUnreadableFilesNeverCountAsSame(t *testing.T) {
	eachPair(t, func(t *testing.T, left, right *station) {
		a, b := t.TempDir(), t.TempDir()
		for _, root := range []string{a, b} {
			for _, name := range []string{"left", "right", "both", "sub/open"} {
				dated(t, filepath.Join(root, name), "abc", 1)
			}
		}
		for _, name := range []string{filepath.Join(a, "left"), filepath.Join(a, "both"),
			filepath.Join(b, "right"), filepath.Join(b, "both")} {
			testutil.DenyRead(t, name)
		}
		var reads atomic.Int32
		c := differ.Start(spy(left.at(a), &reads), spy(right.at(b), &reads))
		s := compared(t, c)
		got := found(c)
		if s.State != differ.Done || s.Counts[treediff.Unread] != 3 || s.Counts[treediff.Same] != 1 {
			t.Fatalf("%+v %v", s, got)
		}
		for name, sides := range map[string][2]bool{"left": {true, false}, "right": {false, true}, "both": {true, true}} {
			e := got[name]
			if e.State != treediff.Unread || (e.Errs[0] != nil) != sides[0] || (e.Errs[1] != nil) != sides[1] {
				t.Errorf("%s: state %d %v", name, e.State, e.Errs)
			}
		}
		if e := got["sub/open"]; e.State != treediff.Same || e.Checked || reads.Load() != 0 {
			t.Errorf("open: %+v, %d reads", e, reads.Load())
		}
	})
}

func manyFiles(t *testing.T) (a, b string) {
	t.Helper()
	a, b = t.TempDir(), t.TempDir()
	for i := range 300 {
		name := filepath.Join("sub", strings.Repeat("f", i%50+1)+string(rune('a'+i/50)))
		dated(t, filepath.Join(a, name), "abc", 1)
		dated(t, filepath.Join(b, name), "abc", 2)
	}
	return a, b
}

func TestCompareStopAndLostConnection(t *testing.T) {
	left, right := newStation(t, 0), newStation(t, 5*time.Millisecond)
	a, b := manyFiles(t)

	c := differ.Start(left.at(a), right.at(b))
	for c.Status().State < differ.Checking {
		<-c.Wake()
	}
	c.Stop()
	if s := c.Status(); s.State != differ.Stopped || s.Err != nil {
		t.Errorf("stopped: %+v", s)
	}
	if n := left.lines.Load() + right.lines.Load(); n != 0 {
		t.Errorf("%d connections are left", n)
	}

	for name, after := range map[string]int64{"while reading": 600, "while checking": 20_000} {
		right.cut.Store(after)
		s := compared(t, differ.Start(left.at(a), right.at(b)))
		var failure *differ.Error
		if s.State != differ.Failed || !errors.Is(s.Err, transfer.ErrLost) || !errors.As(s.Err, &failure) ||
			failure.Name != right.name {
			t.Errorf("%s: %+v", name, s)
		}
		if n := left.lines.Load() + right.lines.Load(); n != 0 {
			t.Errorf("%s: %d connections are left", name, n)
		}
	}
}

func TestCompareOutdatedServer(t *testing.T) {
	left, old := newStation(t, 0), newStation(t, 0)
	for name, caps := range map[string][]string{"no checksums": {proto.CapTransfer}, "no transfers": {proto.CapHandover},
		"no readability": {proto.CapTransfer, proto.CapFileSums}} {
		p := old.at(t.TempDir())
		p.Open = func(context.Context) (transfer.Side, error) {
			conn, err := old.dial(caps...)
			if err != nil {
				return nil, err
			}
			return transfer.Over(conn)
		}
		s := compared(t, differ.Start(left.at(t.TempDir()), p))
		var failure *differ.Error
		if !errors.Is(s.Err, differ.ErrOutdated) || !errors.As(s.Err, &failure) || failure.Name != old.name {
			t.Errorf("%s: %+v", name, s)
		}
	}
}

// The machine of a client without a server there is compared with the files of this process.
func TestCompareLocalWithServer(t *testing.T) {
	s := newStation(t, 0)
	a, b := twoTrees(t)
	local := transfer.Place{Machine: "here", At: api.FilesAt{Root: a},
		Open: func(context.Context) (transfer.Side, error) { return transfer.Local(), nil }}
	c := differ.Start(local, s.at(b))
	if got := compared(t, c); got.State != differ.Done || got.Counts[treediff.Different] != 3 {
		t.Errorf("%+v %v", got, found(c))
	}
}
