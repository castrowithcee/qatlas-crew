package cli

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func TestNewsAreDueOnce(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	want := func(running, since string, due bool) {
		t.Helper()
		if s, d := seeNews(l, running); s != since || d != due {
			t.Errorf("%s: since %q, due %v, want %q and %v", running, s, d, since, due)
		}
	}
	want("v1.0.0", "", true) // nothing noted yet
	want("v1.0.0", "", false)
	var all sync.WaitGroup
	var mu sync.Mutex
	dues := 0
	for range 20 {
		all.Go(func() {
			if _, due := seeNews(l, "v1.2.0"); due {
				mu.Lock()
				dues++
				mu.Unlock()
			}
		})
	}
	all.Wait()
	if dues != 1 {
		t.Errorf("due for %d clients", dues)
	}
	want("v1.2.0", "v1.0.0", false) // for reading it again
}

func TestNewsOfAnUnknownFormatStay(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	file := filepath.Join(l.State(), store.NewsFile)
	const content = `{"format":99,"data":{}}`
	if err := os.MkdirAll(l.State(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, due := seeNews(l, "v1.0.0"); due {
		t.Error("due although nothing can be remembered")
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != content {
		t.Errorf("the file is %q, %v", b, err)
	}
}

func TestNewUsersAndDevelopmentBuildsGetNoNews(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	if newsAtStart(l, "dev", false) != nil {
		t.Error("a development build shows news")
	}
	if _, err := os.Stat(l.State()); err == nil {
		t.Error("a development build noted something")
	}
	if newsAtStart(l, "v1.0.0", true) != nil {
		t.Error("news for a new user")
	}
	if !l.Unused() {
		t.Error("the note makes the home used, so nobody would be greeted")
	}
	if _, due := newsAtStart(l, "v1.0.0", false)(); due {
		t.Error("the next client shows what the new user has")
	}
}
