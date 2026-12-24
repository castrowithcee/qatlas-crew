package agent

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// Downloaded rules replace bundled ones only if they are newer. They are kept
// in the cache folder, one <agent>.json each.

const (
	// maxFileBytes bounds a downloaded file.
	maxFileBytes = 256 << 10
	// engineVersion is the newest min_engine_version this engine understands.
	engineVersion = topLinesEngine
	cacheFormat   = 1
)

// UseCache takes over the rules stored in dir and keeps new ones there. Call
// it before the catalog is used.
func (c *Catalog) UseCache(dir string) {
	c.cacheDir = dir
	c.adopt()
}

// adopt takes the stored rules that are newer than those in use. Others, such
// as broken ones, are passed over: each is checked again like a download.
func (c *Catalog) adopt() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.adoptLocked()
}

func (c *Catalog) adoptLocked() {
	if c.cacheDir == "" {
		return
	}
	for id := range c.agents {
		path := c.cacheFile(id)
		// JSON writes one byte as six at most.
		if st, err := os.Stat(path); err != nil || st.Size() > 6*maxFileBytes+64 {
			continue
		}
		var content string
		if err := store.ReadState(path, cacheFormat, &content); err != nil {
			continue
		}
		if l, err := c.check(id, content); err == nil {
			c.install(id, l)
		}
	}
}

func (c *Catalog) cacheFile(id string) string { return filepath.Join(c.cacheDir, id+".json") }

func (c *Catalog) keep(id, content string) error {
	if c.cacheDir == "" {
		return nil
	}
	if err := os.MkdirAll(c.cacheDir, 0o700); err != nil {
		return err
	}
	return store.WriteState(c.cacheFile(id), cacheFormat, content)
}

// version returns the version of the rules of an agent below a user's file.
func (e *entry) version() string {
	if v := e.current.Load().Manifest.Version; v != nil {
		return *v
	}
	return ""
}

// check loads a downloaded file for a known agent, with the loader and the
// limits of the bundled ones, and refuses it unless it is newer.
func (c *Catalog) check(id, content string) (*Loaded, error) {
	e := c.agents[id]
	if len(content) > maxFileBytes {
		return nil, fmt.Errorf("%s: file too large", id)
	}
	l, err := load(content, Source{Kind: "downloaded"})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	m := l.Manifest
	switch {
	case m.ID != id:
		return nil, fmt.Errorf("%s: file is for another agent", id)
	case m.Version == nil || compareVersions(*m.Version, e.version()) <= 0:
		return nil, fmt.Errorf("%s: not newer than the rules in use", id)
	case m.MinEngineVersion != nil && *m.MinEngineVersion > engineVersion:
		return nil, fmt.Errorf("%s: needs a newer qcrew", id)
	}
	// A download cannot take over names, like a user's file.
	m.Aliases = e.bundled.Aliases
	return l, nil
}

// install puts checked rules into use. The caller holds mu.
func (c *Catalog) install(id string, l *Loaded) {
	e := c.agents[id]
	l.Warning = e.warning
	if c.cacheDir != "" {
		l.Source.Path = c.cacheFile(id)
	}
	e.current.Store(l)
	c.changes.Add(1) // after the rules, see Tracker.NeedsScreen
}

// compareVersions compares dotted numbers, missing segments count as zero.
func compareVersions(a, b string) int {
	x, y := strings.Split(strings.TrimSpace(a), "."), strings.Split(strings.TrimSpace(b), ".")
	for i := range max(len(x), len(y)) {
		var n, m uint64
		if i < len(x) {
			n, _ = strconv.ParseUint(x[i], 10, 64)
		}
		if i < len(y) {
			m, _ = strconv.ParseUint(y[i], 10, 64)
		}
		if d := cmp.Compare(n, m); d != 0 {
			return d
		}
	}
	return 0
}

// Reload reads the user's rule files and the downloaded ones again. It may run
// while the catalog is in use.
func (c *Catalog) Reload() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.adoptLocked()
	if c.dir == "" {
		return
	}
	for id, e := range c.agents {
		o, warning := withOverride(e.bundled, filepath.Join(c.dir, id+".toml"))
		e.override.Store(o)
		if warning != e.warning {
			current := *e.current.Load() // others may be reading it
			current.Warning, e.warning = warning, warning
			e.current.Store(&current)
		}
	}
	c.changes.Add(1) // after the rules, see Tracker.NeedsScreen
}

// RuleInfo says which rules are in use for an agent.
type RuleInfo struct {
	Agent   string
	Source  Source
	Version string
	Warning string // why a file of the user is not used
}

// Rules lists the rules in use, sorted by agent.
func (c *Catalog) Rules() []RuleInfo {
	var out []RuleInfo
	for _, id := range c.IDs() {
		l := c.agents[id].use()
		info := RuleInfo{Agent: id, Source: l.Source, Warning: l.Warning}
		if v := l.Manifest.Version; v != nil {
			info.Version = *v
		}
		out = append(out, info)
	}
	return out
}
