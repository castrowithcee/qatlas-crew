package server

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// A new answer each time: decoding into an old one keeps what the new one omits.
func askUndo(c *testClient, p api.FilesUndo) (out api.FilesUndone) {
	c.t.Helper()
	c.must(api.MethodFilesUndo, p, &out)
	return out
}

func wantUndone(t *testing.T, got api.FilesUndone, want ...api.EntryUndone) {
	t.Helper()
	if !slices.Equal(got.Entries, want) {
		t.Errorf("%+v, want %+v", got.Entries, want)
	}
}

func TestFilesUndo(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{"a": "a", "b": "b", "d/in": "in", "to/b": "old"} {
		put(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}
	c := startServer(t, newFake()).connect(proto.CapFilesUndo)
	if !c.conn.Agreed().Has(proto.CapFilesUndo) {
		t.Error("the server does not say that it can undo")
	}
	var renamed api.FileRenamed
	c.must(api.MethodFilesRename, api.FilesRename{FilesAt: api.FilesAt{Root: dir, Path: "d"}, Name: "e"}, &renamed)
	moved := askMove(c, api.FilesMove{FilesAt: api.FilesAt{Root: dir}, Paths: []string{"a", "b", "e", "gone"}, Into: "to", Replace: true})
	if renamed.Undo == "" || moved.Undo == "" || renamed.Undo == moved.Undo {
		t.Fatalf("%+v %+v", renamed, moved)
	}
	put(t, filepath.Join(dir, "a"), "new")

	wantUndone(t, askUndo(c, api.FilesUndo{Undo: renamed.Undo}), api.EntryUndone{
		Path: "e", Status: api.FileKept, Reason: "it is no longer there"})
	taken := api.EntryUndone{Path: "to/a", Status: api.FileKept, Reason: "its old place is taken"}
	got := askUndo(c, api.FilesUndo{Undo: moved.Undo})
	wantUndone(t, got, taken, api.EntryUndone{Path: "to/b", Status: api.FileUndone, To: "b", Replaced: true},
		api.EntryUndone{Path: "to/e", Status: api.FileUndone, To: "e"})
	if got.Root != dir {
		t.Error(got.Root)
	}
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: moved.Undo, Delete: true}), taken)
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: renamed.Undo}), api.EntryUndone{Path: "e", Status: api.FileUndone, To: "d"})
	c.wantCode(api.CodeNotFound, api.MethodFilesUndo, api.FilesUndo{Undo: renamed.Undo})
	for name, want := range map[string]string{"a": "new", "to/a": "a", "b": "b", "d/in": "in"} {
		wantText(t, dir, name, want)
	}

	// Nothing moved, so there is nothing to undo.
	if got := askMove(c, api.FilesMove{FilesAt: api.FilesAt{Root: dir}, Paths: []string{"to/a", "gone"}, Into: "to"}); got.Undo != "" {
		t.Errorf("%+v", got)
	}
}

func TestFilesUndoIsForTheConnectionThatDidIt(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a"), "a")
	s := startServer(t, newFake())
	one, two, old := s.connect(proto.CapFilesUndo), s.connect(proto.CapFilesUndo), s.connect()
	rename := func(c *testClient, from, to string) string {
		t.Helper()
		var out api.FileRenamed
		c.must(api.MethodFilesRename, api.FilesRename{FilesAt: api.FilesAt{Root: dir, Path: from}, Name: to}, &out)
		return out.Undo
	}
	first := rename(one, "a", "b")
	second := rename(two, "b", "c")
	two.wantCode(api.CodeNotFound, api.MethodFilesUndo, api.FilesUndo{Undo: first})
	one.wantCode(api.CodeNotFound, api.MethodFilesUndo, api.FilesUndo{Undo: second})
	wantText(t, dir, "c", "a")
	wantUndone(t, askUndo(one, api.FilesUndo{Undo: first}), api.EntryUndone{
		Path: "b", Status: api.FileKept, Reason: "it is no longer there"})
	wantText(t, dir, "c", "a")

	if got := rename(old, "c", "d"); got != "" {
		t.Errorf("a client that did not ask for it got %q", got)
	}
	last := rename(one, "d", "e")
	one.conn.Close()
	again := s.connect(proto.CapFilesUndo)
	for _, id := range []string{first, last} {
		again.wantCode(api.CodeNotFound, api.MethodFilesUndo, api.FilesUndo{Undo: id})
	}
	wantText(t, dir, "e", "a")
}

func TestFilesUndoOfANewFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Recycle Bin is that of the user")
	}
	home, dir := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	c := startServer(t, newFake()).connect(proto.CapFilesUndo)
	create := func(name string) string {
		t.Helper()
		var out api.FileCreated
		c.must(api.MethodFilesCreate, api.FilesCreate{FilesAt: api.FilesAt{Root: dir, Path: name}}, &out)
		return out.Undo
	}
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: create("new")}), api.EntryUndone{Path: "new", Status: api.FileUndone})

	bin := filepath.Join(home, ".local", "share", "Trash")
	if runtime.GOOS == "darwin" {
		bin = filepath.Join(home, ".Trash")
	}
	if err := os.Rename(bin, bin+"-away"); err != nil {
		t.Fatal(err)
	}
	put(t, bin, "no folder")
	id := create("new")
	got := askUndo(c, api.FilesUndo{Undo: id})
	if len(got.Entries) != 1 || got.Entries[0].Status != api.FileNoTrash || got.Entries[0].Reason == "" {
		t.Errorf("%+v", got)
	}
	wantText(t, dir, "new", "")
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: id, Delete: true}), api.EntryUndone{Path: "new", Status: api.FileUndone})
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Error(left)
	}
}

func TestFilesUndoForgetsTheOldest(t *testing.T) {
	var f fileUndo
	for i := range maxUndo + 1 {
		f.keep(undoable{id: string(rune('a' + i))})
	}
	if _, ok := f.take("a"); ok || len(f.kept) != maxUndo {
		t.Error("kept too many")
	}
	if _, ok := f.take("b"); !ok {
		t.Error("forgot too many")
	}
	if _, ok := f.take("b"); ok {
		t.Error("given away twice")
	}
}
