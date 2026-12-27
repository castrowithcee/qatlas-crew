package ui

import (
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

// secretText matches what looks like a password or a token. A {{name}} or a
// variable of the shell in its place is none.
var secretText = regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{20,}|github_pat_\w{20,}|\bsk-[\w-]{20,}|AKIA[0-9A-Z]{16}|` +
	`xox[abprs]-[\w-]{10,}|-----BEGIN [A-Z ]*PRIVATE KEY|(?i:bearer)\s+[\w.~+/-]{16,}|://[^/\s:@{$]+:[^/\s@{$]{3,}@|` +
	`(?i:password|passwd|token|secret|api[_-]?key)["']?\s*[=:]\s*["']?[^\s{$<"']{6,}|(?i:--password)[= ]["']?[^\s{$<"'-][^\s"']{3,}`)

var osOrder = []string{snippets.OSLinux, snippets.OSMacOS, snippets.OSWindows}

// apply takes over what was changed, so that what the form does not show or
// was not touched stays in the file as it is.
func (f *snippetForm) apply(s *snippets.Snippet) {
	now, was, fresh := f.values(), f.start, f.old == nil && f.replace == ""
	if fresh || now.name != was.name {
		s.Name = strings.TrimSpace(now.name)
	}
	if fresh || now.text != was.text {
		s.Command = now.text
	}
	if fresh || !slices.Equal(now.tags, was.tags) {
		s.Tags = now.tags
	}
	if fresh || !slices.Equal(now.os, was.os) {
		s.OS = slices.DeleteFunc(slices.Clone(osOrder), func(o string) bool { return !slices.Contains(now.os, o) })
		if len(s.OS) == 0 {
			s.OS = nil
		}
	}
	f.applyKind(s, fresh)
	f.applyVars(s)
}

func (f *snippetForm) applyKind(s *snippets.Snippet, fresh bool) {
	changed := fresh || f.kind != f.start.kind
	if changed {
		s.Kind = ""
		if f.kind == snippets.KindText {
			s.Kind = f.kind
		}
	}
	switch {
	case f.kind == snippets.KindText:
		s.Shell = ""
	case changed || f.shell != f.start.shell:
		s.Shell = ""
		if f.shell == snippets.ShellPowerShell {
			s.Shell = f.shell
		}
	}
}

func (f *snippetForm) applyVars(s *snippets.Snippet) {
	vars := maps.Clone(s.Variables)
	if vars == nil {
		vars = map[string]snippets.Variable{}
	}
	names := placeholderNames(f.asked())
	for name, v := range f.vars {
		switch {
		case v.asked && !slices.Contains(names, name):
			delete(vars, name)
		case v.values() != v.start:
			if next := v.variable(); next.Comment == "" && next.Default == "" && len(next.Choices) == 0 {
				delete(vars, name)
			} else {
				vars[name] = next
			}
		}
	}
	if len(vars) == 0 {
		vars = nil
	}
	s.Variables = vars
}

func (f *snippetForm) save(m *Model) {
	f.commitTags(true)
	if f.kind == kindScript {
		f.saveScript(m)
		return
	}
	s := f.base
	f.apply(&s)
	if s.Name == "" || strings.TrimSpace(s.Command) == "" {
		f.say(m, "A snippet needs a name and a text.")
		return
	}
	switch _, err := s.Needs(); {
	case errors.Is(err, snippets.ErrQuoted):
		f.say(m, "A {{name}} must not stand in quotes, its value is quoted by itself.")
		return
	case err != nil:
		f.say(m, "Not saved: "+err.Error())
		return
	}
	// The warning never repeats what it found.
	if !f.warned && secretText.MatchString(s.Command) {
		f.warned = true
		f.say(m, "")
		return
	}
	saved, err := f.write(s)
	switch {
	case errors.Is(err, snippets.ErrChanged):
		f.reread(m)
	case err != nil:
		f.say(m, "Not saved: "+err.Error())
	default:
		m.syncSnippetsSoon()
		m.listSnippets(m.readSnippets(f.book.pane), saved.key())
	}
}

// write adds s to the source that was chosen or puts it in place of the one
// that is edited, and moves that one if another source was chosen.
func (f *snippetForm) write(s snippets.Snippet) (snippetEntry, error) {
	if f.old == nil {
		to := f.book.sources[f.in]
		var stored snippets.Stored
		var err error
		if o := f.origin; o != nil && f.book.sources[o.source] != nil {
			// It keeps the comments and unknown keys of the original.
			stored, err = to.AddVersion(f.book.sources[o.source], o.ID, o.Revision, s)
		} else {
			stored, err = to.Add(s)
		}
		return snippetEntry{source: f.in, Stored: stored}, err
	}
	from := f.book.sources[f.old.source]
	stored, err := from.Change(f.old.ID, f.old.Revision, s)
	if err != nil || f.in == f.old.source {
		return snippetEntry{source: f.old.source, Stored: stored}, err
	}
	// Should the move fail, the next save starts from what is written now.
	f.old = &snippetEntry{source: f.old.source, Stored: stored}
	moved, err := from.Move(stored.ID, stored.Revision, f.book.sources[f.in])
	return snippetEntry{source: f.in, Stored: moved}, err
}

// reread waits for another save after the file has changed meanwhile.
func (f *snippetForm) reread(m *Model) {
	now := m.readSnippets(f.book.pane)
	if !now.writable() {
		m.listSnippets(now, "")
		return
	}
	f.book = now
	if o := f.origin; o != nil {
		f.origin = nil // a removed original leaves a snippet like any other
		if e, ok := now.find(o.key()); ok {
			f.origin, f.base = &e, e.Snippet
			f.base.Replaces = e.source + "/" + e.ID
		}
	}
	if f.old == nil {
		f.say(m, "The file changed meanwhile and nothing was written. Save again.")
		return
	}
	e, ok := now.find(f.old.key())
	if !ok {
		f.old = nil
		f.say(m, "The snippet was removed meanwhile. Save again to add it.")
		return
	}
	f.old, f.base = &e, e.Snippet
	f.say(m, "The file changed meanwhile and nothing was written. Save again to write your change.")
}
