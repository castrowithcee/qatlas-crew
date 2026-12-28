package ui

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// The transfer of the sources of snippets in the background. It runs on the
// machine of the person, never for a machine a window shows.
const (
	syncEvery = 15 * time.Minute // between two looks for what others changed
	syncMost  = 2 * time.Hour    // between two tries after failures
	syncFirst = time.Minute      // the wait after the first failure; at a start, what was just transferred is left out
	syncBusy  = 10 * time.Second // while another window transfers
	syncStop  = time.Second      // how long the end waits for Git to be gone
)

type snippetTransfer struct {
	running, again bool
	failures       int
	timer          int // the number of the wait that counts
	cancel         context.CancelFunc
	done           chan struct{} // closed when the running round has ended
	now            func() time.Time
	stands         []syncStand     // the connected sources after the last round
	told           map[string]bool // the causes a toast told of
}

type (
	// syncedMsg is the end of a round.
	syncedMsg struct {
		tried, failed, held bool
		stands              []syncStand
	}
	// syncDueMsg ends the wait for the next round.
	syncDueMsg struct{ timer int }
)

// startSnippetSync gets what is new when the window opens.
func (m *Model) startSnippetSync() tea.Cmd { return m.syncSnippets(syncFirst) }

// syncSnippetsSoon transfers what was just changed.
func (m *Model) syncSnippetsSoon() {
	if cmd := m.syncSnippets(syncEvery); cmd != nil {
		m.later = append(m.later, cmd)
	}
}

// syncSnippets is a round over the connected sources. It takes those that have
// something to send or were not transferred for fresh.
func (m *Model) syncSnippets(fresh time.Duration) tea.Cmd {
	s := &m.sources.sync
	if !m.side.SnippetSync || m.side.SnippetsDir == "" {
		return nil
	}
	if s.running {
		s.again = true
		return nil
	}
	manager, err := m.snippetManager()
	if err != nil {
		return nil // the settings say why
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.running, s.cancel, s.done = true, cancel, done
	s.timer++
	dir, now := m.side.SnippetsDir, s.now
	if now == nil {
		now = time.Now
	}
	return func() tea.Msg {
		defer close(done)
		defer cancel()
		out := syncRound(ctx, manager, dir, func(at time.Time) bool { return now().Sub(at) >= fresh })
		out.stands = overviewStands(ctx, manager)
		return out
	}
}

// stopSnippetSync ends a running round without waiting for the network.
func (m *Model) stopSnippetSync() {
	s := &m.sources.sync
	if !s.running {
		return
	}
	s.cancel()
	select {
	case <-s.done:
	case <-time.After(syncStop):
	}
}

// connected are the sources that are on and have a remote.
func connected(ctx context.Context, manager *snippetsource.Manager) ([]snippetsource.Source, error) {
	o, err := manager.Overview(ctx)
	if err != nil {
		return nil, err
	}
	var out []snippetsource.Source
	for _, s := range append([]snippetsource.Source{o.Own}, o.Others...) {
		if s.Listed && s.Enabled && s.Address != "" {
			out = append(out, s)
		}
	}
	return out, nil
}

func syncRound(ctx context.Context, manager *snippetsource.Manager, dir string, old func(time.Time) bool) (out syncedMsg) {
	sources, err := connected(ctx, manager)
	if err != nil || len(sources) == 0 {
		return syncedMsg{failed: err != nil}
	}
	release, ok := lockSync(dir)
	if !ok {
		return syncedMsg{held: true}
	}
	defer release()
	// Another window may have transferred before the lock was free.
	if sources, err = connected(ctx, manager); err != nil {
		return syncedMsg{failed: true}
	}
	for _, s := range sources {
		if s.State == snippetsource.StateUpToDate && !old(s.Transferred) {
			continue
		}
		err := manager.Sync(ctx, s.Name)
		if ctx.Err() != nil {
			break
		}
		var problem *snippetsource.Problem
		switch {
		case errors.As(err, &problem) && problem.Kind == snippetsource.ProblemBusy:
			out.held = true
		case errors.As(err, &problem) && (problem.Kind == snippetsource.ProblemUnsent || problem.Kind == snippetsource.ProblemProvided):
			out.tried = true // it waits for the person, and the other sources do not wait longer for it
		case err != nil:
			out.tried, out.failed = true, true
		default:
			out.tried = true
		}
	}
	return out
}

// lockSync lets one window transfer at a time. Where no lock can be had, the
// kit still puts the transfers in order.
func lockSync(dir string) (release func(), ok bool) {
	free := func() {}
	folder, err := snippetsync.New(dir)
	if err != nil || folder.MakeLocal() != nil {
		return free, true
	}
	release, ok, err = store.TryLock(filepath.Join(dir, "local", "crew-sync.lock"))
	switch {
	case err != nil:
		return free, true
	case !ok:
		return nil, false
	}
	return release, true
}

func (r syncedMsg) fire(m *Model) {
	s := &m.sources.sync
	s.running = false
	m.takeStands(r.stands)
	m.relayout()
	if r.tried {
		m.sources.stale = true
	}
	wait := syncEvery
	switch {
	case r.failed:
		s.failures++
		wait = min(syncFirst<<min(s.failures-1, 10), syncMost)
	case r.held:
		wait = syncBusy
	default:
		s.failures = 0
	}
	if s.again {
		s.again = false
		m.syncSnippetsSoon()
		return
	}
	s.timer++
	timer := s.timer
	m.later = append(m.later, m.after(wait, func(time.Time) tea.Msg { return syncDueMsg{timer} }))
}

func (d syncDueMsg) fire(m *Model) {
	if d.timer == m.sources.sync.timer {
		m.syncSnippetsSoon()
	}
}
