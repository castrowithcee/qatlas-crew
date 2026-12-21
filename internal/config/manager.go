package config

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// Manager holds the current settings and reloads them when the file changes.
type Manager struct {
	store *configfile.Store[Config]
	path  string

	mu       sync.Mutex
	cur      Config
	problems []Problem
	rev      configfile.Revision
	loaded   bool
}

// Open prepares a manager for the settings file at path and loads it once.
// The returned problems come from that first load. The manager is usable even
// when there are problems.
func Open(path string) (*Manager, []Problem, error) {
	dec, enc, val := codec(path)
	st, err := configfile.NewStore(path, configfile.Codec[Config]{Validate: val, Encode: enc, Decode: dec})
	if err != nil {
		return nil, nil, err
	}
	m := &Manager{store: st, path: path, cur: Default()}
	_, probs := m.Reload()
	return m, probs, nil
}

// Config returns the current settings.
func (m *Manager) Config() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cur
}

// Reload reads the file again. It reports whether the file differs from the
// one read last, and the problems of the file now. A missing file means the
// defaults, without a problem. An unreadable file keeps the current settings
// and is reported as a problem.
func (m *Manager) Reload() (changed bool, probs []Problem) {
	data, rev, err := m.store.Snapshot()
	var nf *configfile.NotFoundError
	switch {
	case errors.As(err, &nf):
		data, rev = nil, configfile.RevisionAbsent
	case err != nil:
		return false, []Problem{{File: filepath.Base(m.path), Msg: err.Error() +
			". Check that the file is readable. The settings in use stay unchanged."}}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.loaded && rev == m.rev {
		return false, m.problems
	}
	m.cur, m.problems = Default(), nil
	if data != nil {
		m.cur, m.problems = Parse(m.path, data)
	}
	m.rev, m.loaded = rev, true
	return true, m.problems
}

// Watch reloads every interval until ctx ends and calls onChange after each
// change of the file.
func (m *Manager) Watch(ctx context.Context, interval time.Duration, onChange func(Config, []Problem)) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if changed, probs := m.Reload(); changed {
				onChange(m.Config(), probs)
			}
		}
	}
}
