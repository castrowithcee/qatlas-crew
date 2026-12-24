package server

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func startNaming(t *testing.T, f *fakeStarter, settle time.Duration) *testServer {
	t.Helper()
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	return serveOn(t, f, addr, l, nil, func(o *Options) {
		o.NameSettle, o.Logger = settle, slog.New(slog.DiscardHandler)
	})
}

func (c *testClient) spaceName(id state.ID) string {
	c.t.Helper()
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	for _, sp := range st.Spaces {
		if sp.ID == id {
			return sp.Name
		}
	}
	return ""
}

func TestSpaceNameFollowsTheFolder(t *testing.T) {
	repo := newTestRepo(t)
	sub, plain := filepath.Join(repo, "deep"), filepath.Join(t.TempDir(), "plain")
	for _, dir := range []string{sub, plain} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f := newFake()
	s := startNaming(t, f, time.Millisecond)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{Dir: sub})
	term := f.next(t)
	follows := func(want string) {
		t.Helper()
		testutil.WaitFor(t, deadline, "the name "+want, func() bool {
			poke(s.gitWake)
			return c.spaceName(made.Space) == want
		})
	}
	if got := c.spaceName(made.Space); got != filepath.Base(repo) {
		t.Errorf("a new space in a repository is %q", got)
	}
	term.setDir(plain)
	follows("plain")
	term.setDir(sub)
	follows(filepath.Base(repo))

	c.must(api.MethodSpaceRename, api.Rename{ID: made.Space, Name: "mine"}, nil)
	term.setDir(plain)
	s.followNames(map[state.ID]string{made.Space: plain})
	s.followNames(map[state.ID]string{made.Space: plain})
	if got := c.spaceName(made.Space); got != "mine" {
		t.Errorf("a given name became %q", got)
	}
	c.must(api.MethodSpaceRename, api.Rename{ID: made.Space}, nil)
	follows("plain")
}

func TestSpaceNameSettlesFirst(t *testing.T) {
	root := t.TempDir()
	s := startNaming(t, newFake(), time.Hour)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{Dir: root})
	other := map[state.ID]string{made.Space: filepath.Join(root, "other")}
	s.followNames(other)
	s.followNames(other)
	if got := c.spaceName(made.Space); got != filepath.Base(root) {
		t.Fatalf("a folder of a moment renamed the space to %q", got)
	}
	s.mu.Lock()
	s.names[made.Space] = pendingName{"other", time.Now().Add(-2 * time.Hour)}
	s.mu.Unlock()
	s.followNames(other)
	if got := c.spaceName(made.Space); got != "other" {
		t.Errorf("a folder that lasted left the name %q", got)
	}
}

func TestFolderTitle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	root := string(filepath.Separator)
	for dir, want := range map[string]string{
		"": "", home: "~", root: root, filepath.Join(home, "gone", "away"): "away",
		filepath.Join(home, "a\x1b\nb"): "ab",
	} {
		if got := folderTitle(dir); got != want {
			t.Errorf("folderTitle(%q) = %q, want %q", dir, got, want)
		}
	}
}
