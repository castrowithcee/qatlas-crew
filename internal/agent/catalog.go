package agent

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// The rule files come from herdr, unchanged, under Apache-2.0 (see
// manifests/LICENSE and THIRD_PARTY_NOTICES.md).
//
//go:embed manifests/*.toml
var bundledFS embed.FS

// Loaded is a rule file in use, compiled.
type Loaded struct {
	Manifest *Manifest
	Source   Source
	Warning  string
	rules    []*compiledGate
}

// Explain evaluates the rules against in and says which one decided.
func (l *Loaded) Explain(in Input) Explain { return l.evaluate(in) }

// Catalog holds the rules of every known agent. Which agents there are never
// changes, their rules may be replaced while the catalog is in use, see Update.
type Catalog struct {
	agents   map[string]*entry // by id
	names    map[string]string // id and alias to id
	cacheDir string            // of downloaded rules, empty for none
	dir      string            // of the user's own rules, empty for none
	mu       sync.Mutex        // held while rules are replaced
	changes  atomic.Uint64     // counts the replacements
}

// entry holds the rules of one agent.
type entry struct {
	bundled  *Manifest              // names the agent
	override atomic.Pointer[Loaded] // the user's own rules, which always win
	warning  string                 // why the user's file is not used
	// current are the bundled or the downloaded rules.
	current atomic.Pointer[Loaded]
}

func (e *entry) use() *Loaded {
	if o := e.override.Load(); o != nil {
		return o
	}
	return e.current.Load()
}

func load(content string, src Source) (*Loaded, error) {
	m, err := ParseManifest(content)
	if err != nil {
		return nil, err
	}
	l := &Loaded{Manifest: m, Source: src}
	for i := range m.Rules {
		g, err := compileGate(&m.Rules[i].Gate)
		if err != nil {
			return nil, fmt.Errorf("rule %s could not be compiled: %w", m.Rules[i].ID, err)
		}
		l.rules = append(l.rules, g)
	}
	return l, nil
}

// Load reads the bundled rule files. A file named <id>.toml in overrideDir
// replaces the bundled rules of that agent. An override that cannot be used
// is ignored with a warning and never stops the agent from being detected.
func Load(overrideDir string) (*Catalog, error) {
	files, err := fs.Glob(bundledFS, "manifests/*.toml")
	if err != nil {
		return nil, err
	}
	c := &Catalog{agents: map[string]*entry{}, names: map[string]string{}, dir: overrideDir}
	for _, name := range files {
		data, _ := bundledFS.ReadFile(name)
		l, err := load(string(data), Source{Kind: "bundled"})
		if err != nil {
			return nil, fmt.Errorf("bundled %s: %w", name, err)
		}
		c.add(l, overrideDir)
	}
	return c, nil
}

func (c *Catalog) add(l *Loaded, overrideDir string) {
	id := l.Manifest.ID
	e := &entry{bundled: l.Manifest}
	if overrideDir != "" {
		o, warning := withOverride(l.Manifest, filepath.Join(overrideDir, id+".toml"))
		e.override.Store(o)
		e.warning, l.Warning = warning, warning
	}
	e.current.Store(l)
	c.agents[id] = e
	// Names come from the bundled file, so an override cannot take over another agent.
	for _, n := range append([]string{id}, l.Manifest.Aliases...) {
		c.names[strings.ToLower(n)] = id
	}
}

// Lookup finds the rules of an agent by id or alias.
func (c *Catalog) Lookup(name string) (*Loaded, bool) {
	id, ok := c.names[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return nil, false
	}
	return c.agents[id].use(), true
}

// IDs lists the agents with rules, sorted.
func (c *Catalog) IDs() []string {
	ids := make([]string, 0, len(c.agents))
	for id := range c.agents {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// withOverride reads the user's rules for the agent of bundled. It returns
// none without a file, and a warning for one that cannot be used.
func withOverride(bundled *Manifest, path string) (*Loaded, string) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ""
	}
	warn := func(format string, a ...any) (*Loaded, string) {
		return nil, fmt.Sprintf("ignored override %s because "+format, append([]any{path}, a...)...)
	}
	if err != nil {
		return warn("it could not be loaded: %v", err)
	}
	m, err := ParseManifest(string(data))
	if err != nil {
		return warn("it could not be loaded: %v", err)
	}
	if !sharesName(m, bundled) {
		return warn("manifest id %s does not match %s", m.ID, bundled.ID)
	}
	l, err := load(string(data), Source{Kind: "override", Path: path})
	if err != nil {
		return warn("it could not be compiled: %v", err)
	}
	l.Manifest.Aliases = append(l.Manifest.Aliases, bundled.Aliases...)
	l.Manifest.ID = bundled.ID
	return l, ""
}

func sharesName(a, b *Manifest) bool {
	for _, x := range append([]string{a.ID}, a.Aliases...) {
		for _, y := range append([]string{b.ID}, b.Aliases...) {
			if x == y {
				return true
			}
		}
	}
	return false
}
