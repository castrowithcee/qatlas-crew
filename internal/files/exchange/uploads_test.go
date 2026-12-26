package exchange

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

// stalling is a Files with a clock of its own that writes one file of two parts.
type stalling struct {
	t     *testing.T
	f     *Files
	dir   string
	clock time.Time
}

func newStalling(t *testing.T) *stalling {
	t.Helper()
	s := &stalling{t: t, dir: t.TempDir(), clock: time.Now()}
	s.f = &Files{Open: func(api.FilesAt) (*files.Tree, string, error) {
		tree, err := files.Open(s.dir)
		return tree, s.dir, err
	}}
	s.f.now = func() time.Time { return s.clock }
	t.Cleanup(func() { _ = s.f.Close() })
	return s
}

func (s *stalling) begin() uint64 {
	s.t.Helper()
	got, err := s.f.Put(context.Background(), api.TransferPut{Entries: []api.TransferNew{
		{Path: "big", Kind: api.FileKindFile, Size: 2 * api.MaxTransferPart}}})
	if err != nil || got.Entries[0].Status != api.TransferOpen {
		s.t.Fatal(got, err)
	}
	return got.Entries[0].Upload
}

func (s *stalling) part(id uint64, n int64) api.TransferOutcome {
	s.t.Helper()
	got, err := s.f.Part(context.Background(), api.TransferPart{Upload: id, Offset: n * api.MaxTransferPart,
		Zeros: api.MaxTransferPart})
	if err != nil {
		s.t.Fatal(err)
	}
	return got
}

// wait lets time pass and looks at the open files, then says how many files the folder holds.
func (s *stalling) wait(d time.Duration) int {
	s.t.Helper()
	s.clock = s.clock.Add(d)
	s.f.watch()
	all, err := os.ReadDir(s.dir)
	if err != nil {
		s.t.Fatal(err)
	}
	return len(all)
}

func TestStalledFilesAreGivenUp(t *testing.T) {
	s := newStalling(t)
	id := s.begin()
	if s.wait(stallAfter-time.Second) != 1 {
		t.Fatal("given up too early")
	}
	done := s.f.active() // a write that takes long
	if s.wait(2*stallAfter) != 1 {
		t.Fatal("given up while writing")
	}
	done()
	if got := s.part(id, 0); got.Status != api.TransferDone {
		t.Fatal(got)
	}
	if s.wait(stallAfter) != 0 {
		t.Fatal("the stalled file is still there")
	}
	want := files.ErrStalled.Error()
	if got := s.part(id, 1); got.Status != api.TransferFailed || got.Reason != want {
		t.Fatal(got)
	}
	got, err := s.f.End(context.Background(), api.TransferEnd{Upload: id})
	if err != nil || got.Reason != want || s.wait(0) != 0 {
		t.Fatal(got, err)
	}

	id = s.begin() // another try
	s.part(id, 0)
	s.part(id, 1)
	got, err = s.f.End(context.Background(), api.TransferEnd{Upload: id})
	if err != nil || got.Status != api.TransferDone || s.wait(0) != 1 {
		t.Fatal(got, err)
	}
}
