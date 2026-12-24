package agent

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	saved "github.com/castrowithcee/qatlas-crew/internal/state"
)

// Cases adapted from herdr (src/agent_resume.rs and src/terminal/state.rs,
// Apache-2.0, see THIRD_PARTY_NOTICES.md).

func report(agent, id, start string, seq uint64) SessionReport {
	return SessionReport{Source: "qcrew:" + agent, Agent: agent, ID: id, Start: start, Seq: seq}
}

var (
	claudeFront = Front{Agent: "claude", Other: true}
	codexFront  = Front{Agent: "codex", Other: true}
	shellFront  = Front{Own: true, Prompt: true}
)

// running returns a tracker with agent in front, and the time of the look.
func running(t *testing.T, f Front) (*Tracker, time.Time) {
	t.Helper()
	c := bundled(t)
	k, now := NewTracker(c), time.Now()
	k.Program(now, 1, f)
	return k, now
}

func sessionID(k *Tracker) string {
	if s := k.Session(); s != nil {
		return s.ID
	}
	return ""
}

func TestSessionReportChecks(t *testing.T) {
	good := report("claude", "id", "startup", 1)
	good.Path = filepath.Join(t.TempDir(), "s.jsonl")
	good.Resume = []string{"claude.cmd", "--resume", "id", "--model", "a b"}
	if err := good.Check(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*SessionReport){
		"no number":       func(r *SessionReport) { r.Seq = 0 },
		"state":           func(r *SessionReport) { r.State = "done" },
		"source":          func(r *SessionReport) { r.Source = "qcrew:codex" },
		"unknown agent":   func(r *SessionReport) { r.Source, r.Agent = "qcrew:x", "x" },
		"long id":         func(r *SessionReport) { r.ID = strings.Repeat("x", 513) },
		"control in id":   func(r *SessionReport) { r.ID = "a\x1b" },
		"relative path":   func(r *SessionReport) { r.Path = "s.jsonl" },
		"long path":       func(r *SessionReport) { r.Path += strings.Repeat("x", 4097) },
		"empty program":   func(r *SessionReport) { r.Resume = []string{""} },
		"path as program": func(r *SessionReport) { r.Resume = []string{"/usr/bin/claude"} },
		"windows path":    func(r *SessionReport) { r.Resume = []string{`C:\Program Files\a.exe`} },
		"spaced program":  func(r *SessionReport) { r.Resume = []string{"prime agent"} },
		"option first":    func(r *SessionReport) { r.Resume = []string{"-claude"} },
		"line break":      func(r *SessionReport) { r.Resume = []string{"claude", "bad\nline"} },
		"apostrophe":      func(r *SessionReport) { r.Resume = []string{"claude", "can's"} },
		"many arguments":  func(r *SessionReport) { r.Resume = strings.Split(strings.Repeat("a ", 64)+"a", " ") },
		"many bytes":      func(r *SessionReport) { r.Resume = []string{"claude", strings.Repeat("x", 8192)} },
	} {
		r := good
		change(&r)
		if r.Check() == nil {
			t.Errorf("%s passes", name)
		}
	}
	if CheckSession(&saved.AgentSession{Source: "qcrew:claude", Agent: "claude"}) == nil {
		t.Error("an empty session passes")
	}
}

func TestSessionReplacement(t *testing.T) {
	for agent, allowed := range map[string]map[string]bool{
		"claude": {"clear": true, "resume": true, "compact": true, "startup": false, "": false},
		"codex":  {"startup": true, "clear": true, "resume": true, "compact": true, "new": false},
		"qwen":   {"startup": true, "branch": true, "new": false},
		"grok":   {"new": true, "resume": false, "": false},
		"agy":    {"": true, "startup": false},
		"droid":  {"": false, "startup": false},
		"letta":  {"new": false, "resume": false},
	} {
		for start, want := range allowed {
			k, now := running(t, Front{Agent: agent, Other: true})
			k.Report(now, report(agent, "first", "startup", 20))
			k.Report(now, report(agent, "next", start, 21))
			if got := sessionID(k) == "next"; got != want {
				t.Errorf("%s %q: replaced %v, want %v", agent, start, got, want)
			}
		}
	}
}

func TestSessionReportOrderAndOwner(t *testing.T) {
	k, now := running(t, codexFront)
	k.Report(now, report("claude", "foreign", "startup", 1))
	if k.Session() != nil {
		t.Fatal("a report of another agent than the one in the pane was taken")
	}
	k.Report(now, report("codex", "first", "startup", 20))
	k.Report(now, report("codex", "older", "clear", 19))
	k.Report(now, report("codex", "again", "clear", 20))
	if got := sessionID(k); got != "first" {
		t.Fatalf("session %q", got)
	}
	// Another agent takes the pane over only with a known start.
	k.RestoreSession(&saved.AgentSession{Source: "qcrew:claude", Agent: "claude", ID: "waiting"})
	k.sessions.live = false
	k.Report(now, report("codex", "taken", "", 21))
	if got := sessionID(k); got != "waiting" {
		t.Fatalf("session %q", got)
	}
	k.Report(now, report("codex", "taken", "startup", 22))
	if got := sessionID(k); got != "taken" {
		t.Fatalf("session %q", got)
	}
}

func TestSessionState(t *testing.T) {
	k, now := running(t, claudeFront)
	r := report("claude", "id", "startup", 1)
	r.State = Blocked
	k.Report(now, r)
	if s := k.Status(); s.Agent != "claude" || s.State != Blocked {
		t.Fatalf("status %+v", s)
	}
	r = report("claude", "", "", 2)
	r.State = Working
	k.Report(now, r)
	if s := k.Status(); s.State != Working || sessionID(k) != "id" {
		t.Fatalf("status %+v, session %q", s, sessionID(k))
	}
}

func TestProcessExitClearsSession(t *testing.T) {
	k, now := running(t, claudeFront)
	r := report("claude", "", "startup", 20)
	r.Path = filepath.Join(t.TempDir(), "s.jsonl")
	k.Report(now, r)
	// A look that began before the report says nothing.
	k.Program(now.Add(-time.Millisecond), 2, shellFront)
	if k.Session() == nil {
		t.Fatal("a stale look dropped the session")
	}
	k.Program(now.Add(time.Second), 3, shellFront)
	if k.Session() != nil {
		t.Fatal("the session outlived its agent")
	}
	r.Seq = 21
	k.Report(now.Add(time.Second), r)
	if k.Session() != nil {
		t.Fatal("a delayed report brought the session back")
	}
}

func TestRestoredSession(t *testing.T) {
	saved := &saved.AgentSession{Source: "qcrew:claude", Agent: "claude", ID: "id"}
	c := bundled(t)

	// A program started anew: the session waits, until its agent has run.
	k, now := NewTracker(c), time.Now()
	k.RestoreSession(saved)
	k.Program(now, 1, shellFront)
	k.Program(now, 2, codexFront)
	k.Program(now, 3, shellFront)
	if k.Session() == nil {
		t.Fatal("a waiting session was dropped")
	}
	k.Program(now, 4, claudeFront)
	k.Program(now, 5, shellFront)
	if k.Session() != nil {
		t.Fatal("the session outlived its agent")
	}

	// A continued program: the agent ended during the change of server.
	k = NewTracker(c)
	k.RestoreSession(saved)
	k.ContinueSession()
	k.Program(now, 1, Front{Other: true})
	if k.Session() == nil {
		t.Fatal("dropped while nothing is certain")
	}
	k.Program(now, 2, shellFront)
	if k.Session() != nil {
		t.Fatal("the session outlived its agent")
	}
}

func TestGrokDoesNotTakeOverAPane(t *testing.T) {
	for agent, want := range map[string]string{"grok": "old", "codex": "new"} {
		k, now := running(t, Front{Agent: agent, Other: true})
		k.RestoreSession(&saved.AgentSession{Source: "qcrew:claude", Agent: "claude", ID: "old"})
		k.Report(now, report(agent, "new", "new", 1))
		if got := sessionID(k); got != want {
			t.Errorf("%s: session %q, want %q", agent, got, want)
		}
	}
}
