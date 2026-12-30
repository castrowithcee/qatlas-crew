package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// gitStarts counts the gits that wrote into the trace, without those they started themselves.
func gitStarts(t *testing.T, trace string) (n int) {
	t.Helper()
	f, err := os.Open(trace)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for lines := bufio.NewScanner(f); lines.Scan(); {
		var e struct{ Event, Sid string }
		if json.Unmarshal(lines.Bytes(), &e) == nil && e.Event == "version" && !strings.Contains(e.Sid, "/") {
			n++
		}
	}
	return n
}

// TestWatchingManyRepositoriesStartsFewGits bounds the load of looking at repositories again and again.
func TestWatchingManyRepositoriesStartsFewGits(t *testing.T) {
	const repos, looks = 8, 5
	s := &Server{gitSlots: make(chan struct{}, gitParallel), folders: newFolderWatch()}
	spaces := map[state.ID]string{}
	for i := range repos {
		dir := filepath.Join(t.TempDir(), "r")
		gitAt(t, dir, "init", "-q", "-b", "main")
		put(t, filepath.Join(dir, "kept"), "one\n")
		commitAll(t, dir, "first")
		put(t, filepath.Join(dir, "new"), "a\n")
		spaces[state.ID(fmt.Sprint(i))] = dir
	}
	known := map[string]*git.Counter{}
	defer closeCounters(known)
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE2_EVENT", trace)
	began := time.Now()
	var counts []int
	for range looks {
		if read, _ := s.readGit(t.Context(), spaces, nil, known); len(read) != repos {
			t.Fatalf("read %d of %d repositories", len(read), repos)
		}
		counts = append(counts, gitStarts(t, trace))
	}
	t.Logf("gits after each look: %v", counts)
	// The settings are kept for 30 seconds only.
	if time.Since(began) < 25*time.Second && counts[looks-1]-counts[looks-2] > repos {
		t.Errorf("a look without a change starts more than one git for each repository: %v", counts)
	}
}
