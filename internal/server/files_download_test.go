package server

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/archive"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func archiveServer(t *testing.T, cache string, wrap func(archive.Target) archive.Target) *testServer {
	t.Helper()
	return startServerWithOptions(t, func(o *Options) { o.CacheDir, o.WrapTarget = cache, wrap })
}

// archivesIn are the files below the downloads of cache, without the locks.
func archivesIn(t *testing.T, cache string) (names []string) {
	t.Helper()
	found, _ := filepath.Glob(filepath.Join(cache, downloadsFolder, "*", "*", "*"))
	for _, name := range found {
		names = append(names, filepath.Base(name))
	}
	return names
}

func packedForDownload(t *testing.T, c *testClient, dir string) (string, api.FileJob) {
	t.Helper()
	job := c.started(api.MethodFilesPackDownload, api.FilesPack{FilesAt: api.FilesAt{Root: dir}, Names: []string{"a"}, Name: "a"})
	return job, c.finished(job)
}

func TestDownloadArchiveIsRemoved(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	put(t, filepath.Join(dir, "a"), "a")
	s := archiveServer(t, cache, nil)
	c := s.connect(proto.CapTransfer)

	job, made := packedForDownload(t, c, dir)
	if made.Failed || made.Path != "a.zip" {
		t.Fatalf("%+v", made)
	}
	if all := c.listed(made.Root, made.Path); len(all) != 1 || all[0].Size == 0 {
		t.Fatalf("%+v", all)
	}
	c.must(api.MethodFilesJobEnd, api.FileJobRef{Job: job}, nil)
	if got := archivesIn(t, cache); len(got) != 0 {
		t.Errorf("left after the download: %q", got)
	}
	if got := entriesOf(t, dir); !slices.Equal(got, []string{"a"}) {
		t.Errorf("made %q beside the files", got)
	}

	other := s.connect()
	_, made = packedForDownload(t, other, dir)
	_ = other.conn.Close()
	testutil.WaitFor(t, deadline, "the archive to go with its client", func() bool {
		_, err := os.Stat(filepath.Join(made.Root, made.Path))
		return os.IsNotExist(err)
	})
}

func TestArchiveStoppedOrFullLeavesNothing(t *testing.T) {
	for _, full := range []bool{false, true} {
		dir, cache := t.TempDir(), t.TempDir()
		put(t, filepath.Join(dir, "a"), "a")
		writing := make(chan struct{}, 8)
		c := archiveServer(t, cache, func(to archive.Target) archive.Target {
			return stuck{Target: to, full: full, writing: writing}
		}).connect()
		for _, method := range []string{api.MethodFilesPack, api.MethodFilesPackDownload} {
			job := c.started(method, api.FilesPack{FilesAt: api.FilesAt{Root: dir}, Names: []string{"a"}, Name: "n", Format: "zip"})
			if !full {
				wait(t, "the writing", writing)
				c.must(api.MethodFilesJobEnd, api.FileJobRef{Job: job}, nil)
			}
			want := "Cancelled."
			if full {
				want = "there is no room left"
			}
			if got := c.finished(job); !got.Failed || got.Reason != want {
				t.Errorf("%s: %+v", method, got)
			}
		}
		testutil.WaitFor(t, deadline, "nothing to be left", func() bool {
			return slices.Equal(entriesOf(t, dir), []string{"a"}) && len(archivesIn(t, cache)) == 0
		})
	}
}

func TestDownloadsOfACrashedServerAreSwept(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	put(t, filepath.Join(dir, "a"), "a")
	// What a server that was killed leaves: its lock is free.
	base := filepath.Join(cache, downloadsFolder)
	put(t, filepath.Join(base, "DEAD"+lockEnding), "")
	put(t, filepath.Join(base, "DEAD", "1", "old.zip"), "x")
	first := archiveServer(t, cache, nil)
	_, made := packedForDownload(t, first.connect(), dir)
	if _, err := os.Stat(filepath.Join(base, "DEAD")); !os.IsNotExist(err) {
		t.Errorf("the folder of the crashed server is there: %v", err)
	}
	second := archiveServer(t, cache, nil)
	if _, err := os.Stat(filepath.Join(made.Root, made.Path)); err != nil {
		t.Errorf("the archive of a running server is gone: %v", err)
	}
	first.stop()
	second.stop()
	if got := entriesOf(t, base); len(got) != 0 {
		t.Errorf("left after the stop: %q", got)
	}
}
