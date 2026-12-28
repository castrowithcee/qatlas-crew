package cli

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/session"
)

func TestAutoUpdate(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	latest, fails, blocked := "v1.1.0", error(nil), error(nil)
	var installs []string
	a := autoUpdate{
		dir: filepath.Join(t.TempDir(), "cache"), now: func() time.Time { return now },
		newer: func() string { return latest }, installable: func() error { return blocked },
		install: func(ctx context.Context, version string) (bool, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("an install without a deadline")
			}
			installs = append(installs, version)
			return fails == nil, fails
		},
	}
	want := func(installed bool, note string, attempts int) {
		t.Helper()
		got, said := a.run(io.Discard)
		if got != installed || (note == "") != (said == "") || !strings.Contains(said, note) || len(installs) != attempts {
			t.Errorf("installed %t, note %q after %v, want %t, %q after %d", got, said, installs, installed, note, attempts)
		}
	}
	blocked = errors.New("root")
	want(false, "", 0)
	blocked, fails = nil, errors.New("bad signature")
	want(false, "bad signature", 1)
	want(false, "", 1) // the next start
	now = now.Add(retryAfter)
	fails = nil
	want(true, "", 2)
	want(false, "", 2) // the new program still finds itself outdated
	latest = "v1.2.0"
	want(true, "", 3)

	latest = ""
	want(false, "", 3)

	unlock, ok, err := session.TryLock(filepath.Join(a.dir, autoLock))
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	defer unlock()
	latest = "v1.3.0"
	want(false, "", 3) // another start is updating
}
