package server

import (
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const envLeftover = "QCREW_TEST_LEFTOVER"

// TestLeftoverProgram is not a test but the program that detaches in a terminal.
func TestLeftoverProgram(t *testing.T) {
	switch os.Getenv(envLeftover) {
	case "stay":
		time.Sleep(2 * time.Minute) // ends by itself should the test not get to it
		os.Exit(0)
	case "launch":
		cmd := exec.Command(os.Args[0], "-test.run=^TestLeftoverProgram$")
		cmd.Args[0] = "detached-helper" // the test program itself counts as Crew
		cmd.Env = append(os.Environ(), envLeftover+"=stay")
		detach(cmd)
		if cmd.Start() != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
}

func (c *testClient) leftovers() []api.Leftover {
	c.t.Helper()
	var res api.Leftovers
	c.must(api.MethodLeftoverList, nil, &res)
	return res.Processes
}

// startNamed starts a server of a session of its own.
func startNamed(t *testing.T, session string) *testServer {
	t.Helper()
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	return serveOn(t, pty.Native{}, addr, l, nil, func(o *Options) { o.Session = session })
}

// detachIn has a process detach in a new terminal and returns it. It is killed
// at the end of the test.
func detachIn(t *testing.T, c *testClient) (api.Created, api.Leftover) {
	t.Helper()
	made := c.space(leftoverLaunch())
	var found []api.Leftover
	testutil.WaitFor(t, deadline, "the detached process", func() bool {
		found = slices.DeleteFunc(c.leftovers(), func(l api.Leftover) bool { return l.Pane != made.Pane })
		return len(found) == 1 && found[0].Name == "detached-helper"
	})
	pid := found[0].PID
	t.Cleanup(func() {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
		testutil.WaitFor(t, deadline, "the detached process gone", func() bool { return !testutil.Alive(pid) })
	})
	return made, found[0]
}

func TestLeftovers(t *testing.T) {
	session := "leftover-" + strconv.Itoa(os.Getpid())
	h := startHolder(t, pty.Native{}, 0)
	named := func(o *Options) { o.Session = session }
	s := h.server(named)
	c, _ := s.attach(120, 24)
	other := startNamed(t, session+"-other")
	oc, _ := other.attach(120, 24)
	_, foreign := detachIn(t, oc)

	made, p := detachIn(t, c)
	if p.Closed || p.Group != p.PID || p.Memory == 0 || p.StartedMS == 0 {
		t.Errorf("unexpected %+v", p)
	}
	startRoles(t, session, string(made.Pane))
	// Neither what runs in the terminal nor the other session is listed.
	if all := c.leftovers(); len(all) != 1 {
		t.Errorf("listed %+v, the other session has pid %d", all, foreign.PID)
	}
	if check := c.closeCheck(made.Pane); len(check.Detached) != 1 || check.Detached[0].PID != p.PID {
		t.Errorf("close check: %+v", check)
	}

	found := func(c *testClient, closed bool) bool {
		l := c.leftovers()
		return len(l) == 1 && l[0].PID == p.PID && l[0].Closed == closed
	}
	restart := func() (*testServer, *testClient) {
		s.leave()
		s = h.server(named)
		next, _ := s.attach(120, 24)
		return s, next
	}
	first := s
	_, c = restart()
	testutil.WaitFor(t, deadline, "the process after a restart", func() bool { return found(c, false) })

	c.must(api.MethodPaneClose, api.Target{ID: made.Pane}, nil)
	if runtime.GOOS == "windows" { // closing ends the processes there
		testutil.WaitFor(t, deadline, "the detached process gone", func() bool { return !testutil.Alive(p.PID) })
		return
	}
	testutil.WaitFor(t, deadline, "the process of the closed terminal", func() bool { return found(c, true) })
	last, c := restart()
	testutil.WaitFor(t, deadline, "it after another restart", func() bool { return found(c, true) })
	for _, server := range []*testServer{first, last} {
		server.log.lacks(t, strings.Join(p.Args, " "), "detached-helper")
	}
}
