package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/client/remotefs"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// These read a folder of a server in this process as a file system, once of this machine and once of another one
// behind a line with a delay.
func eachMachine(t *testing.T, test func(t *testing.T, s *station)) {
	for name, delay := range map[string]time.Duration{"this machine": 0, "another machine": 3 * time.Millisecond} {
		t.Run(name, func(t *testing.T) { test(t, newStation(t, delay)) })
	}
}

// sides keeps the connections of a file system, so that a test can break one.
type sides struct {
	mu  sync.Mutex
	all []transfer.Side
}

func (s *sides) open(of remotefs.Open) remotefs.Open {
	return func(ctx context.Context) (transfer.Side, error) {
		side, err := of(ctx)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.all = append(s.all, side)
		return side, err
	}
}

func showFolder(t *testing.T, s *station, dir string) (*remotefs.FS, *sides) {
	t.Helper()
	made := &sides{}
	f := remotefs.New(dir, made.open(s.at(dir).Open))
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
		if n := s.lines.Load(); n != 0 {
			t.Errorf("%d connections are left", n)
		}
	})
	return f, made
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o644)); err != nil {
		t.Fatal(err)
	}
}

func contentIs(t *testing.T, f fs.FS, name, want string) {
	t.Helper()
	got, err := fs.ReadFile(f, name)
	if err != nil || string(got) != want {
		t.Errorf("%s: %.40q %v, want %.40q", name, got, err, want)
	}
}

func fails(t *testing.T, f fs.FS, name string, want error) {
	t.Helper()
	if got, err := fs.ReadFile(f, name); !errors.Is(err, want) {
		t.Errorf("open %s: %.40q %v, want %v", name, got, err, want)
	}
	if want == fs.ErrNotExist {
		if info, err := fs.Stat(f, name); !errors.Is(err, want) {
			t.Errorf("stat %s: %v %v, want %v", name, info, err, want)
		}
	}
}

func TestRemoteFSRead(t *testing.T) {
	eachMachine(t, func(t *testing.T, s *station) {
		dir := t.TempDir()
		fill(t, filepath.Join(dir, "deep", "er", "large"), 1<<20+333_333, 4)
		large, err := os.ReadFile(filepath.Join(dir, "deep", "er", "large"))
		if err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(dir, "ünï cöde.txt"), "text")
		put(t, filepath.Join(dir, "empty"), "")
		put(t, filepath.Join(dir, "zeros"), string(make([]byte, 5000)))
		f, _ := showFolder(t, s, dir)
		contentIs(t, f, "ünï cöde.txt", "text")
		contentIs(t, f, "empty", "")
		contentIs(t, f, "zeros", string(make([]byte, 5000)))
		contentIs(t, f, "deep/er/large", string(large))

		file, err := f.Open("deep/er/large")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if _, err := file.(io.Seeker).Seek(700_000, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		middle := make([]byte, 400_000)
		if _, err := io.ReadFull(file, middle); err != nil || !bytes.Equal(middle, large[700_000:1_100_000]) {
			t.Errorf("from the middle: %v", err)
		}
		if _, err := file.(io.Seeker).Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		if err := iotest.TestReader(file, large); err != nil {
			t.Error(err)
		}

		for _, name := range []string{".", "deep", "deep/er"} {
			if info, err := fs.Stat(f, name); err != nil || !info.IsDir() {
				t.Errorf("%s: %v %v", name, info, err)
			}
		}
		if _, err := fs.ReadFile(f, "deep"); err == nil {
			t.Error("a folder was read")
		}
		fails(t, f, "none", fs.ErrNotExist)
		fails(t, f, "deep/none/x", fs.ErrNotExist)
		fails(t, f, "empty/x", fs.ErrNotExist)
		fails(t, f, "../x", fs.ErrInvalid)
		fails(t, f, "deep/../empty", fs.ErrInvalid)
		fails(t, f, "/etc/hosts", fs.ErrInvalid)
	})
}

func TestRemoteFSStatBatch(t *testing.T) {
	eachMachine(t, func(t *testing.T, s *station) {
		dir := t.TempDir()
		put(t, filepath.Join(dir, "a"), "1")
		put(t, filepath.Join(dir, "d", "b"), "22")
		for i := range 3 {
			put(t, filepath.Join(dir, "folder", string(rune('a'+i))), "")
		}
		names := []string{"a", "folder", "none", "../out", "d/b", "."}
		if os.Symlink(filepath.Join("d", "b"), filepath.Join(dir, "link")) == nil {
			names = append(names, "link")
		}
		f, _ := showFolder(t, s, dir)
		infos, err := f.StatBatch(context.Background(), names)
		if err != nil || len(infos) != len(names) {
			t.Fatal(infos, err)
		}
		for i, name := range names {
			want, err := fs.Stat(f, name)
			got := infos[i]
			switch {
			case name == ".":
				if got != nil {
					t.Errorf("%s: %v", name, got)
				}
			case err != nil:
				if got != nil {
					t.Errorf("%s: %v, but Stat says %v", name, got, err)
				}
			case got == nil || got.Size() != want.Size() || !got.ModTime().Equal(want.ModTime()) || got.IsDir() != want.IsDir():
				t.Errorf("%s: %v, want %v", name, got, want)
			}
		}
	})
}

func TestRemoteFSLinks(t *testing.T) {
	eachMachine(t, func(t *testing.T, s *station) {
		all := t.TempDir()
		dir := filepath.Join(all, "shown")
		put(t, filepath.Join(all, "secret"), "secret")
		put(t, filepath.Join(all, "outside", "secret"), "secret")
		put(t, filepath.Join(dir, "file"), "inside")
		put(t, filepath.Join(dir, "a", "b", "c", "deep"), "deep")
		links := map[string]string{
			"near": "file", "chain": "near", "a/up": "../file", "folder": "a/b", "through": "folder/c/deep",
			"a/b/c/back": "../../../file",
			// What leaves the folder, in the last name and on the way.
			"out": "../secret", "abs": filepath.Join(all, "secret"), "absInside": filepath.Join(dir, "file"),
			"way": "../outside", "absWay": filepath.Join(all, "outside"), "chainOut": "out", "a/upOut": "../../secret",
			"sneak": "folder/../../../secret", "loop": "loop", "ping": "pong", "pong": "ping",
		}
		for name, target := range links {
			if err := os.Symlink(filepath.FromSlash(target), filepath.Join(dir, filepath.FromSlash(name))); err != nil {
				t.Skip("no links here: ", err)
			}
		}
		f, _ := showFolder(t, s, dir)
		for name, want := range map[string]string{
			"near": "inside", "chain": "inside", "a/up": "inside", "folder/c/deep": "deep", "through": "deep",
			"folder/c/back": "inside",
		} {
			contentIs(t, f, name, want)
		}
		for _, name := range []string{
			"out", "abs", "absInside", "way/secret", "absWay/secret", "chainOut", "a/upOut", "sneak", "loop", "ping",
		} {
			fails(t, f, name, fs.ErrNotExist)
			if got, err := f.StatBatch(context.Background(), []string{name}); err != nil || got[0] != nil {
				t.Errorf("batch %s: %v %v", name, got, err)
			}
		}
	})
}

func TestRemoteFSNoPermission(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("modes do not keep anybody out here")
	}
	eachMachine(t, func(t *testing.T, s *station) {
		dir := t.TempDir()
		put(t, filepath.Join(dir, "no"), "x")
		put(t, filepath.Join(dir, "shut", "x"), "x")
		for _, name := range []string{"no", "shut"} {
			p := filepath.Join(dir, name)
			if err := os.Chmod(p, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(p, 0o755) })
		}
		f, _ := showFolder(t, s, dir)
		fails(t, f, "no", fs.ErrPermission)
		fails(t, f, "shut/x", fs.ErrPermission)
	})
}

func TestRemoteFSChangeAndLoss(t *testing.T) {
	eachMachine(t, func(t *testing.T, s *station) {
		dir := t.TempDir()
		fill(t, filepath.Join(dir, "large"), 1<<20, 5)
		put(t, filepath.Join(dir, "a"), "1")
		f, made := showFolder(t, s, dir)

		file, err := f.Open("large")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if _, err := io.ReadFull(file, make([]byte, 100)); err != nil {
			t.Fatal(err)
		}
		fill(t, filepath.Join(dir, "large"), 1<<20+1, 6)
		if _, err := io.ReadAll(file); !errors.Is(err, remotefs.ErrChanged) {
			t.Errorf("a changed file: %v", err)
		}

		before := s.dials.Load()
		if err := made.all[0].Close(); err != nil {
			t.Fatal(err)
		}
		contentIs(t, f, "a", "1")
		if n := s.dials.Load() - before; n != 1 {
			t.Errorf("%d new connections", n)
		}

		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		fails(t, f, "a", fs.ErrClosed)
		if _, err := file.Read(make([]byte, 1)); !errors.Is(err, fs.ErrClosed) {
			t.Errorf("a file after Close: %v", err)
		}
	})
}

func TestRemoteFSUnreachableAndOutdated(t *testing.T) {
	eachMachine(t, func(t *testing.T, s *station) {
		for want, open := range map[error]remotefs.Open{
			remotefs.ErrLost: func(context.Context) (transfer.Side, error) { return nil, errors.New("no route") },
			remotefs.ErrOutdated: func(context.Context) (transfer.Side, error) {
				conn, err := s.dial(proto.CapHandover) // as with a server that cannot copy files
				if err != nil {
					return nil, err
				}
				return transfer.Over(conn)
			},
		} {
			f := remotefs.New(t.TempDir(), open)
			defer f.Close()
			fails(t, f, "a", want)
		}
		gone := filepath.Join(t.TempDir(), "gone")
		f, _ := showFolder(t, s, gone)
		fails(t, f, ".", fs.ErrNotExist)
		fails(t, f, "a", fs.ErrNotExist)
	})
}
