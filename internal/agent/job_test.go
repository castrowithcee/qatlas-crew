package agent

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// Unless they say otherwise, the cases for an agent behind the foreground are
// those of herdr (src/pane/background_agent.rs and held_agent in src/pane.rs),
// and the ones about finished work the completion_guard tests of
// src/app/actions.rs, Apache-2.0, see THIRD_PARTY_NOTICES.md.

var (
	agentID = pty.ProcessID{PID: 21, Start: 7000}
	inFront = Front{Agent: "claude", Other: true, Process: agentID}
)

// working returns an agent at work whose process is known.
func working(t *testing.T) *scene {
	s := play(t)
	s.front = inFront
	s.screen("working")
	s.run(2 * probeAgent)
	s.want("claude", Working)
	return s
}

// suspend stops the agent: the shell is in front and prints its prompt.
func (s *scene) suspend() {
	s.places = map[pty.ProcessID]pty.Place{agentID: pty.Behind}
	s.front = shellFront
	s.screen("idle")
}

func (s *scene) wantFinished(n uint64) {
	s.t.Helper()
	if got := s.tr.Status().Finished; got != n {
		s.t.Errorf("finished %d times, want %d", got, n)
	}
}

// wantEnd checks that the agent goes within d, showing its rest before.
func (s *scene) wantEnd(d time.Duration) {
	s.t.Helper()
	rested := false
	for end := s.now.Add(d); s.tr.Status().Agent != ""; {
		if !s.now.Before(end) {
			s.t.Fatalf("still there after %s: %+v", d, s.tr.Status())
		}
		s.tick()
		rested = rested || s.tr.Status() == Status{Agent: "claude", State: Idle, Finished: s.tr.Status().Finished}
	}
	if !rested {
		s.t.Error("went without a rest")
	}
}

func TestSuspendCommandAndResume(t *testing.T) {
	for _, idle := range []string{"idle", "idle!"} { // what the rules see in the prompt of the shell
		s := working(t)
		changes := len(s.log)
		s.suspend()
		s.screen(idle)
		s.run(5 * maxMisses * probeAgent)
		s.want("claude", Working)
		if !s.tr.Behind() {
			t.Error("not behind")
		}
		s.front = Front{Other: true} // a command
		for range 2 * maxMisses {
			s.screen("blocked!")
			s.run(probeAgent)
		}
		s.front = Front{} // its first process has ended, so it cannot be determined
		s.run(2 * maxMisses * probeStale)
		s.want("claude", Working)

		s.front = inFront
		s.screen("working")
		s.run(2 * probeAgent)
		if s.tr.Behind() {
			t.Error("still behind")
		}
		s.want("claude", Working)
		s.wantFinished(0)
		if len(s.log) != changes {
			t.Errorf("changes while stopped: %v", s.log[changes:])
		}

		s.screen("idle!")
		s.run(tickAgent)
		s.wantFinished(1)
		s.front, s.places = shellFront, nil
		s.screen("$ ")
		s.wantEnd(2 * probeAgent)
	}
}

// Not from herdr: an agent that draws nothing on its return comes to rest, but
// that is no work done.
func TestResumeWithoutDrawing(t *testing.T) {
	s := working(t)
	s.suspend()
	s.run(2 * probeAgent)
	s.front = inFront
	s.screen("idle")
	s.run(3 * probeAgent)
	s.want("claude", Idle)
	s.wantFinished(0)
	s.screen("working")
	s.run(tickAgent)
	s.screen("idle!")
	s.run(tickAgent)
	s.wantFinished(1)
}

func TestAgentEndsWhileSuspended(t *testing.T) {
	for _, front := range []Front{shellFront, {Other: true}} {
		s := working(t)
		s.suspend()
		s.run(2 * probeAgent)
		s.front = front
		s.run(probeStale)
		s.want("claude", Working)
		s.places = nil
		s.wantEnd(2 * probeStale)
	}
}

func TestSameAgentInFrontOfASuspendedOne(t *testing.T) {
	for _, id := range []pty.ProcessID{{PID: 31, Start: 9000}, {PID: agentID.PID, Start: 9000}} {
		s := working(t)
		s.suspend()
		s.run(2 * probeAgent)
		s.front.Agent, s.front.Process = "claude", id
		s.screen("idle")
		for s.tr.Status().State != Idle {
			s.tick()
		}
		s.tick()
		s.want("claude", Unknown) // a new run
		if s.tr.Behind() {
			t.Error("still behind")
		}
	}
}

func TestWhichAgentsAreHeld(t *testing.T) {
	behind := map[pty.ProcessID]pty.Place{agentID: pty.Behind}
	for _, tt := range []struct {
		name    string
		process pty.ProcessID
		places  map[pty.ProcessID]pty.Place
		held    bool
	}{
		{"alive behind the shell", agentID, behind, true},
		{"ended in front", agentID, nil, false},
		{"without a start", pty.ProcessID{}, behind, false},
	} {
		s := working(t)
		s.front.Process = tt.process
		s.run(2 * probeStale)
		if s.asked != 0 {
			t.Errorf("%s: asked %d times while the agent was in front", tt.name, s.asked)
		}
		s.front, s.places = shellFront, tt.places
		s.run(3 * probeStale)
		if held := s.tr.Status().Agent != ""; held != tt.held {
			t.Errorf("%s: held %v", tt.name, held)
		}
	}

	// In the foreground, but not recognized: the process runs something else.
	s := working(t)
	s.front, s.places = Front{Other: true}, map[pty.ProcessID]pty.Place{agentID: pty.Front}
	s.run((maxMisses + 1) * probeStale)
	s.want("", Unknown)

	// The latest process of the agent counts.
	s = working(t)
	next := pty.ProcessID{PID: agentID.PID, Start: 9000}
	s.front.Process = next
	s.run(2 * probeStale)
	s.front, s.places = shellFront, map[pty.ProcessID]pty.Place{next: pty.Behind}
	s.run(3 * probeStale)
	s.want("claude", Working)

	// Another agent takes the pane over.
	s.front = Front{Agent: "codex", Other: true, Process: pty.ProcessID{PID: 40, Start: 1}}
	s.run(2 * probeStale)
	if s.tr.Status().Agent != "codex" || s.tr.Behind() {
		t.Errorf("another agent: %+v", s.tr.Status())
	}
}

// Not from herdr: what programs report about themselves while the agent is
// behind is not about it.
func TestSelfReportsWhileSuspended(t *testing.T) {
	s := working(t)
	s.tr.SetSelf(s.now, &Report{Agent: "claude-code", State: Blocked})
	s.suspend()
	s.run(2 * probeStale)
	s.want("claude", Blocked)
	s.front = Front{Other: true}
	for _, state := range []State{Working, Idle, Working} {
		s.tr.SetSelf(s.now, &Report{Agent: "example-tool", State: state})
		s.run(2 * probeStale)
		s.want("claude", Blocked)
	}
	s.front = shellFront
	s.run(2 * probeStale)
	s.front = inFront
	s.run(2 * probeStale)
	s.want("claude", Blocked)
	s.wantFinished(0)

	// The report goes with the agent.
	s.suspend()
	s.run(2 * probeStale)
	s.front = Front{Agent: "codex", Other: true}
	s.run(2 * probeStale)
	if st := s.tr.Status(); st.Agent != "codex" || st.State == Blocked {
		t.Errorf("another agent: %+v", st)
	}
}

func TestWhatCountsAsFinished(t *testing.T) {
	for _, tt := range []struct {
		name     string
		screens  []string
		finished uint64
	}{
		{"unknown to idle", []string{"unknown", "idle!"}, 0},
		{"first work without prior idle", []string{"working", "idle!"}, 1},
		{"first work can pause for permission", []string{"working", "blocked!", "idle!"}, 1},
		{"startup trust", []string{"blocked!", "idle!"}, 0},
		{"startup trust without a visible rest", []string{"blocked!", "idle"}, 0},
		{"normal turn", []string{"idle!", "working", "idle!"}, 1},
		{"question after the start", []string{"blocked!", "idle!", "blocked!", "idle!"}, 1},
	} {
		s := play(t)
		s.front = Front{Agent: "codex", Other: true}
		s.screen(tt.screens[0])
		s.run(2*probeStale + startupGrace)
		for _, screen := range tt.screens[1:] {
			s.screen(screen)
			s.run(2 * confirmLimit)
		}
		s.want("codex", Idle)
		if got := s.tr.Status().Finished; got != tt.finished {
			t.Errorf("%s: finished %d times", tt.name, got)
		}
	}

	// Not from herdr: whoever does not trust the folder ends the agent.
	s := play(t)
	s.front = Front{Agent: "codex", Other: true}
	s.screen("blocked!")
	s.run(2*probeStale + startupGrace)
	s.front = shellFront
	s.run(2 * probeStale)
	s.want("", Unknown)
	s.wantFinished(0)
}
