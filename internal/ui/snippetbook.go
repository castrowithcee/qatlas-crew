package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	snippetID = "n:" // before the source and the ID, as the id of a row
	ownSource = "mine"

	// accessWait is how long the question for the rights in a source may hold up the window.
	accessWait = time.Second
)

// snippetEntry is a snippet of a source. Both names it, as two may have the
// same name.
type snippetEntry struct {
	source string
	snippets.Stored
	// listed is what the list knows about it. A script has no command in Stored.
	listed snippetlist.Entry
}

func newSnippetEntry(e snippetlist.Entry) snippetEntry {
	out := snippetEntry{source: e.Source, listed: e}
	if e.Script != nil {
		out.ID, out.Revision = e.ID, e.Script.Revision
		out.Name, out.Tags, out.OS = e.Name, e.Tags, e.OS
		out.Variables, out.Replaces = e.Script.Variables, e.Script.Replaces
	} else {
		out.Stored = *e.Snippet
	}
	return out
}

func (e snippetEntry) script() bool { return e.listed.Script != nil }

func (e snippetEntry) key() string {
	if e.script() {
		return snippetID + e.source + "/script:" + e.ID // no ID of a snippet holds a colon
	}
	return snippetID + e.source + "/" + e.ID
}

// snippetBook is the collection as the window read it, for the pane it was
// opened for.
type snippetBook struct {
	pane     state.ID
	shell    string // which the commands must be written for
	system   string // which they must be for, "" where the one in front is not known
	folder   *snippetsync.Folder
	list     *snippetlist.List
	held     *snippetlist.Collection     // nil if nothing could be read
	sources  map[string]*snippets.Source // those that could be read
	writes   map[string]bool             // what canWrite found out, false for a provided one
	all      []snippetEntry
	problems []string // what was left out, and why
	err      error    // why there is no collection at all
	offer    bool     // the source of Qatlas is off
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

// systemNames are how the systems of the snippets are called.
var systemNames = map[string]string{snippets.OSLinux: "Linux", snippets.OSMacOS: "macOS", snippets.OSWindows: "Windows"}

// snippetSystem is the system a program of the server acts on. That behind ssh is not known.
func snippetSystem(serverOS, program string) string {
	switch {
	case programKey(program) == "ssh":
		return ""
	case serverOS == "darwin":
		return snippets.OSMacOS
	case systemNames[serverOS] == "":
		return ""
	}
	return serverOS
}

// readSnippets takes over what is new in the single file beside the folder,
// then reads all sources that are on.
func (m *Model) readSnippets(pane state.ID) snippetBook {
	program := m.client.Pane(pane).Program
	b := snippetBook{pane: pane, shell: snippetShell(program), system: snippetSystem(m.client.ServerOS(), program),
		sources: map[string]*snippets.Source{}, writes: map[string]bool{}}
	if dir := m.side.SnippetsDir; dir != "" {
		b.err = b.read(dir)
	}
	return b
}

func (b *snippetBook) read(dir string) (err error) {
	if b.folder, err = snippetsync.New(dir); err != nil {
		return err
	}
	if b.list, err = snippetlist.New(b.folder); err != nil {
		return err
	}
	if err := b.readOwn(dir); err != nil {
		return err
	}
	if b.held, err = b.list.Load(); err != nil {
		return err
	}
	for _, s := range b.held.Sources {
		err := s.Err
		if err == nil {
			b.sources[s.Name], err = b.folder.Source(s.Name)
		}
		if err != nil {
			delete(b.sources, s.Name)
			b.problems = append(b.problems, b.label(s.Name)+": "+err.Error())
		}
		b.note(s)
	}
	if err := b.held.Err; err != nil {
		b.problems = append(b.problems, "What was used last is not known: "+err.Error())
	}
	for _, e := range b.held.Entries() {
		b.all = append(b.all, newSnippetEntry(e))
	}
	return nil
}

// readOwn takes over the single file and puts the own source on the list once
// there is something in it.
func (b *snippetBook) readOwn(dir string) error {
	mine, err := b.folder.Source(ownSource)
	if err != nil {
		return err
	}
	old, err := snippets.New(filepath.Join(filepath.Dir(dir), "snippets.yaml"))
	if err == nil {
		// local belongs to this device and is never a source.
		_, err = mine.Import(old, filepath.Join(dir, "local", "imported-snippets.yaml"))
	}
	if err != nil {
		b.problems = append(b.problems, err.Error())
	}
	listed, err := b.folder.Load()
	if err != nil {
		return err
	}
	b.offer = offered(listed)
	for _, e := range listed {
		if provided(e) {
			b.writes[e.Name] = false
		}
	}
	if slices.ContainsFunc(listed, func(e snippetsync.Entry) bool { return e.Name == ownSource }) {
		return nil
	}
	if _, err := os.Stat(filepath.Join(dir, ownSource)); err != nil {
		b.sources[ownSource] = mine // the first snippet makes it
		return nil
	}
	err = b.folder.Add(snippetsync.Entry{Name: ownSource, Own: true})
	if errors.Is(err, snippetsync.ErrExists) { // another program was faster
		return nil
	}
	return err
}

// note says what could not be read in a source. One of others gets a single
// line, so that its files cannot fill the window.
func (b *snippetBook) note(s snippetlist.Source) {
	problems := s.Contents.Problems
	if !s.Own && len(problems) > 1 {
		b.problems = append(b.problems, b.label(s.Name)+": "+strconv.Itoa(len(problems))+" files cannot be read, such as "+
			problems[0].Path)
		return
	}
	for _, p := range problems {
		text := p.Path + ": " + p.Err.Error()
		if s.Name != ownSource {
			text = b.label(s.Name) + ": " + text
		}
		b.problems = append(b.problems, text)
	}
}

// writable reports whether the own source may be changed.
func (b snippetBook) writable() bool { return b.sources[ownSource] != nil }

// canWrite reports whether the snippets of a source may be changed: the own
// ones always, others where the remote is known to take it, provided ones never.
func (b snippetBook) canWrite(source string) bool {
	if b.sources[source] == nil || b.own(source) {
		return b.sources[source] != nil
	}
	can, known := b.writes[source]
	if !known {
		ctx, cancel := context.WithTimeout(context.Background(), accessWait)
		defer cancel()
		is, err := b.folder.State(ctx, source)
		can = err == nil && is.Access == snippetsync.Write
		b.writes[source] = can
	}
	return can
}

// source returns a source as the list has it.
func (b snippetBook) source(name string) (snippetlist.Source, bool) {
	if b.held == nil {
		return snippetlist.Source{}, false
	}
	i := slices.IndexFunc(b.held.Sources, func(s snippetlist.Source) bool { return s.Name == name })
	if i < 0 {
		return snippetlist.Source{}, false
	}
	return b.held.Sources[i], true
}

func (b snippetBook) own(source string) bool {
	s, ok := b.source(source)
	return s.Own || !ok && source == ownSource
}

// others are the sources that are not the person's own, in the order of the list.
func (b snippetBook) others() (out []string) {
	if b.held != nil {
		for _, s := range b.held.Sources {
			if !s.Own {
				out = append(out, s.Name)
			}
		}
	}
	return out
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

// label is what a source is called. It may come from others, so it is cleaned
// where it shows.
func (b snippetBook) label(source string) string {
	if source == ownSource && b.own(source) {
		return "Mine"
	}
	if s, ok := b.source(source); ok {
		return s.Title
	}
	return source
}

// view is what the list has for q in the shell of the pane.
func (b snippetBook) view(q snippetlist.Query) snippetlist.View {
	if b.held == nil {
		return snippetlist.View{}
	}
	q.Shell = b.shell
	return b.held.View(q)
}

// away counts what is left out only because it is for another system.
func (b snippetBook) away() int {
	return b.view(snippetlist.Query{System: b.system}).Hidden - b.view(snippetlist.Query{}).Hidden
}

// more says how many snippets of others only a search finds.
func (b snippetBook) more(rest int) string {
	var names []string
	for _, name := range b.others() {
		names = append(names, b.label(name))
	}
	if n := len(names); n > 1 {
		names = []string{strings.Join(names[:n-1], ", "), names[n-1]}
	}
	return "Search finds " + strconv.Itoa(rest) + " more from " + strings.Join(names, " and ")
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
