package server

import (
	"archive/zip"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-kit/archive"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// started starts a job and returns its id.
func (c *testClient) started(method string, params any) string {
	c.t.Helper()
	var out api.FileJobStarted
	c.must(method, params, &out)
	return out.Job
}

// finished reads a job until it has ended.
func (c *testClient) finished(job string) (out api.FileJob) {
	c.t.Helper()
	testutil.WaitFor(c.t, deadline, "the job to end", func() bool {
		out = api.FileJob{}
		c.must(api.MethodFilesJobRead, api.FileJobRef{Job: job}, &out)
		return out.Done
	})
	return out
}

func zipNames(t *testing.T, name string) (names []string) {
	t.Helper()
	r, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	return names
}

func TestFilesPackAndUnpack(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "in", "a.txt"), "a")
	put(t, filepath.Join(dir, "in", "d", "b.txt"), "b")
	put(t, filepath.Join(dir, "in", "all.zip"), "taken")
	c := startServer(t, newFake()).connect()
	at := api.FilesAt{Root: dir, Path: "in"}
	pack := api.FilesPack{FilesAt: at, Names: []string{"a.txt", "d"}, Name: "all.zip", Format: api.ArchiveZip}

	made := c.finished(c.started(api.MethodFilesPack, pack))
	if made.Failed || made.Root != dir || made.Path != "in/all 2.zip" {
		t.Fatalf("%+v", made)
	}
	if got := zipNames(t, filepath.Join(dir, "in", "all 2.zip")); !slices.Equal(got, []string{"a.txt", "d/", "d/b.txt"}) {
		t.Errorf("packed %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "in", "all.zip")); string(b) != "taken" {
		t.Error("the taken name was replaced")
	}

	pack.Name, pack.Format = "t", api.ArchiveTarGz
	made = c.finished(c.started(api.MethodFilesPack, pack))
	if made.Path != "in/t.tar.gz" {
		t.Fatalf("%+v", made)
	}
	put(t, filepath.Join(dir, "in", "t", "old"), "x")
	open := c.finished(c.started(api.MethodFilesUnpack, api.FilesAt{Root: dir, Path: "in/t.tar.gz"}))
	if open.Failed || open.Path != "in/t 2" {
		t.Fatalf("%+v", open)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "in", "t 2", "d", "b.txt")); err != nil || string(b) != "b" {
		t.Errorf("unpacked %q, %v", b, err)
	}
	for _, name := range entriesOf(t, filepath.Join(dir, "in")) {
		if filepath.Ext(name) == ".tmp" {
			t.Errorf("%s is left", name)
		}
	}
}

func TestFilesUnpackKeepsEntriesInside(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "bad.zip"))
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	link := &zip.FileHeader{Name: "out"}
	link.SetMode(fs.ModeSymlink | 0o777)
	for _, h := range []*zip.FileHeader{{Name: "../escape"}, {Name: "ok"}, link} {
		e, err := w.CreateHeader(h)
		if err == nil {
			_, err = io.WriteString(e, "..")
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	c := startServer(t, newFake()).connect()
	got := c.finished(c.started(api.MethodFilesUnpack, api.FilesAt{Root: dir, Path: "bad.zip"}))
	if got.Failed || got.LeftCount != 2 || len(got.Left) != 2 || got.Left[0].Reason == "" {
		t.Fatalf("%+v", got)
	}
	if names := entriesOf(t, dir); !slices.Equal(names, []string{"bad", "bad.zip"}) {
		t.Errorf("%q", names)
	}
}

func TestFilesPackRefuses(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	put(t, filepath.Join(dir, "a"), "a")
	put(t, filepath.Join(outside, "s"), "s")
	c := startServer(t, newFake()).connect()
	ok := api.FilesPack{FilesAt: api.FilesAt{Root: dir}, Names: []string{"a"}, Name: "x", Format: api.ArchiveZip}
	for _, change := range []func(*api.FilesPack){
		func(p *api.FilesPack) { p.Names = []string{"../a"} },
		func(p *api.FilesPack) { p.Names = []string{"."} },
		func(p *api.FilesPack) { p.Names = nil },
		func(p *api.FilesPack) { p.Name = "../x" },
		func(p *api.FilesPack) { p.Format = "tar" },
		func(p *api.FilesPack) { p.Path = ".." },
	} {
		p := ok
		change(&p)
		c.wantCode(api.CodeInvalid, api.MethodFilesPack, p)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(outside, filepath.Join(dir, "way")); err != nil {
			t.Fatal(err)
		}
		p := ok
		p.Path, p.Names = "way", []string{"s"}
		c.wantCode(api.CodeInvalid, api.MethodFilesPack, p)
		c.wantCode(api.CodeInvalid, api.MethodFilesUnpack, api.FilesAt{Root: dir, Path: "way/s"})
	}
	c.wantCode(api.CodeNotFound, api.MethodFilesUnpack, api.FilesAt{Root: dir, Path: "none.zip"})
	c.wantCode(api.CodeNotFound, api.MethodFilesJobRead, api.FileJobRef{Job: "9"})
	got := c.finished(c.started(api.MethodFilesUnpack, api.FilesAt{Root: dir, Path: "a"}))
	if !got.Failed || got.Reason != archive.ErrNoArchive.Error() {
		t.Errorf("%+v", got)
	}
}

// stuck is a target whose archive is written until the job is stopped, or fails as a full disk does.
type stuck struct {
	archive.Target
	full    bool
	writing chan struct{}
}

func (s stuck) Stage(ctx context.Context) (archive.Stage, error) {
	stage, err := s.Target.Stage(ctx)
	return stuckStage{Stage: stage, s: s}, err
}

type stuckStage struct {
	archive.Stage
	s stuck
}

func (s stuckStage) Create(ctx context.Context, name string, perm fs.FileMode, content io.Reader) error {
	if err := s.Stage.Create(ctx, name, perm, io.LimitReader(content, 4)); err != nil {
		return err
	}
	if s.s.full {
		return &fs.PathError{Op: "write", Path: name, Err: diskFull()}
	}
	s.s.writing <- struct{}{}
	<-ctx.Done()
	return ctx.Err()
}

// diskFull is what the system says about a full disk. The ENOSPC of Go on Windows is a number of its own.
func diskFull() error {
	if runtime.GOOS == "windows" {
		return syscall.Errno(112) // ERROR_DISK_FULL
	}
	return syscall.ENOSPC
}
