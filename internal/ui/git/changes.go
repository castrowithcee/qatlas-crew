package git

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/diffview"
)

// The groups of the list, in their order.
const (
	groupConflict = iota
	groupStaged
	groupOpen
	groupUntracked
)

var groupNames = [...]string{"Conflicts", "Staged", "Changes", "Untracked"}

// key names an entry: a change by its path and the side shown.
type key struct {
	path   string
	staged bool
}

type entry struct {
	key
	group  int
	change api.GitChange
}

// changes is the view of what is not committed: a list and the diff of the
// selected entry.
type changes struct {
	a    *Area
	at   *place
	repo string

	status  api.GitStatus
	loaded  bool
	asking  bool // the status is asked for right now
	err     string
	entries []entry
	rows    []listRow
	sel     key
	has     bool // an entry is selected
	top     int  // first row on the screen

	diff     *diffview.View
	doc      doc
	fetching bool // a part of a diff is asked for right now
	stale    bool // ask again once that answer has come

	inDiff bool // the keys move the diff
	opened bool // where only one of both fits, the diff is on the screen
	layout layout
}

// listRow is a heading if entry is -1.
type listRow struct{ group, entry int }

func (a *Area) newChanges(p *place, repo string) view {
	return &changes{a: a, at: p, repo: repo, diff: diffview.New(a.styles, a.syntax)}
}

func (c *changes) name() string { return "Changes" }

func (c *changes) gitAt() api.GitAt { return api.GitAt{Space: c.at.space, Repo: c.repo} }

func (c *changes) refresh() {
	// An answer that came while the area was away was dropped.
	if c.has && !c.fetching && !c.doc.whole && c.doc.message == "" {
		c.loadDiff()
	}
	if c.asking {
		return
	}
	c.asking = true
	req := api.GitStatusRead{GitAt: c.gitAt(), Revision: c.status.Revision}
	ask(c.a, api.MethodGitStatus, req, func(res api.GitStatus, err error) {
		c.asking = false
		switch {
		case !c.a.live(c.at, c):
		case err != nil:
			c.failed(reason(err))
		case !res.Unchanged:
			c.took(res)
		}
	})
}

func (c *changes) failed(why string) {
	c.err, c.status, c.loaded = why, api.GitStatus{}, false
	c.entries, c.rows, c.has, c.opened, c.inDiff = nil, nil, false, false, false
	c.diff.Reset()
	c.doc = doc{}
}

// took shows a new status. The selection stays on its entry and on the same row
// of the screen, or near where it was.
func (c *changes) took(res api.GitStatus) {
	index, offset := c.selected(), 0
	if index >= 0 {
		offset = c.rowOf(index) - c.top
	}
	c.status, c.loaded, c.err = res, true, ""
	c.entries, c.rows = list(res.Changes)
	found := slices.IndexFunc(c.entries, func(e entry) bool { return c.has && e.key == c.sel })
	switch {
	case found >= 0:
		c.top = c.rowOf(found) - offset
		c.loadDiff()
	case len(c.entries) == 0:
		c.has, c.opened, c.inDiff = false, false, false
		c.diff.Reset()
		c.doc = doc{}
	default:
		if c.has {
			c.opened, c.inDiff = false, false
		}
		c.choose(max(min(index, len(c.entries)-1), 0))
		if index >= 0 {
			c.top = c.rowOf(c.selected()) - offset
		}
	}
}

// list makes the entries of the changes. A file with staged and open changes is
// there twice.
func list(all []api.GitChange) (entries []entry, rows []listRow) {
	var groups [len(groupNames)][]entry
	add := func(group int, staged bool, ch api.GitChange) {
		groups[group] = append(groups[group], entry{key{ch.Path, staged}, group, ch})
	}
	for _, ch := range all {
		switch {
		case ch.Unmerged:
			add(groupConflict, false, ch)
		case ch.Untracked:
			add(groupUntracked, false, ch)
		default:
			if ch.Index != "" {
				add(groupStaged, true, ch)
			}
			if ch.Tree != "" {
				add(groupOpen, false, ch)
			}
		}
	}
	for group, of := range groups {
		if len(of) > 0 {
			rows = append(rows, listRow{group, -1})
		}
		for _, e := range of {
			rows = append(rows, listRow{group, len(entries)})
			entries = append(entries, e)
		}
	}
	return entries, rows
}

// selected is the index of the selected entry, -1 for none.
func (c *changes) selected() int {
	if !c.has {
		return -1
	}
	return slices.IndexFunc(c.entries, func(e entry) bool { return e.key == c.sel })
}

func (c *changes) rowOf(index int) int {
	return slices.IndexFunc(c.rows, func(r listRow) bool { return r.entry == index })
}

// choose selects an entry and loads its diff.
func (c *changes) choose(index int) {
	e := c.entries[index]
	if c.has && e.key == c.sel {
		return
	}
	c.sel, c.has = e.key, true
	c.diff.Reset()
	c.doc = doc{}
	c.loadDiff()
}

// move selects the entry by steps away and keeps it on the screen.
func (c *changes) move(by int) {
	if len(c.entries) == 0 {
		return
	}
	i := max(min(c.selected()+by, len(c.entries)-1), 0)
	c.choose(i)
	c.reveal(c.rowOf(i))
}

// reveal scrolls the list so that row shows, with the heading above it.
func (c *changes) reveal(row int) {
	if row > 0 && c.rows[row-1].entry < 0 {
		c.top = min(c.top, row-1)
	}
	c.top = min(c.top, row)
	c.top = max(c.top, row-max(c.layout.listRows, 1)+1)
}
