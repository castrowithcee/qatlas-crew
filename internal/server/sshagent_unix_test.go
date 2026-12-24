//go:build unix

package server

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// agentDir is short, because the paths of sockets are limited.
func agentDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "qa")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// fakeAgent listens at path like an SSH agent.
func fakeAgent(t *testing.T, path string) *net.UnixListener {
	t.Helper()
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	return l
}

func startAgentServer(t *testing.T, starter pty.Starter, inherited string) (s *testServer, link string) {
	t.Helper()
	t.Setenv(sshAuthSock, inherited) // the server changes it, the test restores it
	link = filepath.Join(agentDir(t), "link")
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	return serveOn(t, starter, addr, l, nil, func(o *Options) { o.AgentLink = link }), link
}

func attachWith(s *testServer, env *api.ClientEnv) *testClient {
	c := s.connect()
	c.must(api.MethodClientAttach, api.ClientAttach{Size: api.Size{Cols: 80, Rows: 24}, Env: env}, nil)
	return c
}

func wantLink(t *testing.T, link, target string) {
	t.Helper()
	if got, _ := os.Readlink(link); got != target {
		t.Errorf("the link leads to %q, want %q", got, target)
	}
}

func paneEntries(t *testing.T, c *testClient, starter *fakeStarter) []string {
	t.Helper()
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, nil)
	return starter.next(t).opts.Env
}

func TestSSHAgentFollowsTheClients(t *testing.T) {
	dir := agentDir(t)
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	fakeAgent(t, a)
	second := fakeAgent(t, b)
	starter := newFake()
	s, link := startAgentServer(t, starter, "")

	first := attachWith(s, &api.ClientEnv{})
	if got := paneEntries(t, first, starter); !slices.Contains(got, sshAuthSock+"="+link) {
		t.Errorf("a pane without any agent yet lacks the link: %v", got)
	}
	attachWith(s, &api.ClientEnv{SSHAuthSock: a})
	wantLink(t, link, a)
	later := attachWith(s, &api.ClientEnv{SSHAuthSock: b})
	wantLink(t, link, b)
	if got := os.Getenv(sshAuthSock); got != link {
		t.Errorf("the server has %q", got)
	}
	attachWith(s, &api.ClientEnv{}) // without an agent the one before stays
	attachWith(s, nil)              // and so it does for a client that tells nothing
	wantLink(t, link, b)

	_ = second.Close()
	_ = later.conn.Close()
	testutil.WaitFor(t, deadline, "the link to lead to the agent that is left", func() bool {
		got, _ := os.Readlink(link)
		return got == a
	})
	s.stop()
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Errorf("the link is left over: %v", err)
	}
}

func TestSSHAgentRefusesWhatIsNoSocketOfTheUser(t *testing.T) {
	dir := agentDir(t)
	good, file, back := filepath.Join(dir, "good"), filepath.Join(dir, "file"), filepath.Join(dir, "back")
	fakeAgent(t, good)
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, link := startAgentServer(t, newFake(), good)
	wantLink(t, link, good) // the agent of the server, before any client
	if err := os.Symlink(link, back); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{file, back, link, "relative", filepath.Join(dir, "none")} {
		attachWith(s, &api.ClientEnv{SSHAuthSock: bad})
		wantLink(t, link, good)
	}
	if !ownSocket(good, os.Geteuid()) || ownSocket(good, os.Geteuid()+1) {
		t.Error("a socket of another user is not told apart")
	}
}

func TestDisplayOfNewPanes(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	old := attachWith(s, nil)
	if got := paneEntries(t, old, starter); slices.Contains(got, "DISPLAY") {
		t.Errorf("a client that tells nothing changed the panes: %v", got)
	}
	c := attachWith(s, &api.ClientEnv{Display: ":7"})
	got := paneEntries(t, c, starter)
	for _, want := range []string{"DISPLAY=:7", "WAYLAND_DISPLAY"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in %v", want, got)
		}
	}
}

func TestRunningPaneReachesTheNewAgent(t *testing.T) {
	dir := agentDir(t)
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	fakeAgent(t, a)
	fakeAgent(t, b)
	s, _ := startAgentServer(t, pty.Native{}, "")
	c := attachWith(s, &api.ClientEnv{SSHAuthSock: a})
	var made api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{Launch: api.Launch{
		Command: []string{"sh", "-c", `read x; echo "got-$(readlink "$SSH_AUTH_SOCK")"; read x`},
	}}, &made)
	attachWith(s, &api.ClientEnv{SSHAuthSock: b}) // the new login
	c.must(api.MethodPaneInput, api.PaneInput{Pane: made.Pane, Data: []byte("go\r")}, nil)
	if m := c.match(api.PaneWait{Pane: made.Pane, Text: "got-" + b, TimeoutMS: deadline.Milliseconds()}); !m.Matched {
		t.Errorf("the program did not reach %s", b)
	}
}

func TestGitReachesTheNewAgent(t *testing.T) {
	dir := agentDir(t)
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	fakeAgent(t, a)
	fakeAgent(t, b)
	t.Setenv(sshAuthSock, a)
	c, at, repo, _ := changeSpace(t, func(o *Options) { o.AgentLink = filepath.Join(dir, "link") })
	remoteRepo(t, repo)
	put(t, filepath.Join(repo, "mine"), "m\n")
	commitAll(t, repo, "mine")
	hook(t, repo, "pre-push", `echo "agent=$(readlink "$SSH_AUTH_SOCK")" >&2`)
	c.must(api.MethodClientAttach, api.ClientAttach{
		Size: api.Size{Cols: 80, Rows: 24}, Env: &api.ClientEnv{SSHAuthSock: b},
	}, nil)
	lines, job := runSync(c, api.MethodGitPush, api.GitSync{GitAt: at, Branch: "main"})
	if job.Failed || !slices.Contains(lines, "agent="+b) {
		t.Errorf("push: %q %+v", lines, job)
	}
}

func TestSSHAgentStaysWithTheForeground(t *testing.T) {
	dir := agentDir(t)
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	fakeAgent(t, a)
	theirs := fakeAgent(t, b)
	starter := newFake()
	s, link := startAgentServer(t, starter, "")
	c := attachWith(s, &api.ClientEnv{SSHAuthSock: a, Display: ":1"})
	behind := s.connect()
	behind.must(api.MethodClientAttach, api.ClientAttach{Size: api.Size{Cols: 80, Rows: 24}, Background: true,
		Env: &api.ClientEnv{SSHAuthSock: b, Display: ":2"}}, nil)
	wantLink(t, link, a)
	if got := paneEntries(t, c, starter); !slices.Contains(got, "DISPLAY=:1") {
		t.Errorf("a pane got %v", got)
	}
	behind.toFront()
	wantLink(t, link, b)
	if got := paneEntries(t, c, starter); !slices.Contains(got, "DISPLAY=:2") {
		t.Errorf("a pane got %v", got)
	}
	behind.toBackground()
	wantLink(t, link, b) // programs use it, and it still answers
	c.must(api.MethodClientBackground, api.ClientBackground{}, nil)
	wantLink(t, link, a)

	// The agent of a client in the background is no replacement.
	behind.toFront()
	c.toBackground()
	_ = theirs.Close()
	behind.conn.Close()
	s.waitClients(1)
	wantLink(t, link, b)
	c.toFront()
	wantLink(t, link, a)
}
