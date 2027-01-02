package server

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-kit/codelimits"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	toldFile   = "large-told.json" // in Options.StateDir
	toldFormat = 1
	// maxToldAgents and maxToldSizes bound the file. An agent with that many sizes is told nothing any more.
	maxToldAgents = 50
	maxToldSizes  = 500
)

var errToldEnough = errors.New("the agent has been told about too many files")

// agentID tells an agent apart from a later one in its pane, also for the next server: by its process as long as that
// runs, and by its conversation once that is resumed.
type agentID struct {
	Pane    state.ID      `json:"pane"`
	Agent   string        `json:"agent"`
	Process pty.ProcessID `json:"process"`
	Session string        `json:"session,omitempty"`
}

func (a agentID) known() bool { return a.Process != (pty.ProcessID{}) || a.Session != "" }

func (a agentID) same(b agentID) bool {
	return a.Agent == b.Agent && (a.Session != "" && a.Session == b.Session ||
		a.Process != (pty.ProcessID{}) && a.Process == b.Process && a.Pane == b.Pane)
}

// agentID is called for the agent that runs now.
func (p *pane) agentID() agentID {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	id := agentID{Pane: p.id, Agent: p.info.Agent, Process: p.tracker.Process()}
	if s := p.tracker.Session(); s != nil {
		id.Session = s.Source + " " + s.ID
		if s.ID == "" {
			id.Session = s.Source + " " + s.Path
		}
	}
	return id
}

// toldSize is the largest value of a file or function that an agent was told about.
type toldSize struct {
	Root     string `json:"root"`
	Path     string `json:"path"`
	Function string `json:"function,omitempty"`
	Rule     string `json:"rule"`
	Value    int    `json:"value"`
}

func (t toldSize) of(o toldSize) bool {
	t.Value = o.Value
	return t == o
}

type toldAgent struct {
	agentID
	Sizes []toldSize `json:"sizes"`
}

// toldAgents remembers what agents were told, the one told last at the end.
type toldAgents struct {
	mu     sync.Mutex
	file   string // empty to keep it in memory only
	loaded bool
	failed error // why the file cannot be used
	agents []toldAgent
}

// load is called with mu held.
func (t *toldAgents) load() error {
	if !t.loaded && t.file != "" {
		// Without knowing what was sent nothing is.
		if err := store.ReadState(t.file, toldFormat, &t.agents); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.agents, t.failed = nil, err
		}
	}
	t.loaded = true
	return t.failed
}

func (t *toldAgents) save() error {
	if t.file == "" {
		return nil
	}
	return store.WriteState(t.file, toldFormat, t.agents)
}

func sizesOf(root string, e codelimits.Entry) (out []toldSize) {
	for _, o := range e.Over {
		out = append(out, toldSize{root, e.Path, e.Function, string(o.Rule), o.Value})
	}
	return out
}

// news returns what of entries the agent was not told yet, or not at that size.
func (t *toldAgents) news(id agentID, root string, entries []codelimits.Entry) ([]codelimits.Entry, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.load(); err != nil {
		return nil, err
	}
	told := map[toldSize]int{}
	for _, a := range t.agents {
		if !a.same(id) {
			continue
		}
		for _, s := range a.Sizes {
			value := s.Value
			s.Value = 0
			told[s] = max(told[s], value)
		}
	}
	var out []codelimits.Entry
	for _, e := range entries {
		e.Over = slices.DeleteFunc(slices.Clone(e.Over), func(o codelimits.Excess) bool {
			return o.Value <= told[toldSize{root, e.Path, e.Function, string(o.Rule), 0}]
		})
		if len(e.Over) > 0 {
			out = append(out, e)
		}
	}
	return out, nil
}

// note remembers entries before they are sent: told twice would be worse than not at all. undo takes them back.
func (t *toldAgents) note(id agentID, root string, entries []codelimits.Entry) (undo func(), err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	before := t.agents
	now := toldAgent{agentID: id}
	var others []toldAgent
	for _, a := range before {
		if a.same(id) {
			now.Sizes = append(now.Sizes, a.Sizes...)
		} else {
			others = append(others, a)
		}
	}
	for _, e := range entries {
		for _, s := range sizesOf(root, e) {
			if i := slices.IndexFunc(now.Sizes, s.of); i >= 0 {
				now.Sizes[i].Value = max(now.Sizes[i].Value, s.Value)
			} else {
				now.Sizes = append(now.Sizes, s)
			}
		}
	}
	if len(now.Sizes) > maxToldSizes {
		return nil, errToldEnough
	}
	t.agents = append(others[max(len(others)-maxToldAgents+1, 0):], now)
	if err := t.save(); err != nil {
		t.agents = before
		return nil, err
	}
	return func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.agents = before
		_ = t.save() // then the agent is not told about them again
	}, nil
}

func toldAt(stateDir string) string {
	if stateDir == "" {
		return ""
	}
	return filepath.Join(stateDir, toldFile)
}
