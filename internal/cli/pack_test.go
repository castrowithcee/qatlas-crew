package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/server"
)

// A folder arrives as one zip file, whose content is that of the folder, and nothing of it stays where it was packed.
func TestTransferAsZip(t *testing.T) {
	cache, from, to := t.TempDir(), t.TempDir(), t.TempDir()
	a := newStation(t, 5*time.Millisecond, func(o *server.Options) { o.CacheDir = cache })
	b := newStation(t, 5*time.Millisecond)
	fill(t, filepath.Join(from, "tree", "deep", "ünï cöde.txt"), 100, 1)
	fill(t, filepath.Join(from, "tree", "large"), 2<<20+17, 2)
	for _, p := range []string{"tree/deep/ünï cöde.txt", "tree/large", "tree/deep", "tree"} { // folders last
		whole := time.Unix(1_600_000_000, 0) // archives keep no fractions
		if err := os.Chtimes(filepath.Join(from, filepath.FromSlash(p)), whole, whole); err != nil {
			t.Fatal(err)
		}
	}
	want := snapshot(t, from)
	m := newTransfers(t, a, b)

	finished(t, await(t, m, m.Start(transfer.Order{From: a.at(from), To: b.at(to), Paths: []string{"tree"},
		Work: transfer.WorkZip, Name: "tree"})))
	if got := snapshot(t, to); len(got) != 1 || got["tree.zip"] == "" {
		t.Fatalf("arrived %v", got)
	}
	same(t, "the packed folder", snapshot(t, from), want)
	_ = filepath.WalkDir(cache, func(p string, d fs.DirEntry, _ error) error {
		if d != nil && filepath.Ext(p) == ".zip" {
			t.Errorf("%s is left", p)
		}
		return nil
	})

	j := await(t, m, m.Start(transfer.Order{From: b.at(to), To: b.at(to), Paths: []string{"tree.zip"}, Work: transfer.WorkUnpack}))
	if j.State != transfer.Done || j.Trouble != 0 || j.Made != "tree" {
		t.Fatalf("%+v", j)
	}
	same(t, "the unpacked folder", snapshot(t, filepath.Join(to, "tree")), want)
}
