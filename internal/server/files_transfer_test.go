package server

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// listed returns everything below the paths, over as many parts as it takes.
func (c *testClient) listed(root string, paths ...string) (all []api.TransferEntry) {
	c.t.Helper()
	ask := api.TransferList{FilesAt: api.FilesAt{Root: root}, Paths: paths}
	for {
		var part api.TransferListed
		c.must(api.MethodTransferList, ask, &part)
		all = append(all, part.Entries...)
		if len(part.Cursor) == 0 {
			return all
		}
		ask.Cursor = part.Cursor
	}
}

func (c *testClient) put(into string, entries ...api.TransferNew) []api.TransferOutcome {
	c.t.Helper()
	var out api.TransferOutcomes
	c.must(api.MethodTransferPut, api.TransferPut{FilesAt: api.FilesAt{Root: into}, Entries: entries}, &out)
	if len(out.Entries) != len(entries) {
		c.t.Fatalf("%d outcomes for %d entries", len(out.Entries), len(entries))
	}
	return out.Entries
}

func entriesOf(t *testing.T, dir string) (names []string) {
	t.Helper()
	found, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range found {
		names = append(names, e.Name())
	}
	return names
}

func TestTransferListInParts(t *testing.T) {
	dir := t.TempDir()
	const count = 400
	for i := range count { // long names, so one answer cannot hold them all
		name := strings.Repeat("n", 200) + string(rune('a'+i%26)) + string(rune('a'+i/26))
		put(t, filepath.Join(dir, "d", strings.Repeat("deep", 40), strings.Repeat("deep", 40), name), "x")
	}
	c := startServer(t, newFake()).connect(proto.CapTransfer)
	one := c.listed(dir, "d")
	if len(one) != count+3 || one[0].Kind != api.FileKindDir || one[0].Path != "" || one[3].Size != 1 {
		t.Fatalf("%d entries, %+v", len(one), one[0])
	}
	var again api.TransferListed
	c.must(api.MethodTransferList, api.TransferList{FilesAt: api.FilesAt{Root: dir}, Paths: []string{"d"},
		Cursor: []byte("0:" + one[200].Path)}, &again)
	if again.Entries[0].Path != one[200].Path {
		t.Errorf("a cursor leads to %q, not %q", again.Entries[0].Path, one[200].Path)
	}
	for _, cursor := range []string{"x", "1:", "-1:", "0"} {
		c.wantCode(api.CodeInvalid, api.MethodTransferList, api.TransferList{FilesAt: api.FilesAt{Root: dir},
			Paths: []string{"d"}, Cursor: []byte(cursor)})
	}
	c.wantCode(api.CodeInvalid, api.MethodTransferList, api.TransferList{FilesAt: api.FilesAt{Root: dir}})
}

func TestTransferReadNoticesChanges(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a"), "alpha")
	put(t, filepath.Join(dir, "b"), "beta")
	put(t, filepath.Join(dir, "z"), strings.Repeat("\x00", 9000))
	c := startServer(t, newFake()).connect(proto.CapTransfer)
	found := c.listed(dir, "a", "b", "z")
	put(t, filepath.Join(dir, "b"), "other")
	ask := api.TransferRead{FilesAt: api.FilesAt{Root: dir}}
	for i, path := range []string{"a", "b", "z"} {
		ask.Parts = append(ask.Parts, api.TransferWanted{Path: path, Revision: found[i].Revision, Size: int(found[i].Size)})
	}
	var got api.TransferContents
	c.must(api.MethodTransferRead, ask, &got)
	if a, b, z := got.Parts[0], got.Parts[1], got.Parts[2]; string(a.Data) != "alpha" ||
		b.Status != api.TransferChanged || b.Data != nil || !z.Zeros || z.Data != nil {
		t.Errorf("%+v", got)
	}
	ask.Parts = []api.TransferWanted{{Path: "a", Size: api.MaxTransferPart}, {Path: "a", Size: 1}}
	c.wantCode(api.CodeInvalid, api.MethodTransferRead, ask)
	ask.Parts = []api.TransferWanted{{Path: "../a", Revision: "x"}}
	c.must(api.MethodTransferRead, ask, &got)
	if got.Parts[0].Status != api.TransferFailed || got.Parts[0].Reason != "the path leaves the folder" {
		t.Errorf("%+v", got)
	}
}

// Every entry has an outcome of its own, and none leaves the folder it was sent to.
func TestTransferPutStaysInTheFolder(t *testing.T) {
	root := t.TempDir()
	into := filepath.Join(root, "into")
	put(t, filepath.Join(into, "kept"), "old")
	put(t, filepath.Join(root, "outside", "kept"), "old")
	c := startServer(t, newFake()).connect(proto.CapTransfer)
	file := func(path string, replace bool) api.TransferNew {
		return api.TransferNew{Path: path, Kind: api.FileKindFile, Size: 3, Data: []byte("new"), Replace: replace}
	}
	out := c.put(into,
		api.TransferNew{Path: "way", Kind: api.FileKindLink, Target: "../outside"},
		file("way/kept", true), file("../outside/kept", true), file("kept", false),
		api.TransferNew{Path: "d", Kind: api.FileKindDir}, file("d/f", false))
	if runtime.GOOS != "windows" && out[0].Status != api.TransferDone {
		t.Errorf("link: %+v", out[0])
	}
	want := []string{api.TransferFailed, api.TransferFailed, api.TransferExists, api.TransferDone, api.TransferDone}
	for i, w := range want {
		if o := out[i+1]; o.Status != w || (o.Reason == "") != (w == api.TransferDone) {
			t.Errorf("%d: %+v, want %s", i+1, o, w)
		}
	}
	for path, want := range map[string]string{"outside/kept": "old", "into/kept": "old", "into/d/f": "new"} {
		if b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(path))); string(b) != want {
			t.Errorf("%s: %q", path, b)
		}
	}
	// The folder itself may be named below the root, but only within it.
	at := api.FilesAt{Root: into, Path: "../outside"}
	c.wantCode(api.CodeInvalid, api.MethodTransferPut, api.TransferPut{FilesAt: at, Entries: []api.TransferNew{file("f", false)}})
	c.wantCode(api.CodeInvalid, api.MethodTransferPut, api.TransferPut{FilesAt: api.FilesAt{Root: into},
		Entries: []api.TransferNew{{Path: "x", Kind: api.FileKindFile, Size: 9, Data: []byte("new")}}})
}

func TestTransferNamesTaken(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "sub", "a.txt"), "")
	c := startServer(t, newFake()).connect(proto.CapTransfer)
	var got api.TransferNames
	c.must(api.MethodTransferCheck, api.TransferCheck{FilesAt: api.FilesAt{Root: dir, Path: "sub"}, Names: []string{"a.txt", "b"}}, &got)
	if got.Root != dir || !slices.Equal(got.Names, []api.TransferName{{Kind: api.FileKindFile, Free: "a 2.txt"}, {Free: "b 2"}}) {
		t.Errorf("%+v", got)
	}
}

// A file on its way has no name of its own, and is gone with the connection, wherever that breaks off.
func TestTransferPartsAndTheirEnd(t *testing.T) {
	dir := t.TempDir()
	s := startServer(t, newFake())
	c := s.connect(proto.CapTransfer)
	open := func(c *testClient, path string, size int64) uint64 {
		t.Helper()
		o := c.put(dir, api.TransferNew{Path: path, Kind: api.FileKindFile, Size: size})[0]
		if o.Status != api.TransferOpen || slices.Contains(entriesOf(t, dir), path) {
			t.Fatalf("%+v", o)
		}
		return o.Upload
	}
	part := func(id uint64, offset int64, data string) (o api.TransferOutcome) {
		t.Helper()
		c.must(api.MethodTransferPart, api.TransferPart{Upload: id, Offset: offset, Data: []byte(data)}, &o)
		return o
	}
	end := func(id uint64, discard bool) (o api.TransferOutcome) {
		t.Helper()
		c.must(api.MethodTransferEnd, api.TransferEnd{Upload: id, Discard: discard}, &o)
		return o
	}
	whole, gap, given, refused := open(c, "whole", 8), open(c, "gap", 8), open(c, "given", 8), open(c, "refused", 8)
	part(whole, 4, "5678")
	part(whole, 0, "1234")
	part(gap, 4, "5678")
	part(given, 0, "1234")
	if o := part(refused, 6, "1234"); o.Status != api.TransferFailed {
		t.Errorf("a part beyond the end: %+v", o)
	}
	if o := end(refused, false); o.Status != api.TransferFailed {
		t.Errorf("a refused file got its name: %+v", o)
	}
	c.wantCode(api.CodeInvalid, api.MethodTransferEnd, api.TransferEnd{Upload: refused})
	if a, b, d := end(whole, false), end(gap, false), end(given, true); a.Status != api.TransferDone ||
		b.Status != api.TransferFailed || d.Status != api.TransferDone {
		t.Errorf("%+v %+v %+v", a, b, d)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "whole")); string(b) != "12345678" || len(entriesOf(t, dir)) != 1 {
		t.Errorf("%q, %v", b, entriesOf(t, dir))
	}

	// The connection breaks off with files in every state.
	for range 3 {
		other := s.connect(proto.CapTransfer)
		for i := range 5 {
			id := open(other, "lost", 8)
			part := api.TransferPart{Upload: id, Data: bytes.Repeat([]byte("x"), i+1)}
			go func() { _ = other.call(api.MethodTransferPart, part, nil) }()
		}
		_ = other.conn.Close()
	}
	testutil.WaitFor(t, deadline, "nothing half", func() bool { return len(entriesOf(t, dir)) == 1 })
}

func TestTransferBounds(t *testing.T) {
	dir := t.TempDir()
	c := startServer(t, newFake()).connect(proto.CapTransfer)
	var many []api.TransferNew
	for i := range exchange.MaxOpen + 1 {
		many = append(many, api.TransferNew{Path: fmt.Sprint(i), Kind: api.FileKindFile, Size: 1 << 40})
	}
	out := c.put(dir, many[:5]...)
	if full := out[0].Status == api.TransferFailed; full { // a file system without holes
		t.Skip(out[0].Reason)
	}
	out = append(out, c.put(dir, many[5:]...)...)
	if out[exchange.MaxOpen-1].Status != api.TransferOpen || out[exchange.MaxOpen].Status != api.TransferFailed {
		t.Errorf("%+v", out[exchange.MaxOpen-1:])
	}
	big := make([]byte, api.MaxTransferPart+1)
	c.wantCode(api.CodeInvalid, api.MethodTransferPart, api.TransferPart{Upload: 1, Data: big})
	c.wantCode(api.CodeInvalid, api.MethodTransferPut, api.TransferPut{FilesAt: api.FilesAt{Root: dir},
		Entries: []api.TransferNew{{Path: "x", Kind: api.FileKindFile, Size: int64(len(big)), Data: big}}})
	if err := c.conn.Close(); err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, deadline, "nothing half", func() bool { return len(entriesOf(t, dir)) == 0 })
}
