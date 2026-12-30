package compare

import (
	"context"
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
