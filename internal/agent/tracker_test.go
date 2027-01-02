package agent

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// scene drives a tracker with an artificial clock, the way the server does.
type scene struct {
	t   *testing.T
	c   *Catalog
	tr  *Tracker
	now time.Time
	seq uint64

	front Front
	// places tells where the processes outside the foreground are. Any other
	// one is gone. asked counts the questions for it.
	places map[pty.ProcessID]pty.Place
	asked  int
	in     Input
	// eval replaces the rules if set.
	eval func(Input) Explain

	scans int
	looks int      // at the foreground
	log   []string // every change as "seconds status"
	start time.Time
}

func newScene(t *testing.T) *scene {
	c := bundled(t)
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	return &scene{t: t, c: c, tr: NewTracker(c), now: now, start: now}
}

// show changes the screen.
func (s *scene) show(in Input) { s.in = in; s.seq++ }

// tick looks once and moves the clock to the next look.
func (s *scene) tick() {
	before := s.tr.Status()
	if s.tr.NeedsProgram(s.now, s.seq) {
		s.look()
	}
	needed := s.tr.NeedsScreen(s.now, s.seq)
	var ex Explain
	if needed {
		s.scans++
		if s.eval != nil {
			ex = s.eval(s.in)
		} else {
			ex = s.c.Evaluate(s.tr.Detected(), s.in)
		}
	}
	if s.tr.EndsWork(s.now, ex) {
		s.look()
	}
	if needed {
		s.tr.Screen(s.now, s.seq, ex)
	} else {
		s.tr.Confirm(s.now)
	}
	if st := s.tr.Status(); st.Agent != before.Agent || st.State != before.State {
		s.log = append(s.log, fmt.Sprintf("%.1f %s", s.now.Sub(s.start).Seconds(), st.State))
	}
	s.now = s.now.Add(s.tr.Wait())
}

// look takes a look at the foreground.
func (s *scene) look() {
	s.looks++
	f := s.front
	if id := s.tr.Missing(f); id != (pty.ProcessID{}) {
		s.asked++
		f.Process, f.Place = id, pty.Gone
		if place, ok := s.places[id]; ok {
			f.Place = place
		}
	}
	s.tr.Program(s.now, s.seq, f)
}

func (s *scene) run(d time.Duration) {
	for end := s.now.Add(d); s.now.Before(end); {
		s.tick()
	}
}

func (s *scene) want(agent string, state State) {
	s.t.Helper()
	if got := s.tr.Status(); got.Agent != agent || got.State != state {
		s.t.Fatalf("after %s: status %+v, want %s %s\n%s", s.now.Sub(s.start), got, agent, state, strings.Join(s.log, "\n"))
	}
}

// states returns the changes without their times.
func (s *scene) states() string {
	var out []string
	for _, l := range s.log {
		out = append(out, l[strings.IndexByte(l, ' ')+1:])
	}
	return strings.Join(out, " ")
}

// play uses text such as "working" as the screen and its state. A trailing "!"
// marks visible evidence.
func play(t *testing.T) *scene {
	s := newScene(t)
	s.eval = func(in Input) Explain {
		state, visible := strings.CutSuffix(in.Screen, "!")
		ex := Explain{Agent: s.tr.Detected(), State: State(state)}
		ex.VisibleIdle, ex.VisibleBlocker = visible && ex.State == Idle, visible && ex.State == Blocked
		ex.SkipStateUpdate = state == "skip"
		return ex
	}
	s.front = Front{Agent: "claude", Other: true}
	s.show(Input{Screen: "idle"})
	s.run(startupGrace + tickAgent)
	s.want("claude", Idle)
	return s
}

func (s *scene) screen(text string) { s.show(Input{Screen: text}) }

type recorded struct {
	at    time.Duration
	state State // what the rules see
	in    Input
}

var recordedHead = regexp.MustCompile(`^(\d+\.\d) (\w+) title=(".*") progress=(".*")$`)

// readRecording reads the screens of a real session of an agent, recorded
// with an invented account, model and project.
func readRecording(t *testing.T, name string) (out []recorded) {
	t.Helper()
	data, err := os.ReadFile("testdata/recorded/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range strings.Split("\n"+string(data), "\n=== ")[1:] {
		head, screen, _ := strings.Cut(part, "\n")
		m := recordedHead.FindStringSubmatch(head)
		if m == nil {
			t.Fatalf("%s: bad head %q", name, head)
		}
		sec, _ := strconv.ParseFloat(m[1], 64)
		title, _ := strconv.Unquote(m[3])
		progress, _ := strconv.Unquote(m[4])
		out = append(out, recorded{time.Duration(sec * float64(time.Second)), State(m[2]),
			Input{Screen: screen, OSCTitle: title, OSCProgress: progress}})
	}
	return out
}

// TestRecordedSessions plays a task that asks for permission once: the agent
// starts, works, asks, works on and is done.
func TestRecordedSessions(t *testing.T) {
	for _, agent := range []string{"claude", "codex"} {
		for _, flicker := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s flicker=%v", agent, flicker), func(t *testing.T) {
				frames := readRecording(t, agent)
				s := newScene(t)
				s.front = Front{Agent: agent, Other: true}
				for i, f := range frames {
					if ex := s.c.Evaluate(agent, f.in); ex.State != f.state {
						t.Fatalf("%s: the rules see %s, want %s", f.at, ex.State, f.state)
					}
					s.show(f.in)
					next := f.at + time.Second
					if i+1 < len(frames) {
						next = frames[i+1].at
					}
					until := s.start.Add(next)
					if flicker && f.at > startupGrace && next-f.at >= 3*tickAgent {
						// Between two looks the agent has cleared the screen and
						// drawn only half of it.
						s.run(tickAgent)
						s.show(Input{Screen: "\n\n  half a scr"})
						s.run(2 * tickConfirm)
						s.show(f.in)
					}
					for s.now.Before(until) {
						s.tick()
					}
				}
				if got, want := s.states(), "unknown idle working blocked working idle"; got != want {
					t.Errorf("states %s\nwant   %s\n%s", got, want, strings.Join(s.log, "\n"))
				}
				if st := s.tr.Status(); st.Finished != 1 {
					t.Errorf("finished %d times, want once, which is what makes it done", st.Finished)
				}
			})
		}
	}
}

func TestIdleIsHeld(t *testing.T) {
	s := play(t)
	for _, from := range []State{Working, Blocked} {
		s.screen(string(from))
		s.run(tickAgent)
		s.want("claude", from)
		for range 5 {
			s.screen("idle") // no visible sign: could be a redraw
			s.run(3 * tickConfirm)
			s.want("claude", from)
			s.screen(string(from))
			s.run(tickAgent)
			s.want("claude", from)
		}
	}
	s.screen("idle")
	from := s.now
	for s.tr.Status().State != Idle {
		s.tick()
	}
	if d := s.now.Sub(from); d > confirmLimit {
		t.Errorf("came to rest after %s", d)
	}

	// The time limit holds even if the looks come late.
	s.screen("working")
	s.run(tickAgent)
	s.screen("idle")
	s.tick()
	s.now = s.now.Add(confirmLimit)
	s.tick()
	s.want("claude", Idle)

	// Visible evidence needs no confirmation.
	for _, next := range []string{"idle!", "blocked!", "working", "blocked", "working"} {
		s.screen("working")
		s.run(tickAgent)
		s.screen(next)
		s.tick()
		s.want("claude", State(strings.TrimSuffix(next, "!")))
	}
}

func TestFinished(t *testing.T) {
	s := play(t)
	if n := s.tr.Status().Finished; n != 0 {
		t.Errorf("an agent that never worked is finished %d times", n)
	}
	for i, state := range []string{"working", "blocked", "working"} {
		s.screen(state)
		s.run(tickAgent)
		s.screen("idle!")
		s.run(tickAgent)
		if n := s.tr.Status().Finished; n != uint64(i+1) {
			t.Errorf("finished %d times after %d", n, i+1)
		}
	}
}

func TestUnchangedScreenIsSkipped(t *testing.T) {
	s := play(t)
	before := s.scans
	s.run(time.Minute)
	if s.scans != before {
		t.Errorf("%d scans without output", s.scans-before)
	}
	s.screen("working")
	s.run(time.Second)
	if s.scans != before+1 {
		t.Errorf("%d scans for one output", s.scans-before)
	}
}

func TestSkippedView(t *testing.T) {
	s := play(t)
	s.screen("working")
	s.run(tickAgent)
	s.screen("skip") // such as a transcript
	s.run(5 * time.Second)
	s.want("claude", Working)
}

func TestStartupGrace(t *testing.T) {
	s := newScene(t)
	s.front = Front{Agent: "claude", Other: true}
	s.eval = func(Input) Explain { return Explain{Agent: "claude", State: Working} }
	s.run(startupGrace - tickAgent)
	s.want("claude", Unknown)
	if s.scans != 0 {
		t.Errorf("%d scans while the agent starts", s.scans)
	}
	s.run(2 * tickAgent)
	s.want("claude", Working)
}

func TestAgentEnds(t *testing.T) {
	s := play(t)
	s.screen("working")
	s.run(tickAgent)
	s.front = Front{Own: true, Prompt: true}
	s.screen("$ ")
	s.now = s.now.Add(probeAgent)
	s.tick()
	s.want("claude", Idle) // whoever waits for the end of the work sees it
	if n := s.tr.Status().Finished; n != 1 {
		t.Errorf("finished %d times", n)
	}
	s.tick()
	s.want("", Unknown)
}

// An agent may print its last output before it shows among the programs, since
// the list of these can be a little older than the output.
func TestSilentAgentIsFound(t *testing.T) {
	s := newScene(t)
	s.front = Front{Own: true}
	s.show(Input{Screen: "ready"})
	s.tick()
	s.want("", Unknown)
	s.front = Front{Agent: "claude", Own: true}
	s.run(3 * time.Second)
	if got := s.tr.Status().Agent; got != "claude" {
		t.Errorf("the silent agent is %q", got)
	}
}

// Without an agent a pane at rest is looked at once more after each output, and
// then no longer.
func TestRestingPaneIsLeftAlone(t *testing.T) {
	s := newScene(t)
	s.front = Front{Own: true, Prompt: true}
	for range 2 {
		s.show(Input{Screen: "$ "})
		before := s.looks
		s.run(time.Minute)
		if n := s.looks - before; n != 2 {
			t.Errorf("%d looks at the programs, want 2", n)
		}
	}
}

func TestOtherProgramInFront(t *testing.T) {
	s := play(t)
	s.front = Front{Other: true} // the agent runs something in the foreground
	looks := 0
	for s.tr.Status().Agent != "" {
		s.show(s.in)
		s.now = s.now.Add(probeAgent)
		s.tick()
		if looks++; looks > maxMisses {
			break
		}
	}
	if looks != maxMisses {
		t.Errorf("given up after %d looks, want %d", looks, maxMisses)
	}

	s = play(t)
	for range 3 * maxMisses { // now and then it is not the agent
		s.front = Front{Other: true}
		s.show(s.in)
		s.now = s.now.Add(probeAgent)
		s.tick()
		s.front = Front{Agent: "claude", Other: true}
		s.show(s.in)
		s.now = s.now.Add(probeAgent)
		s.tick()
		s.want("claude", Idle)
	}
}

func TestAnotherAgent(t *testing.T) {
	s := play(t)
	s.screen("working")
	s.run(tickAgent)
	forgotten := false
	s.front = Front{Agent: "codex", Other: true}
	s.now = s.now.Add(probeStale)
	if s.tr.NeedsProgram(s.now, s.seq) {
		forgotten = s.tr.Program(s.now, s.seq, s.front)
	}
	if !forgotten {
		t.Error("the title of the last agent is kept")
	}
	s.want("codex", Unknown)
	s.tr.Screen(s.now, s.seq, Explain{Agent: "claude", State: Blocked}) // a late result
	s.want("codex", Unknown)
}

func TestSelfReport(t *testing.T) {
	s := play(t)
	report := func(agent string, state State) { s.tr.SetSelf(s.now, &Report{Agent: agent, State: state}) }
	report("claude-code", Blocked)
	s.want("claude", Blocked)
	s.screen("working")
	s.run(time.Second)
	s.want("claude", Blocked) // wins over the screen
	s.tr.SetSelf(s.now, nil)
	s.want("claude", Working) // the screen was followed all along
	report("", Idle)
	s.want("claude", Idle)

	// A program that is no known agent is followed until the shell is back.
	s.tr = NewTracker(s.c)
	s.front = Front{Other: true}
	report("example-tool", Working)
	s.want(OtherAgent, Working)
	s.run(time.Minute)
	s.want(OtherAgent, Working)
	s.front = Front{Own: true, Prompt: true}
	s.run(2 * probeStale)
	s.want("", Unknown)

	// A look that began before the report does not end it.
	began := s.now
	s.now = s.now.Add(time.Millisecond)
	report("codex", Working)
	s.tr.Program(began, s.seq, s.front)
	s.want("codex", Working)
}

func TestIntegration(t *testing.T) {
	s := play(t)
	s.screen("working")
	s.run(tickAgent)
	s.tr.SetIntegration(&Report{Agent: "claude", State: Idle})
	s.want("claude", Idle) // wins over the screen
	s.screen("blocked!")
	s.run(tickAgent)
	s.want("claude", Blocked) // but not over a visible question
	s.tr.SetSelf(s.now, &Report{State: Working})
	s.want("claude", Working) // and the program itself wins over both
	s.tr.SetSelf(s.now, nil)
	s.tr.SetIntegration(nil)
	s.want("claude", Blocked)

	s.tr.SetIntegration(&Report{Agent: "claude", State: Working})
	s.front = Front{Agent: "codex", Other: true}
	s.run(2 * probeStale)
	if s.tr.Detected() != "codex" || s.tr.Status().State == Working {
		t.Errorf("the integration outlives its agent: %+v", s.tr.Status())
	}
}

// An agent without rules is known, and idle once it has started.
func TestAgentWithoutRules(t *testing.T) {
	s := newScene(t)
	s.front = Front{Agent: "omp", Other: true}
	s.show(Input{Screen: "anything"})
	s.run(startupGrace + tickAgent)
	s.want("omp", Idle)
	if s.states() != "unknown idle" {
		t.Errorf("states %s", s.states())
	}
}

// That nothing shows the work of an agent does not say that it rests.
func TestRestingNeedsASign(t *testing.T) {
	c := bundled(t)
	k, now := NewTracker(c), time.Now()
	k.Program(now, 1, claudeFront)
	for name, tc := range map[string]struct {
		ex   Explain
		want bool
	}{
		"a sign of rest": {Explain{Agent: "claude", State: Idle, VisibleIdle: true}, true},
		"no sign":        {Explain{Agent: "claude", State: Idle}, false},
		"work":           {Explain{Agent: "claude", State: Working, VisibleWorking: true}, false},
	} {
		k.screen = Explain{State: Unknown}
		k.Screen(now, 2, tc.ex)
		if got := k.Resting(); got != tc.want {
			t.Errorf("%s: resting %v", name, got)
		}
	}
	k.SetSelf(now, &Report{State: Idle})
	if !k.Resting() {
		t.Error("the agent says itself that it rests")
	}
}
