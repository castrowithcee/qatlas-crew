package compare

import (
	"context"
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-kit/treediff"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// machine is one with a single folder. Comparing real servers is tested in internal/cli.
type machine struct {
	transfer.Side // nil: nothing else is asked of it
	entries       []api.FileEntry
	sums          map[string]string
	stall         chan struct{} // if set, closed by Readable, which then never answers
}

func (m machine) Folder(context.Context, api.FilesList) (api.FileList, error) {
	return api.FileList{Entries: m.entries}, nil
}

func (m machine) Sum(_ context.Context, p api.FilesSum) (out api.FileSums, err error) {
	for _, name := range p.Paths {
		out.Sums = append(out.Sums, api.FileSum{Sum: m.sums[name]})
	}
	return out, nil
}

func (m machine) Readable(ctx context.Context, p api.FilesSum) (out api.FileSums, err error) {
	if m.stall != nil {
		close(m.stall)
		<-ctx.Done()
		return out, ctx.Err()
	}
	return api.FileSums{Sums: make([]api.FileSum, len(p.Paths))}, nil
}

func (m machine) List(context.Context, api.TransferList) (api.TransferListed, error) {
	return api.TransferListed{Entries: []api.TransferEntry{{Kind: api.FileKindFile, Size: 1, Revision: "r"}}}, nil
}

func (machine) Close() error { return nil }

func place(id, root string, m machine) transfer.Place {
	return transfer.Place{Machine: id, Name: id, At: api.FilesAt{Root: root},
		Open: func(context.Context) (transfer.Side, error) { return m, nil }}
}

func TestLinuxAgainstWindows(t *testing.T) {
	sum := "0000000000000000000000000000000000000000000000000000000000000000"
	file := func(name string, millis int64) api.FileEntry {
		return api.FileEntry{Name: name, Kind: api.FileKindFile, Size: 1, Modified: millis}
	}
	linux := machine{sums: map[string]string{"later": sum}, entries: []api.FileEntry{
		{Name: "link", Kind: api.FileKindLink, Target: "a/b"},
		file("Readme", 5000), file("whole second", 7999), file("later", 1000),
	}}
	windows := machine{sums: map[string]string{"later": sum}, entries: []api.FileEntry{
		{Name: "link", Kind: api.FileKindLink, Target: `a\b`},
		file("README", 5000), file("whole second", 7000), file("later", 9000),
	}}
	c := Start(place("linux", "/home/x", linux), place("windows", `C:\x`, windows))
	for !c.Status().State.Over() {
		<-c.Wake()
	}
	c.Stop()
	want := map[string]treediff.State{"link": treediff.Same, "Readme": treediff.OnlyLeft,
		"README": treediff.OnlyRight, "whole second": treediff.Same, "later": treediff.Same}
	entries, total := c.Entries(10, treediff.Same, treediff.Different, treediff.OnlyLeft, treediff.OnlyRight, treediff.Unread)
	if s := c.Status(); s.State != Done || total != len(want) {
		t.Fatalf("%+v %v", s, entries)
	}
	for _, e := range entries {
		if e.State != want[e.Path] {
			t.Errorf("%s: state %d, want %d", e.Path, e.State, want[e.Path])
		}
	}
}

func TestStoppedBeforeReadabilityIsKnownNothingIsSame(t *testing.T) {
	entries := []api.FileEntry{{Name: "a", Kind: api.FileKindFile, Size: 1, Modified: 1000}}
	asked := make(chan struct{})
	c := Start(place("left", "/a", machine{entries: entries, stall: asked}), place("right", "/b", machine{entries: entries}))
	<-asked
	c.Stop()
	some, _ := c.Entries(10, treediff.Same)
	if s := c.Status(); s.State != Stopped || s.Counts[treediff.Same] != 0 || s.Counts[treediff.Maybe] != 1 || len(some) != 0 {
		t.Errorf("%+v %v", s, some)
	}
}

// sized is a machine whose files have a size.
type sized struct {
	machine
	size int64
}

func (s sized) List(context.Context, api.TransferList) (api.TransferListed, error) {
	return api.TransferListed{Entries: []api.TransferEntry{{Kind: api.FileKindFile, Size: s.size, Revision: "r"}}}, nil
}

func (s sized) Read(_ context.Context, p api.TransferRead) (api.TransferContents, error) {
	return api.TransferContents{Parts: []api.TransferData{{Status: api.TransferDone, Data: make([]byte, p.Parts[0].Size)}}}, nil
}

func TestContentKeepsItsLimit(t *testing.T) {
	for size, want := range map[int64]error{1 << 20: nil, 1<<20 + 1: ErrTooLarge} {
		one := place("one", "/home/x", machine{entries: []api.FileEntry{{Name: "a", Kind: api.FileKindFile, Size: size}}})
		one.Open = func(context.Context) (transfer.Side, error) { return sized{size: size}, nil }
		c := Start(one, one)
		for !c.Status().State.Over() {
			<-c.Wake()
		}
		if data, err := c.Content(t.Context(), treediff.Left, "a"); !errors.Is(err, want) || err == nil && int64(len(data)) != size {
			t.Errorf("%d bytes: %d, %v", size, len(data), err)
		}
		c.Stop()
	}
}
