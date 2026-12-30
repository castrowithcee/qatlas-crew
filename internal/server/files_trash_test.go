package server

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// ownTrash gives the test a home of its own and returns the folder of its trash.
func ownTrash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the Recycle Bin is that of the user")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	return trashOf(home)
}

func trashOf(home string) string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, ".Trash")
	}
	return filepath.Join(home, ".local", "share", "Trash")
}

func askTrash(c *testClient, root string, paths ...string) (out api.FilesTrashed) {
	c.t.Helper()
	c.must(api.MethodFilesTrash, api.FilesTrash{FilesAt: api.FilesAt{Root: root}, Paths: paths}, &out)
	return out
}

// trashFrom lists what the trash has from below dir. The machine may have more on other disks.
func trashFrom(c *testClient, dir string) (out []api.TrashEntryAt) {
	c.t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		c.t.Fatal(err)
	}
	var all api.Trash
	c.must(api.MethodTrashList, api.TrashList{}, &all)
	for _, e := range all.Entries {
		if strings.HasPrefix(e.From, real+"/") {
			out = append(out, e.TrashEntryAt)
		}
	}
	return out
}

func TestFilesTrash(t *testing.T) {
	ownTrash(t)
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a"), "a")
	put(t, filepath.Join(dir, "d", "in"), "in")
	c := startServer(t, newFake()).connect(proto.CapFilesUndo, proto.CapFilesTrash)
	if !c.conn.Agreed().Has(proto.CapFilesTrash) {
		t.Error("the server does not say that it knows the trash")
	}
	got := askTrash(c, dir, "a", "d", "gone")
	want := []api.EntryTrashed{{Path: "a", Status: api.FileTrashed}, {Path: "d", Status: api.FileTrashed},
		{Path: "gone", Status: api.FileFailed, Reason: "it is no longer there"}}
	for i, e := range got.Entries {
		if e != want[i] {
			t.Errorf("%+v, want %+v", e, want[i])
		}
	}
	if got.Root != dir || got.Undo == "" {
		t.Errorf("%+v", got)
	}
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: got.Undo}), api.EntryUndone{Path: "a", Status: api.FileUndone, To: "a"},
		api.EntryUndone{Path: "d", Status: api.FileUndone, To: "d"})
	wantText(t, dir, "d/in", "in")

	// Agents and older clients still delete for good.
	c.must(api.MethodFilesRemove, api.FilesRemove{FilesAt: api.FilesAt{Root: dir, Path: "a"}}, nil)
	if left := trashFrom(c, dir); len(left) != 0 {
		t.Errorf("%+v", left)
	}
}

func TestTrashRestoreAndErase(t *testing.T) {
	ownTrash(t)
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a"), "a")
	put(t, filepath.Join(dir, "d", "in"), "in")
	c := startServer(t, newFake()).connect(proto.CapFilesTrash)
	if got := askTrash(c, dir, "a", "d"); got.Undo != "" {
		t.Errorf("a client that did not ask for it got %q", got.Undo)
	}
	all := trashFrom(c, dir)
	if len(all) != 2 {
		t.Fatalf("%+v", all)
	}
	a, d := all[0], all[1]
	if filepath.Base(a.From) != "a" {
		a, d = d, a
	}
	restore := func(e api.TrashEntryAt, want api.TrashOutcome) {
		t.Helper()
		var got api.TrashOutcome
		if c.must(api.MethodTrashRestore, e, &got); got != want {
			t.Errorf("%+v, want %+v", got, want)
		}
	}
	changed := "it is no longer in the trash as before"
	restore(api.TrashEntryAt{ID: a.ID, From: d.From}, api.TrashOutcome{Status: api.FileKept, Reason: changed})
	restore(a, api.TrashOutcome{Status: api.FileRestored})
	wantText(t, dir, "a", "a")
	put(t, filepath.Join(dir, "d", "in"), "other")
	restore(d, api.TrashOutcome{Status: api.FileKept, Reason: "its old place is taken"})
	wantText(t, dir, "d/in", "other")

	var erased api.TrashErased
	c.must(api.MethodTrashErase, api.TrashErase{Entries: []api.TrashEntryAt{d, a}}, &erased)
	if len(erased.Entries) != 2 || erased.Entries[0].Status != api.FileGone || erased.Entries[1].Reason != changed {
		t.Errorf("%+v", erased)
	}
	if left := trashFrom(c, dir); len(left) != 0 {
		t.Errorf("%+v", left)
	}
}

func TestFilesTrashWithoutATrash(t *testing.T) {
	bin := ownTrash(t)
	dir := t.TempDir()
	put(t, bin, "no folder")
	put(t, filepath.Join(dir, "a"), "a")
	c := startServer(t, newFake()).connect(proto.CapFilesUndo, proto.CapFilesTrash)
	got := askTrash(c, dir, "a")
	if e := got.Entries[0]; e.Status != api.FileNoTrash || e.Reason == "" || got.Undo != "" {
		t.Errorf("%+v", got)
	}
	wantText(t, dir, "a", "a")
	c.wantCode(api.CodeInvalid, api.MethodTrashList, api.TrashList{})
	if err := os.Remove(bin); err != nil {
		t.Fatal(err)
	}
}

func TestTrashInParts(t *testing.T) {
	all := make([]files.Trashed, 9000)
	for i := range all {
		all[i].Name = strings.Repeat("n", 200+i%2)
	}
	seen := 0
	for offset, parts := 0, 0; ; parts++ {
		part := trashPart(all, offset)
		if part.Total != len(all) || len(part.Entries) == 0 {
			t.Fatalf("%d of %d at %d", len(part.Entries), part.Total, offset)
		}
		seen += len(part.Entries)
		if offset = part.Next; offset == 0 {
			if parts == 0 {
				t.Error("all in one part")
			}
			break
		}
	}
	if seen != len(all) {
		t.Errorf("%d entries", seen)
	}
}
