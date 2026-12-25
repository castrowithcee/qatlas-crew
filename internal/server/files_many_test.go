package server

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestFilesMoveMany(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"a.txt": "a", "b.txt": "b", "d/in": "in", "to/b.txt": "old", "to/d/old": "old",
	} {
		put(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}
	c := startServer(t, newFake()).connect()
	move := api.FilesMove{
		FilesAt: api.FilesAt{Root: dir}, Into: "to",
		Paths: []string{"a.txt", "gone", "b.txt", "d/in", "d", "to", ""},
	}
	out := askMove(c, move)
	wantEntries(t, out.Entries,
		"a.txt moved to/a.txt", "gone failed", "b.txt exists", "d/in exists", "d exists", "to failed", " failed")
	for name, want := range map[string]string{"to/a.txt": "a", "b.txt": "b", "to/b.txt": "old", "d/in": "in", "to/d/old": "old"} {
		wantText(t, dir, name, want)
	}

	move.Paths, move.Replace = []string{"b.txt", "d/in", "d"}, true
	out = askMove(c, move)
	wantEntries(t, out.Entries, "b.txt moved to/b.txt", "d/in moved to/d/in", "d moved to/d")
	wantText(t, dir, "to/b.txt", "b")
	wantText(t, dir, "to/d/in", "in")
	if _, err := os.Stat(filepath.Join(dir, "to", "d", "old")); !os.IsNotExist(err) {
		t.Error("the folders were mixed", err)
	}
	if left, _ := os.ReadDir(filepath.Join(dir, "to")); len(left) != 3 {
		t.Error(left)
	}

	// A folder into itself, an entry where it is already, one that would replace the folder that holds it, and
	// two of one name into one folder.
	put(t, filepath.Join(dir, "to", "d", "d"), "deep")
	put(t, filepath.Join(dir, "x", "same"), "x")
	put(t, filepath.Join(dir, "y", "same"), "y")
	move.Into, move.Paths = "to/d", []string{"to"}
	out = askMove(c, move)
	wantEntries(t, out.Entries, "to failed")
	move.Into, move.Paths = "to", []string{"to/a.txt", "to/d/d"}
	out = askMove(c, move)
	wantEntries(t, out.Entries, "to/a.txt moved to/a.txt", "to/d/d failed")
	move.Into, move.Paths = "", []string{"x/same", "y/same"}
	out = askMove(c, move)
	wantEntries(t, out.Entries, "x/same moved same", "y/same failed")
	wantText(t, dir, "same", "x")
	wantText(t, dir, "y/same", "y")
	wantText(t, dir, "to/d/d", "deep")

	c.wantCode(api.CodeInvalid, api.MethodFilesMove, api.FilesMove{FilesAt: api.FilesAt{Root: dir}, Into: "same"})
	c.wantCode(api.CodeNotFound, api.MethodFilesMove, api.FilesMove{FilesAt: api.FilesAt{Root: dir}, Into: "none"})
}

func TestFilesRemoveMany(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a", "b", "d/in", "e/in", "f/g/in"} {
		put(t, filepath.Join(dir, filepath.FromSlash(name)), name)
	}
	c := startServer(t, newFake()).connect()
	remove := api.FilesRemoveMany{FilesAt: api.FilesAt{Root: dir}, Paths: []string{"a", "gone", "d", "f", "f/g/in", "f/g"}}
	out := askRemove(c, remove)
	wantRemoved(t, out.Entries,
		"a removed", "gone failed", "d not_empty", "f removed", "f/g/in removed", "f/g removed")
	remove.Paths, remove.All = []string{"d/in", "d", "../x", "", "b"}, true
	out = askRemove(c, remove)
	wantRemoved(t, out.Entries, "d/in removed", "d removed", "../x failed", " failed", "b removed")
	if left, _ := os.ReadDir(dir); len(left) != 1 { // e
		t.Error(left)
	}
}

// A new answer each time: decoding into an old one keeps what the new one omits.
func askMove(c *testClient, p api.FilesMove) (out api.FilesMoved) {
	c.must(api.MethodFilesMove, p, &out)
	return out
}

func askRemove(c *testClient, p api.FilesRemoveMany) (out api.FilesRemoved) {
	c.must(api.MethodFilesRemoveMany, p, &out)
	return out
}

func wantEntries(t *testing.T, got []api.EntryMoved, want ...string) {
	t.Helper()
	var lines []string
	for _, e := range got {
		line := e.Path + " " + e.Status
		if e.To != "" {
			line += " " + e.To
		}
		if (e.Status == api.FileFailed) != (e.Reason != "") {
			t.Errorf("reason of %+v", e)
		}
		lines = append(lines, line)
	}
	wantLines(t, lines, want)
}

func wantRemoved(t *testing.T, got []api.EntryRemoved, want ...string) {
	t.Helper()
	var lines []string
	for _, e := range got {
		if (e.Status == api.FileFailed) != (e.Reason != "") {
			t.Errorf("reason of %+v", e)
		}
		lines = append(lines, e.Path+" "+e.Status)
	}
	wantLines(t, lines, want)
}

func wantLines(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func wantText(t *testing.T, dir, name, want string) {
	t.Helper()
	if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))); err != nil || string(b) != want {
		t.Errorf("%s: %q %v", name, b, err)
	}
}
