package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// A move to another file system leaves the content on the machine and removes only what was copied.
func TestTransferWithinTheMachine(t *testing.T) {
	dir := t.TempDir()
	large := strings.Repeat("0123456789abcdef", api.MaxTransferPart/8)
	put(t, filepath.Join(dir, "d", "small"), "small")
	put(t, filepath.Join(dir, "d", "large"), large)
	put(t, filepath.Join(dir, "into", "kept"), "kept")
	c := startServer(t, newFake()).connect(proto.CapTransfer)
	found := c.listed(dir, "d")
	at := api.FilesAt{Root: dir, Path: "into"}
	news := make([]api.TransferNew, len(found))
	finish := api.TransferFinish{FilesAt: at}
	for i, e := range found {
		path := strings.TrimSuffix("d/"+e.Path, "/")
		news[i] = api.TransferNew{Path: path, Kind: e.Kind, Size: e.Size, Modified: e.Modified, Mode: e.Mode}
		if e.Kind == api.FileKindFile {
			news[i].Source = &api.TransferSource{Path: path, Revision: e.Revision}
		}
		finish.Entries = append(finish.Entries, api.TransferMoved{Path: path, To: path, Kind: e.Kind, Revision: e.Revision})
	}
	slices.Reverse(finish.Entries)
	var out, early api.TransferOutcomes
	c.must(api.MethodTransferPut, api.TransferPut{FilesAt: at, Entries: news}, &out)
	if got := []string{out.Entries[0].Status, out.Entries[1].Status, out.Entries[2].Status}; !slices.Equal(got,
		[]string{api.TransferDone, api.TransferOpen, api.TransferDone}) {
		t.Fatalf("%+v", out)
	}
	c.must(api.MethodTransferFinish, finish, &early)
	if early.Entries[0].Status != api.TransferDone || early.Entries[1].Status != api.TransferChanged || early.Entries[2].Status != api.TransferFailed {
		t.Errorf("before the large file is there: %+v", early)
	}
	id := out.Entries[1].Upload
	c.wantCode(api.CodeInvalid, api.MethodTransferPart, api.TransferPart{Upload: id, Size: 1, Data: []byte("x")})
	c.wantCode(api.CodeInvalid, api.MethodTransferPart, api.TransferPart{Upload: id, Size: api.MaxTransferOwn + 1})
	var o api.TransferOutcome
	c.must(api.MethodTransferPart, api.TransferPart{Upload: id, Size: int64(len(large))}, &o)
	c.must(api.MethodTransferEnd, api.TransferEnd{Upload: id}, &o)
	if o.Status != api.TransferDone {
		t.Fatal(o)
	}
	c.must(api.MethodTransferFinish, finish, &out)
	for _, o := range out.Entries {
		if o.Status != api.TransferDone {
			t.Errorf("%+v", o)
		}
	}
	if got := entriesOf(t, dir); !slices.Equal(got, []string{"into"}) {
		t.Errorf("left: %q", got)
	}
	for name, want := range map[string]string{"d/small": "small", "d/large": large, "kept": "kept"} {
		if b, err := os.ReadFile(filepath.Join(dir, "into", filepath.FromSlash(name))); err != nil || string(b) != want {
			t.Errorf("%s: %d bytes, %v", name, len(b), err)
		}
	}
	c.wantCode(api.CodeInvalid, api.MethodTransferPut, api.TransferPut{FilesAt: at, Entries: []api.TransferNew{
		{Path: "x", Kind: api.FileKindFile, Size: 1, Data: []byte("x"), Source: &api.TransferSource{Path: "into/kept"}}}})
}
