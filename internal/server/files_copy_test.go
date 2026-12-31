package server

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func (c *testClient) copies(p api.FilesCopy) (out api.FilesCopying) {
	c.t.Helper()
	c.must(api.MethodFilesCopy, p, &out)
	return out
}

func wantCopied(t *testing.T, got api.FileJob, want ...api.EntryCopied) {
	t.Helper()
	if got.Failed || got.LeftCount != 0 || !slices.Equal(got.Entries, want) {
		t.Errorf("%+v, want %+v", got, want)
	}
}

func TestFilesCopyAndUndo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	dir, other := t.TempDir(), t.TempDir()
	put(t, filepath.Join(dir, "a"), "new")
	put(t, filepath.Join(dir, "d", "b"), "b")
	put(t, filepath.Join(other, "to", "a"), "old")
	s := startServer(t, newFake())
	c := s.connect(proto.CapFilesUndo, proto.CapFilesCopy)
	if !c.conn.Agreed().Has(proto.CapFilesCopy) {
		t.Error("the server does not say that it can copy")
	}
	p := api.FilesCopy{FilesAt: api.FilesAt{Root: other, Path: "to"}, From: api.FilesAt{Root: dir}, Paths: []string{"a", "d", "d/b"}}
	first := c.copies(p)
	if first.Job != "" || !slices.Equal(first.Taken, []api.CopyTaken{{Name: "a", Kind: api.FileKindFile}}) {
		t.Fatalf("%+v", first)
	}
	if _, err := os.Stat(filepath.Join(other, "to", "d")); err == nil {
		t.Error("it began before the answer")
	}
	p.Taken, p.Names = api.CopyReplace, []string{"a"}
	job := c.copies(p).Job
	stranger := s.connect()
	stranger.wantCode(api.CodeNotFound, api.MethodFilesJobRead, api.FileJobRef{Job: job})
	stranger.wantCode(api.CodeNotFound, api.MethodFilesJobEnd, api.FileJobRef{Job: job})
	got := c.finished(job)
	wantCopied(t, got, api.EntryCopied{Status: api.FileCopied, Name: "a"}, api.EntryCopied{Status: api.FileCopied, Name: "d"},
		api.EntryCopied{Status: api.FileCopied})
	if got.Root != other || got.Files != 3 || got.TotalFiles != 3 || got.Bytes != 4 || got.Undo == "" {
		t.Errorf("%+v", got)
	}
	wantText(t, other, "to/a", "new")
	wantText(t, other, "to/d/b", "b")
	c.wantCode(api.CodeNotFound, api.MethodFilesJobRead, api.FileJobRef{Job: job})
	stranger.wantCode(api.CodeNotFound, api.MethodFilesUndo, api.FilesUndo{Undo: got.Undo})
	if runtime.GOOS == "windows" {
		return // the Recycle Bin is that of the user
	}
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: got.Undo}), api.EntryUndone{Path: "to/a", Status: api.FileUndone, Replaced: true},
		api.EntryUndone{Path: "to/d", Status: api.FileUndone})
	if left := entriesOf(t, filepath.Join(other, "to")); len(left) != 0 {
		t.Error(left)
	}
	wantText(t, dir, "d/b", "b")
}

func TestFilesCopyMoves(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "d", "b"), "b")
	put(t, filepath.Join(dir, "to", "x"), "x")
	c := startServer(t, newFake()).connect(proto.CapFilesUndo)
	p := api.FilesCopy{FilesAt: api.FilesAt{Root: dir, Path: "to"}, From: api.FilesAt{Root: dir}, Paths: []string{"d"}, Move: true}
	got := c.finished(c.copies(p).Job)
	wantCopied(t, got, api.EntryCopied{Status: api.FileMoved, Name: "d"})
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: got.Undo}), api.EntryUndone{Path: "to/d", Status: api.FileUndone, To: "d"})
	wantText(t, dir, "d/b", "b")
}

// Folders apart have the top of the disk in common, which is how the user interface names both then.
func TestFilesCopyMovesBelowTheTopOfTheDisk(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "from", "a"), "a")
	put(t, filepath.Join(dir, "to", "x"), "x")
	top := filepath.VolumeName(dir) + string(filepath.Separator)
	below := func(name string) string { return filepath.ToSlash(filepath.Join(dir, name)[len(top):]) }
	c := startServer(t, newFake()).connect(proto.CapFilesUndo)
	got := c.finished(c.copies(api.FilesCopy{FilesAt: api.FilesAt{Root: top, Path: below("to")}, From: api.FilesAt{Root: top},
		Paths: []string{below("from/a")}, Move: true}).Job)
	wantCopied(t, got, api.EntryCopied{Status: api.FileMoved, Name: "a"})
	wantText(t, dir, "to/a", "a")
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: got.Undo}),
		api.EntryUndone{Path: below("to/a"), Status: api.FileUndone, To: below("from/a")})
	wantText(t, dir, "from/a", "a")
}

func TestFilesCopyRefuses(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a"), "a")
	c := startServer(t, newFake()).connect()
	ok := api.FilesCopy{FilesAt: api.FilesAt{Root: dir}, From: api.FilesAt{Root: dir}, Paths: []string{"a"}}
	for _, change := range []func(*api.FilesCopy){
		func(p *api.FilesCopy) { p.Paths = nil },
		func(p *api.FilesCopy) { p.Paths = make([]string, api.MaxCopyEntries+1) },
		func(p *api.FilesCopy) { p.Taken = "all" },
		func(p *api.FilesCopy) { p.Path = ".." },
		func(p *api.FilesCopy) { p.Move, p.From.Root = true, t.TempDir() },
		func(p *api.FilesCopy) { p.From.Root = "relative" },
	} {
		p := ok
		change(&p)
		c.wantCode(api.CodeInvalid, api.MethodFilesCopy, p)
	}
	ok.Paths = []string{"../a", "gone"}
	got := c.finished(c.copies(ok).Job)
	if got.Undo != "" || got.LeftCount != 2 || got.Entries[0] != (api.EntryCopied{Status: api.FileFailed}) ||
		got.Left[0].Reason != "the path leaves the folder" || got.Left[1].Reason != "no such file or folder" {
		t.Errorf("%+v", got)
	}
}

// large makes the file d/big, which takes far longer to copy than a request.
func large(t *testing.T, dir string) (name string) {
	t.Helper()
	put(t, filepath.Join(dir, "d", "a"), "a")
	name = filepath.Join(dir, "d", "big")
	put(t, name, "")
	if err := os.Truncate(name, 2<<30); err != nil {
		t.Fatal(err)
	}
	return name
}

// noHalves checks that of the folder d at most the small file is there.
func noHalves(t *testing.T, dir string) {
	t.Helper()
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() != "a" {
			t.Errorf("%s is left", p)
		}
		return nil
	})
}

func TestFilesCopyStopsAndGoesOn(t *testing.T) {
	dir, to := t.TempDir(), t.TempDir()
	big := large(t, dir)
	c := startServer(t, newFake()).connect(proto.CapFilesUndo)
	p := api.FilesCopy{FilesAt: api.FilesAt{Root: to}, From: api.FilesAt{Root: dir}, Paths: []string{"d"}}
	job := c.copies(p).Job
	c.wantCode(api.CodeInvalid, api.MethodFilesJobAgain, api.FileJobRef{Job: job})
	c.must(api.MethodFilesJobEnd, api.FileJobRef{Job: job}, nil)
	got := c.finished(job)
	if !got.Failed || got.Reason != "Cancelled." {
		t.Fatalf("%+v", got)
	}
	noHalves(t, to)
	if err := os.Truncate(big, 3); err != nil {
		t.Fatal(err)
	}
	c.must(api.MethodFilesJobAgain, api.FileJobRef{Job: job}, nil)
	again := c.finished(job)
	wantCopied(t, again, api.EntryCopied{Status: api.FileCopied, Name: "d"})
	if again.Undo == "" || got.Undo != "" && again.Undo != got.Undo {
		t.Errorf("%+v after %+v", again, got)
	}
	wantText(t, to, "d/a", "a")
	wantText(t, to, "d/big", "\x00\x00\x00")
	c.wantCode(api.CodeNotFound, api.MethodFilesJobAgain, api.FileJobRef{Job: job})
}

func TestFilesCopyEndsWithTheConnection(t *testing.T) {
	dir, to := t.TempDir(), t.TempDir()
	large(t, dir)
	s := startServer(t, newFake())
	c := s.connect()
	c.copies(api.FilesCopy{FilesAt: api.FilesAt{Root: to}, From: api.FilesAt{Root: dir}, Paths: []string{"d"}})
	s.fileJobs.mu.Lock()
	job := s.fileJobs.jobs[0]
	s.fileJobs.mu.Unlock()
	_ = c.conn.Close()
	testutil.WaitFor(t, deadline, "the job to end", job.ended)
	if !job.state.Failed {
		t.Errorf("%+v", job.state)
	}
	noHalves(t, to)
	testutil.WaitFor(t, deadline, "the job to be forgotten", func() bool {
		s.fileJobs.mu.Lock()
		defer s.fileJobs.mu.Unlock()
		return len(s.fileJobs.jobs) == 0
	})
}

// The server follows no link that leads out of the root, and says so for a link on the way to either side.
func TestFilesCopyMovesOverALink(t *testing.T) {
	dir, real := t.TempDir(), t.TempDir()
	put(t, filepath.Join(dir, "here", "a"), "a")
	put(t, filepath.Join(real, "there", "b"), "b")
	if err := os.Symlink(real, filepath.Join(dir, "way")); err != nil {
		t.Skip(err) // Windows asks for a right
	}
	c := startServer(t, newFake()).connect(proto.CapFilesUndo)
	const why = "a link is in the way: open the folder at its real place"
	root := api.FilesAt{Root: dir}
	into := api.FilesCopy{FilesAt: api.FilesAt{Root: dir, Path: "way/there"}, From: root, Paths: []string{"here/a"}, Move: true}
	if err := c.call(api.MethodFilesCopy, into, nil); err == nil || !strings.Contains(err.Error(), why) {
		t.Errorf("says %v", err)
	}
	out := api.FilesCopy{FilesAt: api.FilesAt{Root: dir, Path: "here"}, From: root, Paths: []string{"way/there/b"}, Move: true}
	got := c.finished(c.copies(out).Job)
	if got.LeftCount != 1 || got.Left[0].Reason != why || got.Undo != "" || got.NoRights {
		t.Errorf("%+v", got)
	}
	wantText(t, dir, "here/a", "a")
	wantText(t, real, "there/b", "b")

	// Below the link both sides are reached.
	put(t, filepath.Join(real, "beside", "c"), "c")
	below := filepath.Join(dir, "way")
	in := api.FilesCopy{FilesAt: api.FilesAt{Root: below, Path: "beside"}, From: api.FilesAt{Root: below}, Paths: []string{"there/b"}, Move: true}
	wantCopied(t, c.finished(c.copies(in).Job), api.EntryCopied{Status: api.FileMoved, Name: "b"})
	wantText(t, real, "beside/b", "b")
}
