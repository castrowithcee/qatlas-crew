package server

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// report is what a program prints to report its status itself.
func report(state string) string { return "\x1b]7501;state=" + state + ":app=claude-code\x1b\\" }

// waitStatus waits until the client has been told a status of a pane, and
// returns the event.
func (c *testClient) waitStatus(pane state.ID, agent, status string) (last api.Event) {
	c.t.Helper()
	if !testutil.Wait(deadline, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		for _, e := range slices.Backward(c.events) {
			if e.name == state.EvPaneUpdated && e.Pane == pane && e.Info != nil {
				last = e.Event
				return last.Info.Agent == agent && last.Info.AgentStatus == status
			}
		}
		return false
	}) {
		c.t.Fatalf("pane %s never became %s %s, last %+v", pane, agent, status, last.Info)
	}
	return last
}

// statusIn returns the status of a pane, a tab and its space.
func statusIn(st api.State, made api.Created) string {
	for _, p := range st.Panes {
		if p.ID == made.Pane {
			return fmt.Sprintf("%s %s %s", p.AgentStatus, st.AgentStatus[made.Tab], st.AgentStatus[made.Space])
		}
	}
	return "no such pane"
}

func wantSummary(t *testing.T, e api.Event, want string) {
	t.Helper()
	if e.TabAgents != want || e.SpaceAgents != want {
		t.Errorf("summary %q of the tab, %q of the space, want %q", e.TabAgents, e.SpaceAgents, want)
	}
}

func (c *testClient) wantState(what string, made api.Created, want string) {
	c.t.Helper()
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	if got := statusIn(st, made); got != want {
		c.t.Errorf("%s: status %q, want %q", what, got, want)
	}
}

func TestDoneDependsOnWhoLooked(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	a, _ := s.attach(80, 24)
	first := a.space(api.Launch{})
	term := fake.next(t)
	b, _ := s.attach(80, 24)
	var second api.Created
	b.must(api.MethodTabCreate, api.TabCreate{Space: first.Space, Focus: true}, &second)
	other := fake.next(t)
	command := s.connect() // not attached

	term.print(t, report("working"))
	for _, c := range []*testClient{a, b} {
		wantSummary(t, c.waitStatus(first.Pane, "claude", api.AgentWorking), api.AgentWorking)
	}
	term.print(t, report("idle"))
	a.waitStatus(first.Pane, "claude", api.AgentIdle) // was looking
	wantSummary(t, b.waitStatus(first.Pane, "claude", api.AgentDone), api.AgentDone)
	a.wantState("who looked", first, "idle idle idle")
	b.wantState("who did not", first, "done done done")
	command.wantState("a command, after somebody looked", first, "idle idle idle")

	// The other tab is more urgent for the space, but not for the first tab.
	other.print(t, report("blocked"))
	wantSummary(t, a.waitStatus(second.Pane, "claude", api.AgentBlocked), api.AgentBlocked)
	b.wantState("with a question in the other tab", first, "done done blocked")

	b.must(api.MethodTabSelect, api.Target{ID: first.Tab}, nil)
	b.waitStatus(first.Pane, "claude", api.AgentIdle) // has looked now
	b.wantState("after the look", first, "idle idle blocked")

	// Nobody looks at the second tab when its work ends.
	other.print(t, report("working"))
	other.print(t, report("idle"))
	a.waitStatus(second.Pane, "claude", api.AgentDone)
	command.wantState("a command, before anybody looked", second, "done done done")
	late, st := s.attach(80, 24)
	if got := statusIn(st, second); st.View.Tab != second.Tab && got != "done done done" {
		t.Errorf("a client that comes later finds %q", got)
	}
	late.must(api.MethodTabSelect, api.Target{ID: second.Tab}, nil)
	late.waitStatus(second.Pane, "claude", api.AgentIdle)
	a.wantState("another client's look", second, "done done done")
	command.wantState("a command, after a look", second, "idle idle idle")

	a.must(api.MethodPaneClose, api.Target{ID: second.Pane}, nil)
	testutil.WaitFor(t, deadline, "the closed pane to be forgotten", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		for c := range s.clients {
			if _, ok := c.seen[second.Pane]; ok {
				return false
			}
		}
		return true
	})
}

func TestReportsAreNotTrusted(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	first := c.space(api.Launch{})
	term := fake.next(t)
	var second api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: first.Pane, Direction: api.Right}, &second)
	fake.next(t)

	// An unknown program gets no name of its own choice, and there is no way to
	// name another pane.
	term.print(t, "\x1b]7501;state=blocked:app=secret-app:kind=question:msg=c2VjcmV0LW1zZw==\x1b\\")
	c.waitStatus(first.Pane, agent.OtherAgent, api.AgentBlocked)
	c.wantState("the pane next to it", second, " blocked blocked")
	term.print(t, "\x1b]7501;state=nonsense\x1b\\\x1b]7501;state=idle:app=")
	for range 100 {
		term.print(t, strings.Repeat("x", 1000))
	}
	term.print(t, "\x1b\\\x1b]0;secret-title\x07")
	c.waitEvent(state.EvPaneUpdated, func(e api.Event) bool { return e.Info != nil && e.Info.Title == "secret-title" })
	c.wantState("after broken reports", first, "blocked blocked blocked")
	term.print(t, "\x1b]7501;state=clear\x1b\\")
	c.waitStatus(first.Pane, "", "")
	s.log.lacks(t, "secret", "nonsense", "7501")
}

func TestAgentIsFoundAndLost(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	shell := pty.Process{Name: "sh", Args: []string{"-sh"}, Own: true}
	term.front(shell)
	term.print(t, "$ ")
	term.front(pty.Process{Name: "node", Args: []string{"node", "/opt/example/bin/codex"}})
	term.print(t, "starting")
	c.waitStatus(made.Pane, "codex", api.AgentUnknown)
	term.front(shell)
	term.print(t, "$ ")
	c.waitStatus(made.Pane, "", "")
}

// Screens of an agent as the bundled rules for claude know them.
var agentScreens = map[string]string{
	"rest": "%s\n❯ \n%s\n  ? for shortcuts",
	"work": "✻ Thinking… (5s · example)\n%s\n❯ \n%s\n  ⏵⏵ example · esc to interrupt",
	"ask":  "%s\n Bash command\n%s\n Do you want to proceed?\n ❯ 1. Yes\n   2. No\n esc to cancel",
}

// playAgent shows the screens it is told. It scrolls instead of using escape
// sequences, which a console on Windows has to be set up for.
func playAgent() error {
	line := strings.Repeat("─", 40)
	in := bufio.NewScanner(os.Stdin)
	for name := "rest"; ; name = strings.TrimSpace(in.Text()) {
		screen := name
		if s, ok := agentScreens[name]; ok {
			screen = fmt.Sprintf(s, line, line)
		}
		fmt.Print(strings.Repeat("\n", 40), screen)
		if !in.Scan() {
			return in.Err()
		}
	}
}

// program puts this test binary under another name.
func program(t *testing.T, dir, name string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if runtime.GOOS != "windows" {
		if err := os.Symlink(exe, path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// A running program cannot be deleted under any of its names.
	path += ".exe"
	from, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer from.Close()
	to, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(to, from); err != nil {
		t.Fatal(err)
	}
	if err := to.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRealAgent follows a program that a wrapper has started, with the user's
// own rules: a broken file is ignored, a good one applies.
func TestRealAgent(t *testing.T) {
	dir, rules := t.TempDir(), t.TempDir()
	for name, text := range map[string]string{
		"claude.toml": "broken [",
		"codex.toml":  "id = \"codex\"\n[[rules]]\nid = \"own\"\nstate = \"blocked\"\nregion = \"whole_recent\"\ncontains = [\"own marker\"]\n",
	} {
		if err := os.WriteFile(filepath.Join(rules, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	agents, err := agent.Load(rules)
	if err != nil {
		t.Fatal(err)
	}
	tr := track(t)
	s := startServerWith(t, pty.Native{}, agents)
	c, _ := s.attach(80, 24)
	wrapped := func(name string) api.Launch {
		l := tr.launch("wrapper")
		l.Env = append(l.Env, envWrapped+"="+program(t, dir, name))
		return l
	}
	claude := c.space(wrapped("claude"))
	var codex api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: claude.Pane, Direction: api.Right, Launch: wrapped("codex")}, &codex)

	c.waitStatus(claude.Pane, "claude", api.AgentIdle)
	c.typeText(codex.Pane, "own marker\r")
	c.waitStatus(codex.Pane, "codex", api.AgentBlocked)
	for _, step := range [][2]string{{"work", api.AgentWorking}, {"ask", api.AgentBlocked}, {"work", api.AgentWorking}, {"rest", api.AgentIdle}} {
		c.typeText(claude.Pane, step[0]+"\r")
		c.waitStatus(claude.Pane, "claude", step[1])
	}
}

// TestIdleAgentsCostLittle measures the processor time of this process, in
// which the server runs, while 20 agents rest.
func TestIdleAgentsCostLittle(t *testing.T) {
	age, err := time.ParseDuration(os.Getenv("MEASURE_AGE"))
	if err != nil {
		t.Fatal(err)
	}
	pty.Reads.WatchAge = age
	const (
		panes  = 20
		window = 6 * time.Second // longer than the time between two looks at an idle agent
		limit  = 2.0             // percent of one core
	)
	dir := t.TempDir()
	tr := track(t)
	s := startServer(t, pty.Native{})
	c, _ := s.attach(200, 100)
	launch := tr.launch("agent")
	launch.Command = []string{program(t, dir, "claude")}
	made := []api.Created{c.space(launch)}
	for len(made) < panes {
		var next api.Created
		c.must(api.MethodTabCreate, api.TabCreate{Space: made[0].Space, Launch: launch}, &next)
		made = append(made, next)
	}
	for _, m := range made {
		c.waitStatus(m.Pane, "claude", api.AgentIdle)
	}

	runtime.GC() // the start is not part of it

	best := 100.0
	for range 6 {
		look, watch, spent := pty.Reads.Look.Load(), pty.Reads.Watch.Load(), pty.Reads.Cycles.Load()
		cpu, ticks, start := cpuTime(t), processTimes(t), time.Now()
		<-time.After(window)
		took := float64(time.Since(start))
		cost := 100 * float64(cpuTime(t)-cpu) / took
		best = min(best, cost)
		n, threads, read := processCount(t)
		t.Logf("MEASURE %d processes, %d threads, one table costs %v", n, threads, read)
		tables := 100 * float64(pty.Reads.Cycles.Load()-spent) / cyclesPerSecond(t) * 1e9 / took
		t.Logf("MEASURE cost %.2f %%, tables %.2f %%, reads by look %d, by watch %d", cost, tables, pty.Reads.Look.Load()-look, pty.Reads.Watch.Load()-watch)
		_ = ticks
	}
	t.Logf("MEASURE best %.2f %%", best)
	if best >= limit {
		t.Errorf("want less than %.0f %%", limit)
	}
}
