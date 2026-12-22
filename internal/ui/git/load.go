package git

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/diffview"
)

// restarts is how often a diff that changes while its parts are read is started
// again.
const restarts = 3

// doc is the diff the view holds, and what has to be said about it.
type doc struct {
	key      key
	revision string
	whole    bool // all parts are there
	notes    []string
	message  string // instead of the diff
}

// fetch collects the parts of one diff.
type fetch struct {
	key    key
	offset int
	tries  int
	first  api.GitDiff // the part that came first
	diff   diffview.Diff
}

// loadDiff asks for the diff of the selected entry. While a part is under way,
// it is asked for after that answer.
func (c *changes) loadDiff() {
	if !c.has {
		return
	}
	if c.fetching {
		c.stale = true
		return
	}
	c.stale = false
	if strings.HasSuffix(c.sel.path, "/") {
		c.doc = doc{key: c.sel, message: "This is a repository of its own."}
		c.diff.Reset()
		return
	}
	c.get(&fetch{key: c.sel, diff: diffview.Diff{Name: c.sel.path}})
}

func (c *changes) get(f *fetch) {
	c.fetching = true
	req := api.GitDiffRead{GitAt: c.gitAt(), Path: f.key.path, Staged: f.key.staged, Offset: f.offset}
	ask(c.a, api.MethodGitDiff, req, func(res api.GitDiff, err error) {
		c.fetching = false
		switch {
		case !c.a.live(c.at, c):
		case !c.has || f.key != c.sel:
			c.loadDiff()
		case err != nil:
			c.doc = doc{key: f.key, message: "Could not read the diff: " + reason(err)}
			c.diff.Reset()
		default:
			c.part(f, res)
		}
	})
}

// part takes one part of a diff. A diff that is shown anew grows part by part,
// one that replaces the shown one only when it is whole.
func (c *changes) part(f *fetch, res api.GitDiff) {
	switch {
	case f.offset == 0:
		f.first = res
		if c.doc.whole && c.doc.key == f.key && c.doc.revision == res.Revision {
			c.again()
			return
		}
	case res.Revision != f.first.Revision:
		if f.tries < restarts {
			c.get(&fetch{key: f.key, tries: f.tries + 1, diff: diffview.Diff{Name: f.key.path}})
		} else {
			c.again()
		}
		return
	}
	f.add(res.Hunks)
	more := res.Next > f.offset
	if !more || c.doc.key != f.key || !c.doc.whole {
		c.showDiff(f, !more)
	}
	if more {
		f.offset = res.Next
		c.get(f)
		return
	}
	c.again()
}

// again starts over if the status changed while the parts came.
func (c *changes) again() {
	if c.stale {
		c.loadDiff()
	}
}

// add puts the hunks of a part behind those before.
func (f *fetch) add(hunks []api.GitHunk) {
	for _, h := range hunks {
		lines := make([]diffview.Line, len(h.Lines))
		for i, l := range h.Lines {
			lines[i] = diffview.Line{Sign: ' '}
			if l != "" {
				lines[i] = diffview.Line{Sign: l[0], Text: l[1:]}
			}
		}
		for _, i := range h.NoBreak {
			if i >= 0 && i < len(lines) {
				lines[i].NoBreak = true
			}
		}
		for _, i := range h.Shortened {
			if i >= 0 && i < len(lines) {
				lines[i].Shortened = true
			}
		}
		if h.Resumed && len(f.diff.Hunks) > 0 {
			last := &f.diff.Hunks[len(f.diff.Hunks)-1]
			last.Lines = append(last.Lines, lines...)
			continue
		}
		f.diff.Hunks = append(f.diff.Hunks, diffview.Hunk{
			OldStart: h.OldStart, OldLines: h.OldLines, NewStart: h.NewStart, NewLines: h.NewLines,
			Section: h.Section, Lines: lines,
		})
	}
}

func (c *changes) showDiff(f *fetch, whole bool) {
	res := f.first
	d := doc{key: f.key, revision: res.Revision, whole: whole}
	if res.OldMode != "" && res.NewMode != "" && res.OldMode != res.NewMode {
		d.notes = append(d.notes, "Mode "+res.OldMode+" is now "+res.NewMode+".")
	}
	if res.Cut {
		d.notes = append(d.notes, "The diff is cut, not all of it is here.")
	}
	if slices.ContainsFunc(f.diff.Hunks, func(h diffview.Hunk) bool {
		return slices.ContainsFunc(h.Lines, func(l diffview.Line) bool { return l.Shortened })
	}) {
		d.notes = append(d.notes, "Long lines are shortened.")
	}
	switch {
	case res.Binary:
		d.message = "Binary file."
	case len(f.diff.Hunks) == 0:
		d.message = "No lines changed."
	}
	c.doc = d
	c.diff.Set(f.diff)
}
