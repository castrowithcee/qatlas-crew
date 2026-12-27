package ui

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/snippets"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	snippetID = "n:" // before the source and the ID, as the id of a row
	ownSource = "mine"
)

// snippetEntry is a snippet of a source. Both names it, as two may have the
// same name.
type snippetEntry struct {
	source string
	snippets.Stored
}

func (e snippetEntry) key() string { return snippetID + e.source + "/" + e.ID }

// snippetBook is the collection as the window read it, for the pane it was
// opened for.
type snippetBook struct {
	pane     state.ID
	shell    string // which the commands must be written for
	sources  map[string]*snippets.Source
	readonly map[string]bool   // sources nothing is written to
	names    map[string]string // what a source is called, by the key of sources
	all      []snippetEntry
	problems []string // what was left out, and why
	err      error    // why the own source cannot be used at all
}

// snippetShell is the shell of the snippets for a program. For an unknown one
// it is sh, as in the kit.
func snippetShell(program string) string {
	switch programKey(program) {
	case "pwsh", "powershell":
		return snippets.ShellPowerShell
	}
	return snippets.ShellSh
}

// readSnippets takes over what is new in the single file beside the folder,
// then reads the own source.
func (m *Model) readSnippets(pane state.ID) snippetBook {
	b := snippetBook{pane: pane, shell: snippetShell(m.client.Pane(pane).Program)}
	dir := m.side.SnippetsDir
	if dir == "" {
		return b
	}
	mine, err := snippets.NewSource(filepath.Join(dir, ownSource))
	if err != nil {
		b.err = err
		return b
	}
	old, err := snippets.New(filepath.Join(filepath.Dir(dir), "snippets.yaml"))
	if err == nil {
		// local belongs to this device and is never a source.
		_, err = mine.Import(old, filepath.Join(dir, "local", "imported-snippets.yaml"))
	}
	if err != nil {
		b.problems = append(b.problems, err.Error())
	}
	contents, err := mine.Load()
	if err != nil {
		b.err = err
		return b
	}
	b.sources = map[string]*snippets.Source{ownSource: mine}
	for _, s := range contents.Snippets {
		b.all = append(b.all, snippetEntry{ownSource, s})
	}
	for _, p := range contents.Problems {
		b.problems = append(b.problems, p.Path+": "+p.Err.Error())
	}
	return b
}

// writable reports whether the own source may be changed.
func (b snippetBook) writable() bool { return b.sources[ownSource] != nil }

// canWrite reports whether the snippets of a source may be changed.
func (b snippetBook) canWrite(source string) bool {
	return b.sources[source] != nil && !b.readonly[source]
}

// targets are the sources a snippet can be saved in, the own one first.
func (b snippetBook) targets() []string {
	var out []string
	for name := range b.sources {
		if b.canWrite(name) {
			out = append(out, name)
		}
	}
	slices.SortFunc(out, func(a, c string) int {
		if (a == ownSource) != (c == ownSource) {
			if a == ownSource {
				return -1
			}
			return 1
		}
		return strings.Compare(a, c)
	})
	return out
}

func (b snippetBook) label(source string) string {
	if name := b.names[source]; name != "" {
		return name
	}
	if source == ownSource {
		return "Mine"
	}
	return source
}

// offered are the snippets for the shell of the pane. A text fits every shell.
func (b snippetBook) offered() []snippetEntry {
	return slices.DeleteFunc(slices.Clone(b.all), func(e snippetEntry) bool {
		return e.KindOf() != snippets.KindText && e.ShellOf() != b.shell
	})
}

func (b snippetBook) find(key string) (snippetEntry, bool) {
	i := slices.IndexFunc(b.all, func(e snippetEntry) bool { return e.key() == key })
	if i < 0 {
		return snippetEntry{}, false
	}
	return b.all[i], true
}

func programKey(program string) string {
	return strings.TrimSuffix(strings.ToLower(program), ".exe")
}
