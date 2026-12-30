package server

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

func TestFilesRenameMany(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		put(t, filepath.Join(dir, name), name)
	}
	c := startServer(t, newFake()).connect(proto.CapFilesUndo, proto.CapFilesRenameMany)
	if !c.conn.Agreed().Has(proto.CapFilesRenameMany) {
		t.Error("the server does not say that it can rename several")
	}
	ask := func(pairs ...[2]string) api.FilesRenameMany {
		out := api.FilesRenameMany{FilesAt: api.FilesAt{Root: dir}}
		for _, p := range pairs {
			out.Entries = append(out.Entries, api.EntryName{Path: p[0], Name: p[1]})
		}
		return out
	}
	c.wantCode(api.CodeInvalid, api.MethodFilesRenameMany, ask([2]string{"a", "z"}, [2]string{"b", "c"}))
	wantText(t, dir, "a", "a")

	var out api.FilesRenamed
	c.must(api.MethodFilesRenameMany, ask([2]string{"a", "b"}, [2]string{"b", "a"}), &out)
	want := []api.EntryRenamed{{Path: "a", Status: api.FileDoneRenaming, To: "b"},
		{Path: "b", Status: api.FileDoneRenaming, To: "a"}}
	if !slices.Equal(out.Entries, want) || out.Undo == "" || out.Root != dir {
		t.Fatalf("%+v", out)
	}
	wantText(t, dir, "a", "b")
	wantUndone(t, askUndo(c, api.FilesUndo{Undo: out.Undo}), api.EntryUndone{Path: "b", Status: api.FileUndone, To: "a"},
		api.EntryUndone{Path: "a", Status: api.FileUndone, To: "b"})
	wantText(t, dir, "a", "a")
}
