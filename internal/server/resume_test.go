package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// reportingPane makes a pane in which the agent has told about a session.
func reportingPane(t *testing.T, c *testClient, fake *fakeStarter, l api.Launch, agent, id string) (state.ID, *fakeTerm) {
	t.Helper()
	pane := c.space(l).Pane
	term := fake.next(t)
	term.front(pty.Process{Name: agent, Args: []string{agent}})
	term.print(t, "ready.")
	c.waitScreen(pane, "ready.") // the server has the program
	r := claudeReport(pane, id, 1)
	r.Source, r.Agent = "qcrew:"+agent, agent
	c.must(api.MethodPaneReportAgent, r, nil)
	return pane, term
}

// typedInto returns what has been typed into the panes of a restored session,
// in no order.
func typedInto(t *testing.T, s *testServer, fake *fakeStarter, panes int) []string {
	t.Helper()
	terms := make([]*fakeTerm, panes)
	for i := range terms {
		terms[i] = fake.next(t)
	}
	c, _ := s.attach(80, 24)
	testutil.WaitFor(t, deadline, "the starts", func() bool {
		return !slices.ContainsFunc(c.state().Panes, func(p api.Pane) bool { return p.Status != api.StatusRunning })
	})
	for _, p := range c.state().Panes {
		s.pane(p.ID).report([]byte("#")) // comes after whatever was typed
	}
	var typed []string
	for _, term := range terms {
		term.waitInput(t, "#")
		typed = append(typed, strings.TrimSuffix(term.typed(), "#"))
	}
	slices.Sort(typed)
	return typed
}

func TestAgentsContinueAfterARestart(t *testing.T) {
	quietShell(t)
	m := machine{t, t.TempDir()}
	s, fake := m.start()
	c, _ := s.attach(80, 24)
	reportingPane(t, c, fake, api.Launch{}, "claude", "id-one")
	reportingPane(t, c, fake, api.Launch{}, "claude", "id-one")
	reportingPane(t, c, fake, api.Launch{Command: []string{"codex", "--flag"}}, "codex", "id-two")
	reportingPane(t, c, fake, api.Launch{}, "claude", "--id-option")
	c.space(api.Launch{Command: []string{"claude"}}) // tells no session
	fake.next(t)
	s.stop()

	want := []string{"", "", "", "claude --resume id-one\r", "codex resume id-two\r"}
	for range 2 {
		s, fake = m.start()
		if got := typedInto(t, s, fake, 5); !slices.Equal(got, want) {
			t.Errorf("typed %q, want %q", got, want)
		}
		s.log.lacks(t, "id-one", "id-two", "id-option")
		s.stop()
	}

	// Off or unreadable, nothing is typed, and the sessions are kept.
	for _, value := range []string{"false", "maybe"} {
		k := newKeeper(t, "format: 1\nresume_agents: "+value+"\n")
		s, fake = m.start(func(o *Options) { o.ConfigFile = k.config })
		if got := typedInto(t, s, fake, 5); !slices.Equal(got, make([]string, 5)) {
			t.Errorf("%s: typed %q", value, got)
		}
		s.stop()
	}
	s, fake = m.start()
	if got := typedInto(t, s, fake, 5); !slices.Equal(got, want) {
		t.Errorf("typed %q, want %q", got, want)
	}
}

func TestAgentThatEndedBeforeARestart(t *testing.T) {
	quietShell(t)
	for _, shutdown := range []bool{false, true} {
		m := machine{t, t.TempDir()}
		s, fake := m.start(func(o *Options) { o.SaveEvery = time.Hour })
		c, _ := s.attach(80, 24)
		pane, term := reportingPane(t, c, fake, api.Launch{}, "claude", "id")
		term.front(shellJob)
		term.print(t, "$ ")
		testutil.WaitFor(t, deadline, "the end of the session", func() bool { return s.pane(pane).session() == nil })
		want := ""
		if shutdown { // which ends programs shortly before the server
			want = "claude --resume id\r"
			s.Interrupt()
		}
		s.stop()
		m.startAgain(nil, want)
	}
}

func TestAgentKeepsItsSessionWhileTheFolderIsMissing(t *testing.T) {
	quietShell(t)
	m := machine{t, t.TempDir()}
	s, fake := m.start()
	c, _ := s.attach(80, 24)
	folder := filepath.Join(t.TempDir(), "work")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	pane, _ := reportingPane(t, c, fake, api.Launch{Dir: folder}, "claude", "id")
	s.stop()
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	s, fake = m.start()
	c, _ = s.attach(80, 24)
	testutil.WaitFor(t, deadline, "the failure", func() bool { return c.state().Panes[0].Retry })
	s.stop()

	s, fake = m.start()
	c, _ = s.attach(80, 24)
	testutil.WaitFor(t, deadline, "the failure", func() bool { return c.state().Panes[0].Retry })
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	c.must(api.MethodPaneRetry, api.Target{ID: pane}, nil)
	term := fake.next(t)
	term.waitInput(t, "claude --resume id\r")
	if got := s.sessionOf(pane); got != "id" {
		t.Errorf("session %q", got)
	}
}

func TestRestoredAgentShowsNoSavedContents(t *testing.T) {
	quietShell(t)
	k := newKeeper(t, "format: 1\nsave_contents: true\n")
	m := machine{t, k.dir}
	s, fake := m.start(k.options)
	c, _ := s.attach(80, 24)
	agent, term := reportingPane(t, c, fake, api.Launch{}, "claude", "id")
	term.print(t, "old agent screen")
	c.waitScreen(agent, "old agent screen")
	plain := c.space(api.Launch{}).Pane
	fake.next(t).print(t, "old plain screen")
	c.waitScreen(plain, "old plain screen")
	s.stop()

	s, fake = m.start(k.options)
	typedInto(t, s, fake, 2)
	c, _ = s.attach(80, 24)
	if got := c.history(plain); !strings.Contains(got, "old plain screen") {
		t.Errorf("the plain pane shows %q", got)
	}
	if got := c.history(agent); strings.Contains(got, "old agent screen") {
		t.Errorf("the agent pane shows %q", got)
	}
}

// timed notes when programs are started.
type timed struct {
	*fakeStarter
	mu *sync.Mutex
	at *[]time.Time
}

func (s timed) Start(o pty.Options) (pty.Terminal, error) {
	s.mu.Lock()
	*s.at = append(*s.at, time.Now())
	s.mu.Unlock()
	return s.fakeStarter.Start(o)
}

// agents saves a session of n panes with an agent each.
func (m machine) agents(t *testing.T, n int) {
	t.Helper()
	s, fake := m.start()
	c, _ := s.attach(80, 24)
	for i := range n {
		reportingPane(t, c, fake, api.Launch{}, "claude", "id-"+string(rune('a'+i)))
	}
	s.stop()
}

func delayed(t *testing.T, ms string) func(*Options) {
	k := newKeeper(t, "format: 1\nresume_agents_delay_ms: "+ms+"\n")
	return func(o *Options) { o.ConfigFile = k.config }
}

// The delays are those of herdr (pending_agent_resume_spacing in
// src/app/agent_resume.rs, Apache-2.0, see THIRD_PARTY_NOTICES.md).
func TestPendingAgentResumeSpacing(t *testing.T) {
	quietShell(t)
	for ms, gap := range map[string]time.Duration{"100": 100 * time.Millisecond, "250": 250 * time.Millisecond, "0": 0} {
		m := machine{t, t.TempDir()}
		m.agents(t, 4)
		starter := timed{newFake(), &sync.Mutex{}, &[]time.Time{}}
		h := startHolder(t, starter, 0)
		h.dir = m.dir
		s := h.server(delayed(t, ms))
		typedInto(t, s, starter.fakeStarter, 4)
		starter.mu.Lock()
		at := *starter.at
		starter.mu.Unlock()
		for i := 1; i < len(at); i++ {
			if got := at[i].Sub(at[i-1]); got < gap {
				t.Errorf("%s ms: %v between two starts", ms, got)
			}
		}
		s.stop()
	}
}

func TestPauseBetweenAgentsHoldsNothingElseUp(t *testing.T) {
	quietShell(t)
	m := machine{t, t.TempDir()}
	m.agents(t, 2)
	s, fake := m.start()
	typedInto(t, s, fake, 2)
	c, _ := s.attach(80, 24)
	c.space(api.Launch{})
	fake.next(t)
	s.stop()

	s, fake = m.start(delayed(t, "60000"))
	fake.next(t) // one agent and the plain pane
	fake.next(t)
	c, _ = s.attach(80, 24) // the server has started
	testutil.WaitFor(t, deadline, "both", func() bool {
		return len(slices.DeleteFunc(c.state().Panes, func(p api.Pane) bool { return p.Status != api.StatusRunning })) == 2
	})
	s.stop() // while the other agent waits
	if len(fake.started) > 0 {
		t.Errorf("%d more programs", len(fake.started))
	}

	s, fake = m.start()
	if got, want := typedInto(t, s, fake, 3), []string{"", "claude --resume id-a\r", "claude --resume id-b\r"}; !slices.Equal(got, want) {
		t.Errorf("typed %q, want %q", got, want)
	}
}
