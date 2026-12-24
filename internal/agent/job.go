package agent

import (
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// Keeping an agent while job control moves it out of the foreground follows
// herdr (src/pane/background_agent.rs, src/pane.rs, Apache-2.0, see
// THIRD_PARTY_NOTICES.md). A stopped agent has not ended: its status stays as it
// was, and the screen, which belongs to another program, says nothing about it.

// job is the process of the current agent.
type job struct {
	process pty.ProcessID // zero if the system does not tell
	behind  bool          // it lives, but behind the foreground
	self    *Report       // what it had reported itself when it went there
}

// Behind reports whether the agent lives behind another program, such as
// after ctrl+z.
func (t *Tracker) Behind() bool { return t.job.behind }

// Missing returns the process whose place Program needs to know with f, zero
// for none: that of an agent which is not in the foreground any more.
func (t *Tracker) Missing(f Front) pty.ProcessID {
	if f.Agent != "" || t.exited {
		return pty.ProcessID{}
	}
	return t.job.process
}

// EndsWork reports whether taking ex as the screen now, or with the zero
// value only waiting on, ends the work of the agent. Then the foreground must
// be looked at first: the screen may be that of the shell that has stopped the
// agent.
func (t *Tracker) EndsWork(now time.Time, ex Explain) bool {
	return t.busy() && !t.exited && !t.job.behind && t.probedAt.Before(now) &&
		(ex.State == Idle && ex.VisibleIdle || t.pending.due(now))
}

// found takes a look that shows an agent.
func (t *Tracker) found(now time.Time, f Front) {
	switch {
	case f.Agent != t.agent || t.exited:
		t.begin(now, f.Agent)
	case t.job.behind && f.Process != t.job.process:
		// Another process of the same agent. The next look takes it up.
		t.end()
		return
	}
	t.misses, t.resumed = 0, t.resumed || t.job.behind
	t.job = job{process: f.Process}
}

// missed takes a look that does not show the current agent.
func (t *Tracker) missed(now time.Time, f Front) {
	place := f.Place
	if f.Process != t.job.process {
		place = "" // of an agent that has been replaced meanwhile
	}
	switch {
	case t.exited:
		t.begin(now, "")
	case place == pty.Behind:
		if !t.job.behind {
			t.job.behind, t.job.self = true, t.self
		}
		t.misses, t.pending = 0, pendingIdle{}
	case f.Own && place != pty.Front, t.job.behind && place == pty.Gone:
		t.end()
	default:
		if t.misses++; t.misses >= maxMisses {
			t.begin(now, "")
		}
	}
}

// end shows the agent, which has ended, at rest until the next look, so that
// whoever waits for it sees the end of its work.
func (t *Tracker) end() {
	t.exited, t.self, t.integration, t.job, t.resumed = true, nil, nil, job{}, false
	t.screen, t.pending = Explain{State: Idle}, pendingIdle{}
}
