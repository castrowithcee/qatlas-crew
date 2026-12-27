package server

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const (
	envTyped      = "QCREW_TEST_TYPED"
	envTypedAgent = "QCREW_TEST_TYPED_AGENT"
)

// shellLaunch starts the shell of the system, in which the variables name the
// test program and a copy of it that is an agent by its name.
func shellLaunch(t *testing.T, tr *tracker) (l api.Launch, run, agent, background string) {
	t.Helper()
	l = tr.launch("hang")
	typed := l.Command[0]
	l.Env = append(l.Env, envTyped+"="+typed, envTypedAgent+"="+program(t, t.TempDir(), "claude"))
	if runtime.GOOS == "windows" {
		l.Command = []string{"cmd.exe"}
		return l, `"%` + envTyped + `%"`, `"%` + envTypedAgent + `%"`, `start /b "" "%` + envTyped + `%"`
	}
	l.Command = []string{"/bin/sh"}
	return l, `"$` + envTyped + `"`, `"$` + envTypedAgent + `"`, `"$` + envTyped + `" &`
}

func (c *testClient) closeCheck(id state.ID) (out api.CloseCheck) {
	c.t.Helper()
	c.must(api.MethodCloseCheck, api.Target{ID: id}, &out)
	return out
}

func (c *testClient) waitRunning(id state.ID, match func(string) bool) {
	c.t.Helper()
	var last api.CloseCheck
	if !testutil.Wait(deadline, func() bool {
		last = c.closeCheck(id)
		return !last.Unknown && len(last.Programs) == 1 && match(last.Programs[0])
	}) {
		c.t.Fatalf("check: %+v\n%s", last, c.screen(id))
	}
}

func (c *testClient) waitNothingRuns(id state.ID) {
	c.t.Helper()
	var last api.CloseCheck
	testutil.WaitFor(c.t, deadline, fmt.Sprintf("nothing running in %s", id), func() bool {
		last = c.closeCheck(id)
		return !last.Unknown && len(last.Programs) == 0
	})
}

func TestCloseCheckWithARealShell(t *testing.T) {
	isTest := func(name string) bool { return strings.Contains(name, ".test") }
	isClaude := func(name string) bool { return name == "claude" }
	for _, which := range []string{"waiting", "program", "agent", "background"} {
		t.Run(which, func(t *testing.T) {
			tr := track(t)
			s := startServer(t, pty.Native{})
			c, _ := s.attach(120, 24)
			l, run, agent, background := shellLaunch(t, tr)
			made := c.space(l)
			c.waitNothingRuns(made.Pane)
			switch which {
			case "program":
				c.typeText(made.Pane, run+"\r")
				c.waitScreen(made.Pane, "hang up.")
				c.waitRunning(made.Pane, isTest)
			case "agent":
				c.typeText(made.Pane, agent+"\r")
				c.waitScreen(made.Pane, "hang up.")
				c.waitRunning(made.Pane, isClaude)
			case "background":
				c.typeText(made.Pane, background+"\r")
				c.waitScreen(made.Pane, "hang up.")
				c.waitRunning(made.Pane, isTest)
			}
			// A command and a script close without any question.
			c.must(api.MethodPaneClose, api.Target{ID: made.Pane}, nil)
			tr.waitLive(t, 0)
		})
	}
}

func TestCloseCheckOfATab(t *testing.T) {
	fake := newFake()
	c, _ := startServer(t, fake).attach(80, 24)
	made := c.space(api.Launch{})
	first := fake.next(t)
	var split api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Right}, &split)
	second := fake.next(t)
	first.front(pty.Process{Name: "sh", Args: []string{"-sh"}, Own: true})
	second.front(pty.Process{Name: "htop\x1b", Args: []string{"htop"}})
	testutil.WaitFor(t, deadline, "the program", func() bool {
		out := c.closeCheck(split.Tab)
		return !out.Unknown && slices.Equal(out.Programs, []string{"htop"})
	})
	first.mu.Lock()
	first.others = []pty.Process{{Name: "gitstatusd-linux-x86_64", Args: []string{"gitstatusd-linux-x86_64", "-G"}}}
	first.mu.Unlock()
	if out := c.closeCheck(made.Tab); out.Unknown || len(out.Programs) != 0 {
		t.Errorf("a helper of the prompt counts: %+v", out)
	}
	second.front() // the program in front cannot be read
	if out := c.closeCheck(split.Tab); !out.Unknown || len(out.Programs) != 0 {
		t.Errorf("check: %+v", out)
	}
	c.wantCode(api.CodeNotFound, api.MethodCloseCheck, api.Target{ID: "no such"})
}
