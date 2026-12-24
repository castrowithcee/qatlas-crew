package agent

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	saved "github.com/castrowithcee/qatlas-crew/internal/state"
)

// The rules for the sessions agents report follow herdr (src/agent_resume.rs,
// src/terminal/state.rs and their tests, Apache-2.0, see
// THIRD_PARTY_NOTICES.md).

const (
	maxSessionID   = 512
	maxSessionPath = 4096
	maxResumeArgs  = 64
	maxResumeBytes = 8192

	// sourcePrefix and the id of the agent make the source of its integration.
	sourcePrefix = "qcrew:"
)

// replacingStarts are the agents with an integration, each with the reasons
// for a start that let a new session replace the one of the pane. Any other
// start with another session is taken for a subagent or a nested run.
var replacingStarts = map[string][]string{
	"claude":   {"clear", "resume", "compact"},
	"codex":    {"startup", "clear", "resume", "compact"},
	"copilot":  nil,
	"devin":    nil,
	"droid":    nil,
	"qodercli": nil,
	"qwen":     {"startup", "clear", "resume", "compact", "branch"},
	"cursor":   nil,
	"agy":      {""}, // Antigravity gives no reason
	"grok":     {"new"},
	"letta":    nil,
	"pi":       {"new", "resume", "fork"},
	"omp":      {"startup", "new", "resume", "fork"},
	"hermes":   {"startup", "new", "resume"},
	"kimi":     nil,
	// OpenCode names the session the user has picked in its TUI.
	"opencode": {"select"},
	"kilo":     nil,
	// MastraCode names every start "startup".
	"mastracode": {"startup"},
}

// knownStarts are the reasons for a start that may take a pane over from the
// session of another agent.
var knownStarts = []string{"startup", "clear", "resume", "compact", "new", "fork", "select"}

// SessionReport is what an integration reports.
type SessionReport struct {
	Source, Agent string
	ID, Path      string // of the session, either may be empty
	Seq           uint64 // grows with every report of a source
	Start         string // why the session started, such as "clear"
	State         State  // empty to report none
	Resume        []string
}

// session returns the session the report is about, nil for none.
func (r *SessionReport) session() *saved.AgentSession {
	if r.ID == "" && r.Path == "" && len(r.Resume) == 0 {
		return nil
	}
	return &saved.AgentSession{Source: r.Source, Agent: r.Agent, ID: r.ID, Path: r.Path, Resume: slices.Clone(r.Resume)}
}

// Check reports what is wrong with a report. Its errors quote nothing of it.
func (r *SessionReport) Check() error {
	switch {
	case r.Seq == 0:
		return errors.New("the sequence number starts at 1")
	case r.State != "" && r.State != Working && r.State != Blocked && r.State != Idle:
		return errors.New("the state is working, blocked or idle")
	}
	if err := checkSource(r.Source, r.Agent); err != nil {
		return err
	}
	return checkRef(r.ID, r.Path, r.Resume)
}

// CheckSession applies to a saved session what applies to a reported one.
func CheckSession(s *saved.AgentSession) error {
	if err := checkSource(s.Source, s.Agent); err != nil {
		return err
	}
	if s.ID == "" && s.Path == "" && len(s.Resume) == 0 {
		return errors.New("the session is empty")
	}
	return checkRef(s.ID, s.Path, s.Resume)
}

func checkSource(source, agent string) error {
	if _, ok := replacingStarts[agent]; !ok || source != sourcePrefix+agent {
		return errors.New("unknown source or agent")
	}
	return nil
}

func checkRef(id, path string, resume []string) error {
	switch {
	case len(id) > maxSessionID || hasControl(id):
		return fmt.Errorf("the session id has at most %d bytes and no control characters", maxSessionID)
	case path != "" && (len(path) > maxSessionPath || hasControl(path) || !filepath.IsAbs(path)):
		return fmt.Errorf("the session path is absolute, at most %d bytes and without control characters", maxSessionPath)
	case len(resume) > 0:
		return checkResume(resume)
	}
	return nil
}

func hasControl(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }

// checkResume: restoring types the command into the shell of the pane, so the
// program must be a bare name, and shells disagree on how to quote an
// apostrophe.
func checkResume(argv []string) error {
	size := 0
	for _, a := range argv {
		size += len(a)
		if hasControl(a) || strings.Contains(a, "'") {
			return errors.New("the resume command has no control characters and no apostrophes")
		}
	}
	if len(argv) > maxResumeArgs || size > maxResumeBytes {
		return fmt.Errorf("the resume command has at most %d arguments and %d bytes", maxResumeArgs, maxResumeBytes)
	}
	name := argv[0]
	if name == "" || name[0] == '-' || strings.ContainsFunc(name, func(r rune) bool {
		return !strings.ContainsRune("_-.", r) && (r > unicode.MaxASCII || !unicode.IsLetter(r) && !unicode.IsDigit(r))
	}) {
		return errors.New("the resume command starts with a plain program name, not a path")
	}
	return nil
}

// sessionKeeper is the session part of a Tracker.
type sessionKeeper struct {
	current *saved.AgentSession
	// live means the agent of the session is supposed to run, so that the
	// session goes once it turns out that it does not. A restored session
	// whose program was started anew waits instead.
	live bool
	// ended is the session that went last, and endedAt when.
	ended    *saved.AgentSession
	endedAt  time.Time
	seqs     map[string]uint64 // last number of each source
	reported time.Time         // of the last report
}

// Running reports whether the agent is the one in the pane.
func (t *Tracker) Running(agent string) bool { return t.agent == agent && !t.exited }

// Report takes a report that passed Check. It is dropped unless its agent is
// the one in the pane and it is newer than the last one of its source. A state
// counts even where the pane keeps its session.
func (t *Tracker) Report(now time.Time, r SessionReport) {
	k := &t.sessions
	if !t.Running(r.Agent) || r.Seq <= k.seqs[r.Source] {
		return
	}
	if k.seqs == nil {
		k.seqs = map[string]uint64{}
	}
	k.seqs[r.Source] = r.Seq
	if next := r.session(); next != nil {
		switch {
		case t.takes(r):
			k.current, k.live, k.ended = next, true, nil
		// Another session of OpenCode is that of a client attached to the same
		// server, so its state does not count either.
		case r.State == "" || r.Agent == "opencode":
			return
		}
	}
	k.reported = now
	if r.State != "" {
		t.SetIntegration(&Report{Agent: r.Agent, State: r.State})
	}
}

// takes reports whether the session of r becomes that of the pane.
func (t *Tracker) takes(r SessionReport) bool {
	cur, start := t.sessions.current, strings.TrimSpace(r.Start)
	switch {
	case cur == nil:
		return true
	case cur.Source != r.Source:
		// Grok never takes a pane over from another agent. A state with a
		// session does without a start.
		return r.Agent != "grok" && (r.State != "" || slices.Contains(knownStarts, start))
	case sameSession(cur, r.session()) || slices.Contains(replacingStarts[r.Agent], start):
		return true
	}
	// The first state of MastraCode names the session that runs now.
	return r.Agent == "mastracode" && r.State != "" && t.integration == nil
}

func sameSession(a, b *saved.AgentSession) bool {
	if a.ID != "" || b.ID != "" {
		return a.ID == b.ID
	}
	return a.Path == b.Path
}

// Session returns the session of the pane, nil for none.
func (t *Tracker) Session() *saved.AgentSession {
	if t.sessions.current == nil {
		return nil
	}
	s := *t.sessions.current
	s.Resume = slices.Clone(s.Resume)
	return &s
}

// RestoreSession takes the saved session of a pane that has no program yet.
func (t *Tracker) RestoreSession(s *saved.AgentSession) { t.sessions.current = s }

// EndedSession returns the session that went with its agent and when, nil for
// none. A shutdown of the system ends agents shortly before the server.
func (t *Tracker) EndedSession() (*saved.AgentSession, time.Time) {
	return t.sessions.ended, t.sessions.endedAt
}

// ForgetEnded drops it for good.
func (t *Tracker) ForgetEnded() { t.sessions.ended = nil }

// ContinueSession says that the program of the pane has been running all
// along, so the agent of a restored session is supposed to run in it.
func (t *Tracker) ContinueSession() { t.sessions.live = true }

// followSession drops the session of an agent that has ended. before is the
// agent the pane had before f was seen.
func (t *Tracker) followSession(now time.Time, before string, f Front) {
	k := &t.sessions
	if before != "" && (t.agent != before || t.exited) {
		k.seqs = nil // a new run of the agent may count from the start
	}
	if k.current == nil {
		return
	}
	switch name := k.current.Agent; {
	case t.Running(name):
		k.live = true
	case k.live && (before == name || t.agent != "" || f.Own && f.Agent == ""):
		k.ended, k.endedAt = k.current, now
		k.current, k.live = nil, false
	}
}
