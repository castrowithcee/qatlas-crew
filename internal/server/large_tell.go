package server

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Where the shared limits say so, an agent that is done gets the list of the files that became too long while it
// worked. For that a repository is measured when the work begins and when it is over. Everything that is not certain
// ends in silence, and nothing is made up for later.

const (
	// tellSettle is how long an agent must rest before its work counts as done.
	tellSettle = 5 * time.Second
	// tellTyped is how long the pane must have had no input by then.
	tellTyped = 5 * time.Second
)

// TellTimes replace the times for telling agents about long files where they are not zero.
type TellTimes struct {
	Settle time.Duration // see tellSettle
	Typed  time.Duration // see tellTyped
	// Done gets for each work of the agent in a pane how it ended: nil when the agent was told.
	Done func(state.ID, error)
}

// agentStand is what the status of the agent in a pane says for this.
type agentStand struct {
	run    uint64 // see pane.agentRun
	agent  string // empty for none
	status string
	// resting is set for an agent that certainly does nothing.
	resting bool
	began   bool // the work under way has been seen
	rested  bool // the agent has been seen at rest
}

// largeTell follows the work of all agents. Its mutex is taken inside of pane.infoMu and nothing is taken inside of it.
type largeTell struct {
	mu     sync.Mutex
	wake   chan struct{} // capacity 1: a work has begun, or the folder of an agent is wanted
	agents map[*pane]agentStand
	works  map[*largeWork]struct{}

	sending sync.Mutex // held while an agent is told
	told    toldAgents
	lost    map[string]map[*pane]uint64 // see noteDrafts, guarded by Server.mu
}

func newLargeTell(o Options) *largeTell {
	return &largeTell{
		wake: make(chan struct{}, 1), agents: map[*pane]agentStand{}, works: map[*largeWork]struct{}{},
		told: toldAgents{file: toldAt(o.StateDir)}, lost: map[string]map[*pane]uint64{},
	}
}

// largeWork is the work of an agent from its start until it is told, or not. Its fields after wake are guarded by
// largeTell.mu.
type largeWork struct {
	pane *pane
	run  uint64
	wake chan struct{} // capacity 1

	started  bool
	measured bool      // the stand before the work is known
	rested   time.Time // since when the agent rests, zero while it works
	closing  bool      // it is done, further work is another one
	gone     bool      // the agent is, or has begun another work
	others   map[*pane]*otherAgent
}

// otherAgent is one that was not certainly at rest meanwhile.
type otherAgent struct {
	look   bool // its folder is to be looked at
	dirs   []string
	unsure bool // the folder was not to be found
}

// noteAgent takes the status of the agent in p. The caller holds p.infoMu.
func (t *largeTell) noteAgent(p *pane, now agentStand) {
	t.mu.Lock()
	defer t.mu.Unlock()
	select {
	case <-p.quit:
		now = agentStand{}
	default:
	}
	before := t.agents[p]
	// Under a new server the agent may have been at work for long.
	now, starts := now.after(before, !p.launch.resume)
	if before == now {
		return
	}
	if now.agent == "" {
		delete(t.agents, p)
	} else {
		t.agents[p] = now
		if !now.resting {
			t.noteBusy(p)
		}
	}
	for w := range t.works {
		if w.pane == p && w.follow(now) {
			starts = false
		}
	}
	if starts {
		t.begin(p, now.run)
	}
}

// after completes a stand by what was so before, and reports whether a work begins that is seen from its start. With
// fresh it may begin before the agent was seen at rest.
func (a agentStand) after(before agentStand, fresh bool) (now agentStand, starts bool) {
	if before.run == a.run {
		a.began, a.rested = before.began, before.rested
	}
	switch a.status {
	case api.AgentWorking:
		starts = !a.began && (fresh || a.rested)
		a.began = true
	case api.AgentIdle:
		a.began, a.rested = false, true
	}
	return a, starts
}

// follow reports whether now belongs to the work.
func (w *largeWork) follow(now agentStand) bool {
	defer poke(w.wake)
	switch {
	case w.gone || now.run != w.run || now.agent == "":
		w.gone = true
	case now.status == api.AgentIdle:
		if w.rested.IsZero() {
			w.rested = time.Now()
		}
	case w.closing:
		w.gone = true
	default: // it only paused
		w.rested = time.Time{}
	}
	return !w.gone
}

// noteBusy is called with mu held.
func (t *largeTell) noteBusy(p *pane) {
	for w := range t.works {
		if w.pane != p {
			w.sawBusy(p)
			poke(t.wake)
		}
	}
}

func (w *largeWork) sawBusy(p *pane) {
	o := w.others[p]
	if o == nil {
		o = &otherAgent{}
		w.others[p] = o
	}
	o.look = true
}

// begin is called with mu held.
func (t *largeTell) begin(p *pane, run uint64) {
	w := &largeWork{pane: p, run: run, wake: make(chan struct{}, 1), others: map[*pane]*otherAgent{}}
	for other, stand := range t.agents {
		if other != p && !stand.resting {
			w.sawBusy(other)
		}
	}
	t.works[w] = struct{}{}
	poke(t.wake)
}

func (t *largeTell) end(w *largeWork) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.works, w)
}

// fresh returns the works that nobody follows yet.
func (t *largeTell) fresh() (out []*largeWork) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for w := range t.works {
		if !w.started {
			w.started = true
			out = append(out, w)
		}
	}
	return out
}

// inTime notes that the repository was measured, and reports whether the work still goes on.
func (t *largeTell) inTime(w *largeWork) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	w.measured = !w.gone && w.rested.IsZero()
	return w.measured
}

// await returns when the agent has rested for settle, and false if it is gone.
func (t *largeTell) await(ctx context.Context, w *largeWork, settle time.Duration) bool {
	for {
		t.mu.Lock()
		gone, rested := w.gone, w.rested
		left := settle - time.Since(rested)
		w.closing = !gone && !rested.IsZero() && left <= 0
		closing := w.closing
		t.mu.Unlock()
		if gone || closing {
			return closing
		}
		var timer <-chan time.Time
		if !rested.IsZero() {
			timer = time.After(left)
		}
		select {
		case <-ctx.Done():
			return false
		case <-w.wake:
		case <-timer:
		}
	}
}

// lookAtOthers finds the folders of the agents that were seen at work since the last time.
func (t *largeTell) lookAtOthers() {
	t.mu.Lock()
	wanted := map[*pane][]*otherAgent{}
	for w := range t.works {
		for p, o := range w.others {
			if o.look {
				o.look = false
				wanted[p] = append(wanted[p], o)
			}
		}
	}
	t.mu.Unlock()
	for p, all := range wanted {
		dir, ok := p.agentDir()
		t.mu.Lock()
		for _, o := range all {
			if !ok {
				o.unsure = true
			} else if !slices.Contains(o.dirs, dir) {
				o.dirs = append(o.dirs, dir)
			}
		}
		t.mu.Unlock()
	}
}

// alone reports whether no other agent was at work in the repository root, or may have been.
func (t *largeTell) alone(w *largeWork, root string) bool {
	t.mu.Lock()
	for p, o := range w.others {
		if stand, ok := t.agents[p]; ok && !stand.resting {
			o.look = true // it may be elsewhere by now
		}
	}
	t.mu.Unlock()
	t.lookAtOthers()
	var dirs []string
	unsure := false
	t.mu.Lock()
	for _, o := range w.others {
		dirs, unsure = append(dirs, o.dirs...), unsure || o.unsure || o.look
	}
	t.mu.Unlock()
	return !unsure && !slices.ContainsFunc(dirs, func(dir string) bool { return overlaps(root, dir) })
}

// agentDir is the folder in which the agent of the pane runs, with links resolved, and false if that is not certain.
func (p *pane) agentDir() (string, bool) {
	p.inMu.Lock()
	term := p.term
	p.inMu.Unlock()
	if term == nil || p.agentReported() {
		return "", false
	}
	p.infoMu.Lock()
	reported := p.reportedDir
	p.infoMu.Unlock()
	// What was known earlier does not count.
	if !validDir(term.Dir()) && (runtime.GOOS != "windows" || reported == "") {
		return "", false
	}
	dir, err := p.folder()
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	return dir, err == nil
}

// repoOf is the root of the repository that dir lies in.
func repoOf(dir string) (string, bool) {
	for {
		if githost.IsRoot(dir) {
			return dir, true
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", false
		}
		dir = up
	}
}

// overlaps reports whether an agent in dir may change files of the repository root: both are in the same repository, or
// one lies in the other. What cannot be told counts.
func overlaps(root, dir string) bool {
	if other, ok := repoOf(dir); ok {
		dir = other
	}
	return contains(root, dir) || contains(dir, root)
}

func contains(outer, inner string) bool {
	want, err := os.Stat(outer)
	if err != nil {
		return true
	}
	for {
		info, err := os.Stat(inner)
		if err != nil || os.SameFile(info, want) {
			return true
		}
		up := filepath.Dir(inner)
		if up == inner {
			return false
		}
		inner = up
	}
}
