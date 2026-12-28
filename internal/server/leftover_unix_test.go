//go:build linux || darwin

package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// leftoverLaunch runs the test program in a terminal that stays.
func leftoverLaunch() api.Launch {
	return api.Launch{
		Command: []string{"/bin/sh", "-c", `"$HELPER" -test.run='^TestLeftoverProgram$'; exec sleep 300`},
		Env:     []string{"HELPER=" + os.Args[0], envLeftover + "=launch"},
	}
}

// startRoles starts processes that look like the server and the holder.
func startRoles(t *testing.T, session, pane string) {
	t.Helper()
	startRole(t, "server", session, pane)
	startRole(t, "holder", session, pane)
}

// startRole starts a process that looks like the server or holder of the session
// in the environment of a pane. It waits until the test ends.
func startRole(t *testing.T, role, session, pane string) {
	t.Helper()
	cmd := exec.Command("/bin/sh")
	cmd.Args, cmd.Dir = []string{os.Args[0], role, session}, t.TempDir()
	cmd.Env = append(os.Environ(), "QCREW_SESSION="+session, "QCREW_PANE_ID="+pane)
	if err := os.WriteFile(filepath.Join(cmd.Dir, role), []byte("read x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close(); _ = cmd.Wait() })
}

// told are the panes of the events about processes left behind.
func (s *testServer) told() []state.ID {
	s.mu.Lock()
	defer s.mu.Unlock()
	events, _ := s.session.EventsSince(0)
	var out []state.ID
	for _, e := range events {
		if e.Kind == state.EvLeftovers {
			out = append(out, e.Pane)
		}
	}
	return out
}

// Closing a terminal ends its processes on Windows, so this is for the others.
func TestLeftoversAfterClose(t *testing.T) {
	session := "leftover-close-" + strconv.Itoa(os.Getpid())
	s := startNamed(t, session)
	window, _ := s.attach(120, 24)
	script := s.connect()
	close := func(c *testClient, pane state.ID) { c.must(api.MethodPaneClose, api.Target{ID: pane}, nil) }
	window.space(api.Launch{Command: []string{"/bin/sh", "-c", "exec sleep 300"}}) // stays

	asked, _ := detachIn(t, window)
	close(window, asked.Pane)
	byScript, kept := detachIn(t, window)
	close(script, byScript.Pane)
	testutil.WaitFor(t, deadline, "the event", func() bool { return len(s.told()) > 0 })
	if got := s.told(); !slices.Equal(got, []state.ID{byScript.Pane}) || !testutil.Alive(kept.PID) {
		t.Errorf("told %v, want only %s", got, byScript.Pane)
	}
	// A window asks about no whole space, so closing one there is told.
	space, _ := detachAs(t, window, "of-a-space")
	window.must(api.MethodSpaceClose, api.Target{ID: space.Space}, nil)
	testutil.WaitFor(t, deadline, "the event of the space", func() bool { return slices.Contains(s.told(), space.Pane) })
}

func TestLeftoversEndOnClose(t *testing.T) {
	session := "leftover-auto-" + strconv.Itoa(os.Getpid())
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte("format: 1\nclose_ends_leftovers: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	s := serveOn(t, pty.Native{}, addr, l, nil, func(o *Options) { o.Session, o.ConfigFile = session, file })
	window, _ := s.attach(120, 24)
	window.space(api.Launch{Command: []string{"/bin/sh", "-c", "exec sleep 300"}}) // stays

	for _, c := range []*testClient{window, s.connect()} {
		made, p := detachIn(t, window)
		c.must(api.MethodPaneClose, api.Target{ID: made.Pane}, nil)
		testutil.WaitFor(t, deadline, "the detached process gone", func() bool { return !testutil.Alive(p.PID) })
	}
	made, service := detachAs(t, window, "ssh-agent")
	window.must(api.MethodPaneClose, api.Target{ID: made.Pane}, nil)
	// A later close by the same path shows that the service was passed over.
	last, p := detachIn(t, window)
	window.must(api.MethodPaneClose, api.Target{ID: last.Pane}, nil)
	testutil.WaitFor(t, deadline, "the detached process gone", func() bool { return !testutil.Alive(p.PID) })
	if !testutil.Alive(service.PID) || len(s.told()) != 0 {
		t.Errorf("service alive %v, told %v", testutil.Alive(service.PID), s.told())
	}
}

func TestTempFolderStaysWhileAProcessRuns(t *testing.T) {
	temp := ownTemp(t, "temp-left")
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	s := serveOn(t, pty.Native{}, addr, l, nil, withTemp(t, temp.Session, temp))
	window, _ := s.attach(120, 24)
	window.space(api.Launch{Command: []string{"/bin/sh", "-c", "exec sleep 300"}}) // stays
	for _, name := range []string{"detached-helper", "tmux"} {                     // services run too
		made, p := detachAs(t, window, name)
		dir := temp.Path(string(made.Pane))
		window.must(api.MethodPaneClose, api.Target{ID: made.Pane}, nil)
		// The folder of a terminal closed later goes, so the sweep has run.
		next := window.space(api.Launch{Command: []string{"/bin/sh", "-c", "exec sleep 300"}})
		testutil.WaitFor(t, deadline, "the folder of the next", func() bool { return temp.Usable(string(next.Pane)) != "" })
		window.must(api.MethodPaneClose, api.Target{ID: next.Pane}, nil)
		gone(t, temp.Path(string(next.Pane)))
		kept(t, dir)
		if name == "tmux" {
			continue
		}
		window.must(api.MethodLeftoverEnd, api.LeftoverEnd{IDs: []string{p.ID}}, nil)
		gone(t, dir)
	}
}
