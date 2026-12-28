package server

import (
	"cmp"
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
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const (
	envLeftover     = "QCREW_TEST_LEFTOVER"
	envLeftoverName = "QCREW_TEST_LEFTOVER_NAME"
)

// TestLeftoverProgram is not a test but the program that detaches in a terminal.
func TestLeftoverProgram(t *testing.T) {
	switch os.Getenv(envLeftover) {
	case "stay":
		time.Sleep(2 * time.Minute) // ends by itself should the test not get to it
		os.Exit(0)
	case "launch":
		cmd := exec.Command(os.Args[0], "-test.run=^TestLeftoverProgram$")
		cmd.Args[0] = cmp.Or(os.Getenv(envLeftoverName), "detached-helper") // the test program itself counts as Crew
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
	return detachAs(t, c, "detached-helper")
}

// detachAs is detachIn with a name for the detached process.
func detachAs(t *testing.T, c *testClient, name string) (api.Created, api.Leftover) {
	t.Helper()
	l := leftoverLaunch()
	l.Env = append(l.Env, envLeftoverName+"="+name)
	made := c.space(l)
	var found []api.Leftover
	testutil.WaitFor(t, deadline, "the detached process", func() bool {
		found = slices.DeleteFunc(c.leftovers(), func(l api.Leftover) bool { return l.Pane != made.Pane })
		return len(found) == 1 && found[0].Name == name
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

func TestLeftoverEnd(t *testing.T) {
	s := startNamed(t, "leftover-end-"+strconv.Itoa(os.Getpid()))
	c, _ := s.attach(120, 24)
	_, one := detachIn(t, c)
	two, other := detachIn(t, c)
	_, service := detachAs(t, c, "ssh-agent")

	var res api.LeftoverEnded
	for _, bad := range []api.LeftoverEnd{
		{}, {All: true, IDs: []string{one.ID}}, {IDs: []string{one.ID}, Panes: []state.ID{two.Pane}},
		{IDs: []string{one.ID, strconv.Itoa(one.PID)}}, {IDs: []string{one.ID + "0"}},
		{IDs: []string{strconv.Itoa(os.Getpid()) + "-1"}},
	} {
		if err := c.call(api.MethodLeftoverEnd, bad, &res); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if !testutil.Alive(one.PID) {
		t.Fatal("a refused request ended a process")
	}
	end := func(p api.LeftoverEnd, want api.Leftover) {
		t.Helper()
		var res api.LeftoverEnded
		c.must(api.MethodLeftoverEnd, p, &res)
		if len(res.Ended) != 1 || res.Ended[0].ID != want.ID || len(res.Left) != 0 {
			t.Errorf("%+v: %+v, want %d", p, res, want.PID)
		}
		testutil.WaitFor(t, deadline, "the process gone", func() bool { return !testutil.Alive(want.PID) })
	}
	end(api.LeftoverEnd{All: true, Panes: []state.ID{two.Pane}}, other)
	end(api.LeftoverEnd{All: true}, one)
	if !testutil.Alive(service.PID) {
		t.Fatal("all ended a known service")
	}
	end(api.LeftoverEnd{IDs: []string{service.ID}}, service)
}

func TestWhatClosingEndsByItself(t *testing.T) {
	s := &Server{}
	if got, want := s.endsDetached("windows"), api.EndsAll; got != want {
		t.Errorf("on windows %q, want %q", got, want)
	}
	if got := s.endsDetached("linux"); got != "" {
		t.Errorf("without settings %q", got)
	}
}
