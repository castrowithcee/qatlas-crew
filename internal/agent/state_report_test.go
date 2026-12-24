package agent

import (
	"testing"

	saved "github.com/castrowithcee/qatlas-crew/internal/state"
)

func stated(agent, id string, state State, seq uint64) SessionReport {
	r := report(agent, id, "", seq)
	r.State = state
	return r
}

func TestStateReportKeepsTheSession(t *testing.T) {
	for agent, replaces := range map[string]bool{"kimi": false, "mastracode": true} {
		k, now := running(t, Front{Agent: agent, Other: true})
		k.Report(now, report(agent, "first", "startup", 1))
		k.Report(now, stated(agent, "first", Working, 2))
		k.Report(now, stated(agent, "other", Blocked, 3))
		if k.Status().State != Blocked || sessionID(k) != "first" {
			t.Errorf("%s: %+v, session %q", agent, k.Status(), sessionID(k))
		}
		k.Report(now, report(agent, "next", "startup", 4))
		if got := sessionID(k) == "next"; got != replaces || k.Status().State != Blocked {
			t.Errorf("%s: replaced %v, %+v", agent, got, k.Status())
		}
	}
}

func TestStateReportOfARestoredSession(t *testing.T) {
	// MastraCode: its first state names the session that runs now.
	k, now := running(t, Front{Agent: "mastracode", Other: true})
	k.RestoreSession(&saved.AgentSession{Source: "qcrew:mastracode", Agent: "mastracode", ID: "old"})
	k.Report(now, stated("mastracode", "now", Working, 1))
	if sessionID(k) != "now" {
		t.Errorf("session %q", sessionID(k))
	}
	// A state with a session takes the pane over from another agent.
	k, now = running(t, Front{Agent: "kimi", Other: true})
	k.RestoreSession(&saved.AgentSession{Source: "qcrew:claude", Agent: "claude", ID: "old"})
	k.Report(now, stated("kimi", "new", Working, 1))
	if sessionID(k) != "new" || k.Status().State != Working {
		t.Errorf("%+v, session %q", k.Status(), sessionID(k))
	}
}

func TestHookStatesWinOverAVisibleQuestion(t *testing.T) {
	for agent, want := range map[string]State{"kimi": Working, "pi": Working, "omp": Working,
		"opencode": Working, "kilo": Working, "claude": Blocked} {
		s := play(t)
		s.front = Front{Agent: agent, Other: true}
		s.run(startupGrace + tickAgent)
		s.tr.Screen(s.now, s.seq, Explain{Agent: agent, State: Blocked, VisibleBlocker: true})
		s.tr.SetIntegration(&Report{Agent: agent, State: Working})
		s.want(agent, want)
	}
}

func TestStateEndsWithMastraCode(t *testing.T) {
	front := Front{Agent: "mastracode", Other: true}
	k, now := running(t, front)
	k.Report(now, stated("mastracode", "a", Working, 1))
	if s := k.Status(); s.Agent != "mastracode" || s.State != Working {
		t.Fatalf("%+v", s)
	}
	k.Program(now.Add(1), 2, shellFront)
	if s := k.Status(); s.State != Idle || k.Session() != nil {
		t.Errorf("after the end: %+v", s)
	}
	k.Report(now.Add(1), stated("mastracode", "a", Working, 2))
	if s := k.Status(); s.State != Idle {
		t.Errorf("a late report: %+v", s)
	}
	k.Program(now.Add(2), 3, front)
	k.Report(now.Add(2), stated("mastracode", "b", Blocked, 1))
	k.Program(now.Add(3), 4, claudeFront)
	if s := k.Status(); s.Agent != "claude" || s.State == Blocked {
		t.Errorf("another agent: %+v", s)
	}
}

// The reasons for a start follow those of herdr.
func TestPluginAgentsReplaceTheirSession(t *testing.T) {
	for agent, starts := range map[string]map[string]bool{
		"pi":     {"new": true, "resume": true, "fork": true, "startup": false, "reload": false, "": false},
		"omp":    {"startup": true, "new": true, "resume": true, "fork": true, "": false},
		"hermes": {"startup": true, "new": true, "resume": true, "fork": false, "": false},
	} {
		for start, replaces := range starts {
			k, now := running(t, Front{Agent: agent, Other: true})
			k.Report(now, report(agent, "first", "startup", 1))
			k.Report(now, report(agent, "next", start, 2))
			if got := sessionID(k) == "next"; got != replaces {
				t.Errorf("%s %q: replaced %v", agent, start, got)
			}
		}
	}
}

// The selection in the TUI of OpenCode moves the pane to a session. What
// another one does is a client attached to the same server.
func TestOpenCodeSelectionOwnsThePane(t *testing.T) {
	k, now := running(t, Front{Agent: "opencode", Other: true})
	k.Report(now, report("opencode", "a", "select", 1))
	for i, start := range []string{"", "new", "resume"} {
		k.Report(now, report("opencode", "attached", start, uint64(2+i)))
	}
	k.Report(now, stated("opencode", "attached", Blocked, 5))
	if got := sessionID(k); got != "a" || k.Status().State == Blocked {
		t.Errorf("another session: %q %s", got, k.Status().State)
	}
	k.Report(now, report("opencode", "b", "select", 6))
	k.Report(now, stated("opencode", "b", Blocked, 7))
	if got := sessionID(k); got != "b" || k.Status().State != Blocked {
		t.Errorf("selection: %q %s", got, k.Status().State)
	}
}

func TestKiloKeepsItsSessionAndTakesTheState(t *testing.T) {
	k, now := running(t, Front{Agent: "kilo", Other: true})
	k.Report(now, report("kilo", "a", "startup", 1))
	k.Report(now, report("kilo", "b", "startup", 2))
	k.Report(now, stated("kilo", "b", Working, 3))
	if got := sessionID(k); got != "a" || k.Status().State != Working {
		t.Errorf("%q %s", got, k.Status().State)
	}
}
