package agent

import (
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// How often a pane is looked at and how long a status must last follow herdr
// (src/pane/agent_detection.rs and src/pane.rs, Apache-2.0, see
// THIRD_PARTY_NOTICES.md).
const (
	tickUnknown = 500 * time.Millisecond // no agent in the pane
	tickAgent   = 300 * time.Millisecond
	tickConfirm = 100 * time.Millisecond // while the end of work is in doubt

	// confirmations and confirmLimit say how long an agent that worked or
	// asked must look idle, without a visible sign of it, before that counts.
	confirmations = 3
	confirmLimit  = 700 * time.Millisecond

	// startupGrace is how long a new agent may draw before its screen counts.
	startupGrace = 3 * time.Second
	// maxMisses is how many looks at the foreground must not show the agent
	// before it is given up while another program is in front.
	maxMisses = 6

	probeAgent = time.Second     // shortest time between two looks for a known agent
	probeStale = 5 * time.Second // look again after this time without any output
	// probeQuiet is when a pane without an agent is looked at once more after
	// its last output. The list of processes can be a little older than a look,
	// so that a program that has just started is missing at first.
	probeQuiet = time.Second
)

// OtherAgent names a program that reports a status for itself but is none of
// the known agents.
const OtherAgent = "agent"

// hookStates are the agents whose integration tells every change of state, so
// that their screen says nothing more (herdr src/detect/mod.rs).
var hookStates = map[string]bool{
	"kilo": true, "kimi": true, "mastracode": true, "omp": true, "opencode": true, "pi": true,
}

// Report is a status from another source than the screen. Agent is a name as
// Identify takes it, empty for the agent that was detected.
type Report struct {
	Agent string
	State State
}

// Status is what is known about the agent of a pane.
type Status struct {
	Agent string // id, empty for no agent
	State State  // Unknown without an agent
	// Finished counts how often the agent came to rest after it had worked. The
	// answer to a question it starts with, such as whether to trust the folder,
	// is no work.
	// With State Idle, whoever has not looked since then sees it as done.
	Finished uint64
}

// Tracker follows the agent of one pane. It is pure logic: the caller passes
// the time and everything it sees, and asks when to look again. Its methods
// must not be called at the same time.
//
// Sources in the order in which they win: what the program reports about
// itself (OSC 7501), a question visible on the screen, an integration, the
// rest of the screen. The integrations in hookStates also win over a question.
type Tracker struct {
	catalog *Catalog
	status  Status

	// The program in the foreground.
	agent    string
	exited   bool // the agent has ended, its last status is still shown
	job      job
	misses   int
	other    bool // a program other than the pane's own is in front
	probed   bool
	probedAt time.Time
	probeSeq uint64 // output seen at the last look
	quiet    bool   // the last look came probeQuiet or more after the output

	// The screen.
	graceEnd time.Time
	screen   Explain // last result that counted
	scanned  bool
	scanSeq  uint64
	// Which rules the screen has been looked at with, and is about to be.
	scanRules, askRules uint64
	pending             pendingIdle

	// starting lasts until the agent works or rests for the first time.
	starting bool
	// resumed lasts from the return to the foreground until the screen shows
	// the agent again: what stands there may be left from the shell.
	resumed bool

	self, integration *Report
	selfAt            time.Time

	sessions sessionKeeper
}

// pendingIdle is a change to idle that is not certain yet.
type pendingIdle struct {
	since time.Time // zero if there is none
	count int
	next  Explain
}

// NewTracker returns a tracker for a pane without an agent.
func NewTracker(c *Catalog) *Tracker {
	return &Tracker{catalog: c, status: Status{State: Unknown}}
}

// Status returns what is known now.
func (t *Tracker) Status() Status { return t.status }

// ScreenSkipped reports what decides the status in place of the screen.
func (t *Tracker) ScreenSkipped() (selfReport, hooks bool) {
	return t.self != nil, t.integration != nil && hookStates[t.status.Agent]
}

// Resting reports whether something says that the agent is at rest: the program itself, its integration or a sign on its
// screen. A screen without a sign of work is not enough.
func (t *Tracker) Resting() bool {
	return t.status.State == Idle && !t.job.behind && (t.self != nil || t.integration != nil || t.screen.VisibleIdle)
}

// Process is that of the agent, zero if the system does not tell.
func (t *Tracker) Process() pty.ProcessID { return t.job.process }

// Detected returns the agent found in the foreground, whose rules judge the
// screen.
func (t *Tracker) Detected() string { return t.agent }

// Wait returns the time until the next look at the pane.
func (t *Tracker) Wait() time.Duration {
	switch {
	case !t.pending.since.IsZero():
		return tickConfirm
	case t.agent == "":
		return tickUnknown
	}
	return tickAgent
}

// NeedsProgram reports whether the program in the foreground must be looked
// at. seq changes with every output of the pane.
func (t *Tracker) NeedsProgram(now time.Time, seq uint64) bool {
	if !t.probed || t.exited {
		return true
	}
	age := now.Sub(t.probedAt)
	if seq != t.probeSeq {
		return t.agent == "" || age >= probeAgent
	}
	if t.agent == "" && !t.quiet && age >= probeQuiet {
		return true
	}
	return age >= probeStale && (t.agent != "" || t.self != nil || t.other)
}

// Front is what the foreground of a pane shows. The zero value stands for an
// unknown program.
type Front struct {
	Agent string // id, empty for none
	Own   bool   // the program the pane was started with is in front
	Other bool   // another one is
	// Prompt is true for the pane's own shell while it waits for a command.
	Prompt bool
	// Process is that of the agent, or without one that of the agent Missing
	// asks about, whose place is Place.
	Process pty.ProcessID
	Place   pty.Place
}

// Look tells what the programs of a foreground job stand for. It can ask the
// file system.
func (c *Catalog) Look(job ...pty.Process) Front {
	if len(job) == 0 {
		return Front{}
	}
	f := Front{Own: job[0].Own, Other: !job[0].Own}
	f.Agent, f.Process = c.find(job...)
	f.Prompt = f.Own && f.Agent == "" && len(job) == 1 && IdleShell(job[0])
	return f
}

// Program takes a look at the foreground that began at now, when the output
// was at seq. It reports whether what the pane told about its last agent, such
// as the title, must be forgotten.
func (t *Tracker) Program(now time.Time, seq uint64, f Front) (forget bool) {
	if now.Before(t.sessions.reported) {
		return false // the look began before what an integration told since
	}
	t.quiet = t.probed && seq == t.probeSeq && (t.quiet || now.Sub(t.probedAt) >= probeQuiet)
	t.probed, t.probedAt, t.probeSeq = true, now, seq
	t.other = f.Other
	before := t.agent
	if f.Agent != "" {
		t.found(now, f)
	} else if t.agent != "" {
		t.missed(now, f)
	}
	if f.Prompt && !t.selfAt.After(now) {
		t.self = t.job.self // the program that reported since has ended
	}
	t.followSession(now, before, f)
	t.settle()
	return before != "" && before != t.agent
}

// begin starts over with another agent, or none.
func (t *Tracker) begin(now time.Time, agent string) {
	if t.job.behind && t.self == t.job.self {
		t.self = nil
	}
	t.agent, t.exited, t.misses, t.job = agent, false, 0, job{}
	t.starting, t.resumed = agent != "", false
	t.graceEnd = now.Add(startupGrace)
	t.screen, t.scanned, t.pending = Explain{State: Unknown}, false, pendingIdle{}
	if r := t.integration; r != nil && (agent == "" || t.names(r) != agent) {
		t.integration = nil
	}
}

// NeedsScreen reports whether the screen must be evaluated. A screen without
// new output is only looked at again with new rules.
func (t *Tracker) NeedsScreen(now time.Time, seq uint64) bool {
	t.askRules = t.catalog.changes.Load()
	return t.agent != "" && !t.exited && !t.job.behind && !now.Before(t.graceEnd) &&
		(!t.scanned || seq != t.scanSeq || t.askRules != t.scanRules)
}

// Evaluate applies the rules of the current agent. It only reads the catalog,
// so it may run while the tracker is used elsewhere.
func (c *Catalog) Evaluate(agent string, in Input) Explain {
	if e := c.agents[agent]; e != nil {
		return e.use().Explain(in)
	}
	return Explain{Agent: agent, State: Idle, FallbackReason: fallbackKnownAgentIdle}
}

// Screen takes the result of Evaluate for the screen at seq.
func (t *Tracker) Screen(now time.Time, seq uint64, ex Explain) {
	if ex.Agent != t.agent || t.exited || t.job.behind {
		return // the agent has changed or left the foreground meanwhile
	}
	t.scanned, t.scanSeq, t.scanRules = true, seq, t.askRules
	if ex.State == Working || ex.State == Blocked {
		t.resumed = false
	}
	ex.Evaluated = nil // holds parts of the screen
	switch {
	case ex.SkipStateUpdate:
		// A view such as a transcript says nothing about the status.
		t.pending = pendingIdle{}
	case t.busy() && ex.State == Idle && !ex.VisibleIdle:
		t.pending.next = ex
		t.confirm(now)
	default:
		t.screen, t.pending = ex, pendingIdle{}
	}
	t.settle()
}

// Confirm must be called at every look at which the screen has not been
// evaluated: an agent whose screen stays idle comes to rest.
func (t *Tracker) Confirm(now time.Time) {
	if !t.pending.since.IsZero() {
		t.confirm(now)
		t.settle()
	}
}

func (t *Tracker) confirm(now time.Time) {
	p := &t.pending
	switch {
	case p.since.IsZero():
		p.since = now
	case p.due(now):
		t.screen, t.pending = p.next, pendingIdle{}
	default:
		p.count++
	}
}

// due reports whether the next confirmation is the last one.
func (p *pendingIdle) due(now time.Time) bool {
	return !p.since.IsZero() && (p.count+1 >= confirmations || now.Sub(p.since) >= confirmLimit)
}

// busy reports whether the screen last showed that the agent works or asks.
func (t *Tracker) busy() bool { return t.screen.State == Working || t.screen.State == Blocked }

// SetSelf takes what the program reports about itself, nil if it takes that
// back.
func (t *Tracker) SetSelf(now time.Time, r *Report) {
	t.self, t.selfAt, t.resumed = r, now, false
	t.settle()
}

// SetIntegration takes the status that an integration with the agent reports,
// nil for none. It ends with the agent.
func (t *Tracker) SetIntegration(r *Report) {
	t.integration, t.resumed = r, false
	t.settle()
}

// settle decides between the sources.
func (t *Tracker) settle() {
	next := Status{Agent: t.agent, State: t.screen.State, Finished: t.status.Finished}
	if t.agent == "" {
		next.State = Unknown
	}
	if r := t.integration; r != nil && (hookStates[t.names(r)] || !t.screen.VisibleBlocker || t.names(r) != t.agent) {
		next.Agent, next.State = t.names(r), r.State
	}
	self := t.self
	if t.job.behind {
		self = t.job.self // what is reported now comes from the program in front
	}
	if r := self; r != nil {
		next.Agent, next.State = t.names(r), r.State
	}
	switch next.State {
	case Working:
		t.starting = false
	case Idle:
		if (t.status.State == Working || t.status.State == Blocked) && !t.starting && !t.resumed {
			next.Finished++
		}
		t.starting, t.resumed = false, false
	}
	t.status = next
}

// names returns the agent a report is about.
func (t *Tracker) names(r *Report) string {
	if id := t.catalog.byName(r.Agent); id != "" {
		return id
	}
	if t.agent != "" {
		return t.agent
	}
	return OtherAgent
}
