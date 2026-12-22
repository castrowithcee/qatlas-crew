package session

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// startJob runs args as a job called label and removes it at the end.
func startJob(t *testing.T, domain, label string, args ...string) {
	t.Helper()
	target := domain + "/" + label
	t.Cleanup(func() { _, _ = launchctl(context.Background(), "bootout", target) })
	if err := submitJob(t.Context(), domain, filepath.Join(t.TempDir(), "job.plist"), label, args); err != nil {
		t.Skipf("case: no job can be created in %s, so none can be left over: %v", domain, err)
	}
}

func TestOnlyFinishedOldJobsAreRemoved(t *testing.T) {
	ctx, domain := t.Context(), "gui/"+strconv.Itoa(os.Getuid())
	if _, err := launchctl(ctx, "print", domain); err != nil {
		t.Skipf("case: no GUI domain: %v", err)
	}
	t.Logf("case: the domain %s is there", domain)
	marks := t.TempDir()
	old := time.Now().Add(-2 * oldJobAge)
	finished, running := jobLabel(os.Getpid(), old), jobLabel(os.Getpid(), old.Add(1))
	young, foreign := jobLabel(os.Getpid(), time.Now()), "test."+finished
	for i, label := range []string{finished, young, foreign} {
		mark := filepath.Join(marks, strconv.Itoa(i))
		startJob(t, domain, label, "/usr/bin/touch", mark)
		testutil.WaitFor(t, deadline, "the end of a job", func() bool {
			_, err := os.Stat(mark)
			// A server that another test starts may have removed the old one.
			runs, _ := jobRuns(ctx, domain+"/"+label)
			return err == nil && !runs
		})
	}
	startJob(t, domain, running, "/bin/sleep", "300")
	testutil.WaitFor(t, deadline, "the running job", func() bool {
		runs, err := jobRuns(ctx, domain+"/"+running)
		return err == nil && runs
	})

	listing, err := launchctl(ctx, "print", domain)
	if err != nil {
		t.Fatal(err)
	}
	removeOldJobs(ctx, domain, listing)
	testutil.WaitFor(t, deadline, "the removal of the finished job", func() bool {
		_, err := jobRuns(ctx, domain+"/"+finished)
		return err != nil
	})
	for _, label := range []string{running, young, foreign} {
		if _, err := jobRuns(ctx, domain+"/"+label); err != nil {
			t.Errorf("%s was removed: %v", label, err)
		}
	}
}
