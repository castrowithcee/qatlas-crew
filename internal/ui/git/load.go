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

// pane is the diff of one file that a view shows: it reads it in parts, draws
// it and moves in it. Changes and the files of a commit share it.
type pane struct {
	a    *Area
	live func() bool        // an answer is still wanted
	want func() (key, bool) // the file whose diff is selected
	read func(k key, offset int) (method string, params any)

	diff     *diffview.View
	doc      doc
	fetching bool // a part of a diff is asked for right now
	stale    bool // ask again once that answer has come
	inDiff   bool // the keys move the diff

	diffX, diffW      int // of the last drawing, diffW is 0 while the diff is not there
	diffTop, diffRows int
}

func (a *Area) newPane(live func() bool, want func() (key, bool), read func(key, int) (string, any)) pane {
	return pane{a: a, live: live, want: want, read: read, diff: diffview.New(a.styles, a.syntax)}
}

// clearDiff shows nothing, from the top.
func (p *pane) clearDiff() {
	p.diff.Reset()
	p.doc = doc{}
}

// loadDiff asks for the diff of the selected file. While a part is under way,
// it is asked for after that answer, and out of sight not at all.
func (p *pane) loadDiff() {
	k, ok := p.want()
	if !ok || !p.a.shown || p.a.apart {
		return
	}
	if p.fetching {
		p.stale = true
		return
	}
	p.stale = false
	if strings.HasSuffix(k.path, "/") {
		p.doc = doc{key: k, message: "This is a repository of its own."}
		p.diff.Reset()
		return
	}
	p.get(&fetch{key: k, diff: diffview.Diff{Name: k.path}})
}

// catchUp asks again for a diff whose answer was dropped while the area was away.
func (p *pane) catchUp() {
	if !p.fetching && !p.doc.whole && p.doc.message == "" {
		p.loadDiff()
	}
}

func (p *pane) get(f *fetch) {
	p.fetching = true
	method, req := p.read(f.key, f.offset)
	ask(p.a, method, req, func(res api.GitDiff, err error) {
		p.fetching = false
		if !p.live() {
			return
		}
		switch now, ok := p.want(); {
		case !ok || f.key != now:
			p.loadDiff()
		case err != nil:
			p.doc = doc{key: f.key, message: "Could not read the diff: " + reason(err)}
			p.diff.Reset()
		default:
			p.part(f, res)
		}
	})
}

// part takes one part of a diff. A diff that is shown anew grows part by part,
// one that replaces the shown one only when it is whole.
func (p *pane) part(f *fetch, res api.GitDiff) {
	switch {
	case f.offset == 0:
		f.first = res
		if p.doc.whole && p.doc.key == f.key && p.doc.revision == res.Revision {
			p.again()
			return
		}
	case res.Revision != f.first.Revision:
		if f.tries < restarts {
			p.get(&fetch{key: f.key, tries: f.tries + 1, diff: diffview.Diff{Name: f.key.path}})
		} else {
			p.again()
		}
		return
	}
	f.add(res.Hunks)
	more := res.Next > f.offset
	if !more || p.doc.key != f.key || !p.doc.whole {
		p.showDiff(f, !more)
	}
	if more {
		f.offset = res.Next
		p.get(f)
		return
	}
	p.again()
}

// again starts over if the status changed while the parts came.
func (p *pane) again() {
	if p.stale {
		p.loadDiff()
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

func (p *pane) showDiff(f *fetch, whole bool) {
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
	p.doc = d
	p.diff.Set(f.diff)
}
