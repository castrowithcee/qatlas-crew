package server

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

func zipped(t *testing.T, path string, files map[string]string) {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for name, text := range files {
		f, err := w.Create(name)
		if err == nil {
			_, err = f.Write([]byte(text))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	put(t, path, out.String())
}

func TestArchiveListReadCopy(t *testing.T) {
	dir := t.TempDir()
	zipped(t, filepath.Join(dir, "a.zip"), map[string]string{"d/f": "text"})
	put(t, filepath.Join(dir, "bad.zip"), "junk")
	put(t, filepath.Join(dir, "to", "keep"), "k")
	c := startServer(t, newFake()).connect(proto.CapFilesArchive, proto.CapFilesCopy)
	if !c.conn.Agreed().Has(proto.CapFilesArchive) {
		t.Fatal("the server does not say that it reads archives")
	}
	at := func(path string) api.FilesAt { return api.FilesAt{Root: dir, Path: path} }
	var list api.FileList
	c.must(api.MethodFilesList, api.FilesList{FilesAt: at("")}, &list)
	if list.ReadOnly || len(list.Entries) != 3 || !list.Entries[1].Archive || list.Entries[0].Archive {
		t.Fatalf("%+v", list)
	}
	list = api.FileList{}
	c.must(api.MethodFilesList, api.FilesList{FilesAt: at("a.zip/d")}, &list)
	if !list.ReadOnly || len(list.Entries) != 1 || list.Entries[0].Name != "f" {
		t.Fatalf("%+v", list)
	}
	var content api.FileContent
	c.must(api.MethodFilesRead, api.FilesRead{FilesAt: at("a.zip/d/f")}, &content)
	if !content.ReadOnly || content.Text != "text" {
		t.Fatalf("%+v", content)
	}
	c.wantCode(api.CodeArchiveDamaged, api.MethodFilesList, api.FilesList{FilesAt: at("bad.zip")})
	job := c.copies(api.FilesCopy{FilesAt: at("to"), From: at(""), Paths: []string{"a.zip/d"}}).Job
	got := c.finished(job)
	wantCopied(t, got, api.EntryCopied{Status: api.FileCopied, Name: "d"})
	wantText(t, dir, "to/d/f", "text")

	// Another machine reads the same way.
	listed := c.listed(dir, "a.zip/d")
	if len(listed) != 2 || listed[1].Size != 4 {
		t.Fatalf("%+v", listed)
	}
	var parts api.TransferContents
	c.must(api.MethodTransferRead, api.TransferRead{FilesAt: at(""), Parts: []api.TransferWanted{
		{Path: "a.zip/d/f", Revision: listed[1].Revision, Size: 4}}}, &parts)
	if parts.Parts[0].Status != api.TransferDone || string(parts.Parts[0].Data) != "text" {
		t.Fatalf("%+v", parts)
	}
}

func TestArchiveRefusesEveryChange(t *testing.T) {
	dir := t.TempDir()
	zipped(t, filepath.Join(dir, "a.zip"), map[string]string{"f": "text", "d/g": "g"})
	put(t, filepath.Join(dir, "x"), "x")
	before, err := os.ReadFile(filepath.Join(dir, "a.zip"))
	if err != nil {
		t.Fatal(err)
	}
	s := startServer(t, newFake())
	c := s.connect(proto.CapFilesArchive, proto.CapFilesCopy, proto.CapFilesUndo, proto.CapTransfer)
	at := func(path string) api.FilesAt { return api.FilesAt{Root: dir, Path: path} }
	inside, folder := []string{"a.zip/f"}, "a.zip"
	rights := map[string]any{
		api.MethodFilesPermissionsRead: api.FilesPermissionsRead{FilesAt: at(""), Paths: inside},
		api.MethodFilesPermissionsSet:  api.FilesPermissionsSet{FilesAt: at(""), Paths: inside},
	}
	if runtime.GOOS == "windows" {
		rights = map[string]any{
			api.MethodFilesSecurityRead: api.FilesPermissionsRead{FilesAt: at(""), Paths: inside},
			api.MethodFilesSecuritySet:  api.FilesSecuritySet{FilesAt: at(""), Entries: []api.SecurityEntry{{Path: "a.zip/f"}}},
		}
	}
	for method, params := range rights {
		c.wantCode(api.CodeArchiveReadOnly, method, params)
	}
	for method, params := range map[string][]any{
		api.MethodFilesWrite:  {api.FilesWrite{FilesAt: at("a.zip/f"), Text: "new"}},
		api.MethodFilesCreate: {api.FilesCreate{FilesAt: at("a.zip/new")}, api.FilesCreate{FilesAt: at("a.zip/d/new")}},
		api.MethodFilesRename: {api.FilesRename{FilesAt: at("a.zip/f"), Name: "h"}},
		api.MethodFilesRemove: {api.FilesRemove{FilesAt: at("a.zip/d"), All: true}},
		api.MethodFilesMove: {api.FilesMove{FilesAt: at(""), Paths: inside},
			api.FilesMove{FilesAt: at(""), Paths: []string{"x"}, Into: folder}},
		api.MethodFilesRemoveMany: {api.FilesRemoveMany{FilesAt: at(""), Paths: inside}},
		api.MethodFilesTrash:      {api.FilesTrash{FilesAt: at(""), Paths: inside}},
		api.MethodFilesRenameMany: {api.FilesRenameMany{FilesAt: at(""), Entries: []api.EntryName{{Path: "a.zip/f", Name: "h"}}}},
		api.MethodFilesCopy: {api.FilesCopy{FilesAt: at(folder), From: at(""), Paths: []string{"x"}},
			api.FilesCopy{FilesAt: at(""), From: at(""), Paths: inside, Move: true}},
		api.MethodFilesUnpack:   {at("a.zip/f")},
		api.MethodFilesPack:     {api.FilesPack{FilesAt: at(folder), Names: []string{"f"}, Name: "p", Format: api.ArchiveZip}},
		api.MethodTransferCheck: {api.TransferCheck{FilesAt: at(folder), Names: []string{"f"}}},
		api.MethodTransferPut: {api.TransferPut{FilesAt: at(folder),
			Entries: []api.TransferNew{{Path: "n", Kind: api.FileKindDir}}}},
		api.MethodDraftWrite: {api.DraftWrite{FilesAt: at("a.zip/f"), Text: "t"}},
	} {
		for _, p := range params {
			c.wantCode(api.CodeArchiveReadOnly, method, p)
		}
	}
	var out api.TransferOutcomes
	c.must(api.MethodTransferPut, api.TransferPut{FilesAt: at(""),
		Entries: []api.TransferNew{{Path: "a.zip/n", Kind: api.FileKindDir}}}, &out)
	if out.Entries[0].Status != api.TransferFailed {
		t.Errorf("%+v", out)
	}
	if after, err := os.ReadFile(filepath.Join(dir, "a.zip")); err != nil || !bytes.Equal(before, after) {
		t.Error("the archive changed", err)
	}
}

// A change can be undone into a place that has become an archive meanwhile, which nothing goes into.
func TestArchiveRefusesUndo(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "x"), "x")
	put(t, filepath.Join(dir, "d.zip", "keep"), "k")
	c := startServer(t, newFake()).connect(proto.CapFilesUndo)
	var moved api.FilesMoved
	c.must(api.MethodFilesMove, api.FilesMove{FilesAt: api.FilesAt{Root: dir}, Paths: []string{"x"}, Into: "d.zip"}, &moved)
	if err := os.RemoveAll(filepath.Join(dir, "d.zip")); err != nil {
		t.Fatal(err)
	}
	zipped(t, filepath.Join(dir, "d.zip"), map[string]string{"x": "x"})
	before, err := os.ReadFile(filepath.Join(dir, "d.zip"))
	if err != nil {
		t.Fatal(err)
	}
	out := askUndo(c, api.FilesUndo{Undo: moved.Undo})
	if len(out.Entries) != 1 || out.Entries[0].Status != api.FileKept || out.Entries[0].Reason != files.ErrInArchive.Error() {
		t.Fatalf("%+v", out)
	}
	if after, err := os.ReadFile(filepath.Join(dir, "d.zip")); err != nil || !bytes.Equal(before, after) {
		t.Error("the archive changed", err)
	}
}
