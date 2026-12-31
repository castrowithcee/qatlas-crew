package server

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// gate holds the listing of folders named "slow" until it is opened or the count is stopped.
type gate struct {
	fsys.FS
	open chan struct{}
}

func (g gate) List(ctx context.Context, name string) (fsys.Listing, error) {
	if strings.HasSuffix(name, "/slow") {
		select {
		case <-g.open:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return g.FS.List(ctx, name)
}

// holdCounts puts a gate into the way of counts. Call it before the server starts.
func holdCounts(t *testing.T) chan struct{} {
	t.Helper()
	open := make(chan struct{})
	old := usageFiles
	usageFiles = func(f fsys.FS) fsys.FS { return gate{f, open} }
	t.Cleanup(func() { usageFiles = old })
	return open
}

func counting() bool {
	buf := make([]byte, 1<<20)
	return strings.Contains(string(buf[:runtime.Stack(buf, true)]), "server.countUsage(")
}

func noCount(t *testing.T) {
	t.Helper()
	testutil.WaitFor(t, deadline, "the count to end", func() bool { return !counting() })
}

func startCount(c *testClient, root, path string) string {
	c.t.Helper()
	var out api.FileUsageStarted
	c.must(api.MethodFilesUsageStart, api.FilesAt{Root: root, Path: path}, &out)
	return out.Job
}

func readCount(c *testClient, job, path string) (out api.FileUsage) {
	c.t.Helper()
	c.must(api.MethodFilesUsageRead, api.FileUsageRead{FileUsageRef: api.FileUsageRef{Job: job}, Path: path}, &out)
	return out
}

func counted(c *testClient, job, path string) (out api.FileUsage) {
	c.t.Helper()
	testutil.WaitFor(c.t, deadline, "the count", func() bool {
		out = readCount(c, job, path)
		return out.Done
	})
	return out
}

func usageNames(u api.FileUsage) (out []string) {
	for _, e := range u.Entries {
		out = append(out, e.Name)
	}
	return out
}

func TestUsageSumsAndOrder(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "d", "deep", "big"), strings.Repeat("x", 1<<20))
	put(t, filepath.Join(dir, "mid"), strings.Repeat("x", 1<<18))
	put(t, filepath.Join(dir, "tiny"), "x")
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := startServer(t, newFake()).connect(proto.CapFilesUsage)
	if !c.conn.Agreed().Has(proto.CapFilesUsage) {
		t.Error("the server does not say that it counts")
	}
	job := startCount(c, dir, "")
	got := counted(c, job, "")
	if names := usageNames(got); len(names) != 4 || names[0] != "d" || names[1] != "mid" {
		t.Fatalf("%v", names)
	}
	var sum int64
	for _, e := range got.Entries {
		sum += e.Used
	}
	if got.Entries[0].Used < 1<<20 || !got.Entries[0].Dir || got.Used < sum || got.Counted != 6 || got.Partly || got.Failed {
		t.Errorf("%+v, sum %d", got, sum)
	}
	wantBelow(c, job)
}

// wantBelow looks at the folders below the counted one.
func wantBelow(c *testClient, job string) {
	c.t.Helper()
	if deep := counted(c, job, "d/deep"); len(deep.Entries) != 1 || deep.Entries[0].Name != "big" {
		c.t.Errorf("%+v", deep)
	}
	if none := counted(c, job, "empty"); len(none.Entries) != 0 || none.Failed || none.Partly {
		c.t.Errorf("%+v", none)
	}
	c.wantCode(api.CodeNotFound, api.MethodFilesUsageRead,
		api.FileUsageRead{FileUsageRef: api.FileUsageRef{Job: job}, Path: "gone"})
}

func TestUsageShowsWhatIsCountedSoFar(t *testing.T) {
	open := holdCounts(t)
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a"), strings.Repeat("x", 1<<16))
	put(t, filepath.Join(dir, "slow", "b"), strings.Repeat("x", 1<<20))
	c := startServer(t, newFake()).connect(proto.CapFilesUsage)
	job := startCount(c, dir, "")
	var so api.FileUsage
	testutil.WaitFor(t, deadline, "a part", func() bool { so = readCount(c, job, ""); return len(so.Entries) == 2 })
	if so.Done || so.Entries[0].Name != "a" {
		t.Fatalf("%+v", so)
	}
	close(open)
	if got := counted(c, job, ""); got.Entries[0].Name != "slow" || got.Used <= so.Used {
		t.Errorf("%+v", got)
	}
	noCount(t)
}

func TestUsageStops(t *testing.T) {
	for name, stop := range map[string]func(c *testClient, job, dir string){
		"end": func(c *testClient, job, _ string) {
			c.must(api.MethodFilesUsageEnd, api.FileUsageRef{Job: job}, nil)
		},
		"connection": func(c *testClient, _, _ string) { _ = c.conn.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			holdCounts(t)
			dir := t.TempDir()
			put(t, filepath.Join(dir, "slow", "b"), "b")
			put(t, filepath.Join(dir, "other", "c"), "c")
			c := startServer(t, newFake()).connect(proto.CapFilesUsage)
			job := startCount(c, dir, "")
			testutil.WaitFor(t, deadline, "the count to run", counting)
			stop(c, job, dir)
			noCount(t)
			if name != "connection" {
				c.wantCode(api.CodeNotFound, api.MethodFilesUsageRead,
					api.FileUsageRead{FileUsageRef: api.FileUsageRef{Job: job}})
			}
		})
	}
}

// Two panes count at the same time. A count that is over makes room before one that runs.
func TestTwoCountsAtATime(t *testing.T) {
	open := holdCounts(t)
	dir := t.TempDir()
	put(t, filepath.Join(dir, "slow", "b"), "b")
	put(t, filepath.Join(dir, "other", "c"), "c")
	c := startServer(t, newFake()).connect(proto.CapFilesUsage)
	slow := startCount(c, dir, "")
	other := startCount(c, dir, "other")
	counted(c, other, "")
	again := startCount(c, dir, "other")
	counted(c, again, "")
	c.wantCode(api.CodeNotFound, api.MethodFilesUsageRead, api.FileUsageRead{FileUsageRef: api.FileUsageRef{Job: other}})
	if readCount(c, slow, "").Done {
		t.Error("the count that runs has ended")
	}
	last := startCount(c, dir, "")
	startCount(c, dir, "other") // for which the oldest of two that run goes
	c.wantCode(api.CodeNotFound, api.MethodFilesUsageRead, api.FileUsageRead{FileUsageRef: api.FileUsageRef{Job: slow}})
	close(open)
	if got := counted(c, last, ""); got.Failed || len(got.Entries) != 2 {
		t.Errorf("%+v", got)
	}
	noCount(t)
}

func TestUsageMarksWhatCannotBeRead(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("the folder stays readable")
	}
	dir := t.TempDir()
	put(t, filepath.Join(dir, "shut", "in"), "in")
	shut := filepath.Join(dir, "shut")
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(shut, 0o755) })
	c := startServer(t, newFake()).connect(proto.CapFilesUsage)
	job := startCount(c, dir, "")
	got := counted(c, job, "")
	if !got.Partly || len(got.Entries) != 1 || !got.Entries[0].Unreadable || !got.Entries[0].Partly {
		t.Errorf("%+v", got)
	}
	if in := counted(c, job, "shut"); !in.Partly || len(in.Entries) != 0 {
		t.Errorf("%+v", in)
	}
	if got := counted(c, startCount(c, dir, "shut"), ""); !got.Failed || got.Reason != "no permission" {
		t.Errorf("%+v", got)
	}
}

func TestUsageStaysInTheFolder(t *testing.T) {
	outside := t.TempDir()
	put(t, filepath.Join(outside, "big"), strings.Repeat("x", 1<<20))
	dir := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "out")); err != nil {
		t.Skip("no links:", err)
	}
	c := startServer(t, newFake()).connect(proto.CapFilesUsage)
	got := counted(c, startCount(c, dir, ""), "")
	if len(got.Entries) != 1 || got.Entries[0].Dir || got.Entries[0].Used >= 1<<20 {
		t.Errorf("%+v", got)
	}
	for _, path := range []string{"out", "out/big", ".."} {
		if got := counted(c, startCount(c, dir, path), ""); !got.Failed || len(got.Entries) != 0 {
			t.Errorf("%s: %+v", path, got)
		}
	}
}
