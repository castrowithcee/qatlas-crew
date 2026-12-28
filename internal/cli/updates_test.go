package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func TestLooksForNewVersions(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	asked, latest, fails := 0, "v1.1.0", error(nil)
	lk := looker{
		file: filepath.Join(t.TempDir(), "cache", lookFile), running: "v1.0.0",
		now: func() time.Time { return now },
		check: func() (string, bool, error) {
			asked++
			if fails != nil {
				return "", false, fails
			}
			return latest, latest != newestRunning, nil
		},
	}
	want := func(version string, looks int) {
		t.Helper()
		if got := lk.newer(); got != version || asked != looks {
			t.Errorf("newer %q after %d looks, want %q after %d", got, asked, version, looks)
		}
	}
	want("v1.1.0", 1)
	now = now.Add(lookAge - time.Second)
	want("v1.1.0", 1) // another client, or the next start
	latest, now = "v1.2.0", now.Add(time.Second)
	want("v1.2.0", 2)

	fails, now = errors.New("offline"), now.Add(lookAge)
	want("v1.2.0", 3) // quiet, and what was found stays
	want("v1.2.0", 3)

	fails, latest = nil, newestRunning
	lk.running = newestRunning // updated meanwhile
	want("", 4)

	lk.enabled = func() bool { return false }
	now = now.Add(lookAge)
	want("", 4)
}

// newestRunning is a version that is its own newest one.
const newestRunning = "v2.0.0"

func TestKeptLookState(t *testing.T) {
	tests := map[string]struct {
		content   string
		rewritten bool
		looks     int
	}{
		"broken":  {"{not json", true, 1},
		"unknown": {`{"format":99,"data":{}}`, false, 0},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), lookFile)
			if err := os.WriteFile(file, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			asked := 0
			lk := looker{file: file, running: "v1.0.0", now: time.Now,
				check: func() (string, bool, error) { asked++; return "v1.1.0", true, nil }}
			lk.newer()
			if asked != tt.looks {
				t.Errorf("%d looks", asked)
			}
			// A look the user asks for works, and keeps a file of an unknown format.
			if latest, newer, err := lk.look(); latest != "v1.1.0" || !newer || err != nil {
				t.Errorf("look: %s, %v, %v", latest, newer, err)
			}
			b, err := os.ReadFile(file)
			if err != nil || (string(b) != tt.content) != tt.rewritten {
				t.Errorf("the file is %q, %v", b, err)
			}
		})
	}
}

func TestDevelopmentBuildsDoNotLook(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	u := updates(l, nil)
	if got := u.Newer(); got != "" {
		t.Errorf("newer %q", got)
	}
	if _, err := os.Stat(filepath.Join(l.Cache(), lookFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("something was remembered: %v", err)
	}
	if _, _, err := u.Look(); err == nil {
		t.Error("a development build found a release")
	}
}

func TestLooksAgainForAnotherChannel(t *testing.T) {
	asked, preview := 0, false
	lk := looker{
		file: filepath.Join(t.TempDir(), lookFile), running: "v1.0.0", now: time.Now, preview: func() bool { return preview },
		check: func() (string, bool, error) {
			asked++
			if preview {
				return "v1.2.0-rc.1", true, nil
			}
			return "v1.1.0", true, nil
		},
	}
	for _, step := range []struct {
		preview bool
		latest  string
		looks   int
	}{{false, "v1.1.0", 1}, {true, "v1.2.0-rc.1", 2}, {true, "v1.2.0-rc.1", 2}, {false, "v1.1.0", 3}} {
		preview = step.preview
		if got := lk.newer(); got != step.latest || asked != step.looks {
			t.Errorf("preview %t: %q after %d looks", step.preview, got, asked)
		}
	}
}
