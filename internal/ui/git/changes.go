package git

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The groups of the list, in their order.
const (
	groupConflict = iota
	groupStaged
	groupOpen
	groupUntracked
)

var groupNames = [...]string{"Conflicts", "Staged", "Changes", "Untracked"}

// key names the diff of a file: by its path and the side shown, or by the
// commit that changed it.
type key struct {
	path   string
	staged bool
	commit string
	span   string // of a comparison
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

	pane

	opened bool // where only one of both fits, the diff is on the screen
	layout layout

	busy    bool   // a change is under way
	again   bool   // ask for the status once more
	note    string // the last thing to tell
	level   look.Level
	writing *message // the commit message on the screen
	finder
	marked [][2]int // before the drag that marks lines
}

// listRow is a heading if entry is -1.
type listRow struct{ group, entry int }

func (a *Area) newChanges(p *place, repo string) view {
	c := &changes{a: a, at: p, repo: repo}
	c.pane = a.newPane(func() bool { return a.live(p, c) },
		func() (key, bool) { return c.sel, c.has },
		func(k key, offset int) (string, any) {
			return api.MethodGitDiff, api.GitDiffRead{GitAt: c.gitAt(), Path: k.path, Staged: k.staged, Offset: offset}
		})
	c.diff.SetSelectable(true)
	return c
}

func (c *changes) name() string { return "Changes" }

func (c *changes) typing() bool { return c.writing != nil || c.editing }

func (c *changes) gitAt() api.GitAt { return api.GitAt{Space: c.at.tab, Repo: c.repo} }

func (c *changes) refresh() {
	c.catchUp()
	if c.asking {
		return
	}
	c.asking = true
	req := api.GitStatusRead{GitAt: c.gitAt(), Revision: c.status.Revision}
	ask(c.a, api.MethodGitStatus, req, func(res api.GitStatus, err error) {
		c.asking = false
		defer c.askAgain()
		switch {
		case !c.a.live(c.at, c):
		case err != nil:
			c.failed(reason(err))
		case !res.Unchanged:
			c.took(res)
		}
	})
}

func (c *changes) askAgain() {
	if c.again {
		c.again = false
		c.refresh()
	}
}

func (c *changes) failed(why string) {
	c.err, c.status, c.loaded = why, api.GitStatus{}, false
	c.entries, c.rows = nil, nil
	c.clearDiff()
	if !c.a.alone { // where only one file shows, it comes back
		c.has, c.opened, c.inDiff = false, false, false
	}
}

// took shows a new status. The selection stays on its entry and on the same row
// of the screen, or near where it was.
func (c *changes) took(res api.GitStatus) {
	if c.a.alone {
		c.tookOne(res)
		return
	}
	index, offset := c.selected(), 0
	if index >= 0 {
		offset = c.rowOf(index) - c.top
	}
	c.status, c.loaded, c.err = res, true, ""
	c.entries, c.rows = list(c.found())
	found := slices.IndexFunc(c.entries, func(e entry) bool { return c.has && e.key == c.sel })
	if found < 0 && c.has && c.otherSide() {
		found = c.selected()
	}
	switch {
	case found >= 0:
		c.top = c.rowOf(found) - offset
		c.loadDiff()
	case len(c.entries) == 0:
		c.has, c.opened, c.inDiff = false, false, false
		c.clearDiff()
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

// otherSide goes on with the same file on the other side, where all of it is after staging it, and reports whether it is
// there.
func (c *changes) otherSide() bool {
	i := slices.IndexFunc(c.entries, func(e entry) bool { return e.path == c.sel.path })
	if i >= 0 {
		c.turnTo(c.entries[i].key)
	}
	return i >= 0
}

// turnTo selects another entry, without its diff yet.
func (c *changes) turnTo(k key) {
	before := c.a.choice(c.repo, c.sel, api.GitCommit{})
	c.sel, c.has = k, true
	c.clearDiff()
	c.a.goOn(before, c.a.choice(c.repo, k, api.GitCommit{}))
}

// list makes the entries of the changes. A file with staged and open changes is
// there twice.
func list(all []api.GitChange) (entries []entry, rows []listRow) {
	var groups [len(groupNames)][]entry
	add := func(group int, staged bool, ch api.GitChange) {
		groups[group] = append(groups[group], entry{key{path: ch.Path, staged: staged}, group, ch})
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
	c.turnTo(e.key)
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
	c.a.hand(c.a.choice(c.repo, c.sel, api.GitCommit{}), false)
}

// bring reveals the selected entry where the list shows and the wheel had taken the entry out of it.
func (c *changes) bring() bool {
	row := c.rowOf(c.selected())
	if row < 0 || c.layout.listRows == 0 || !c.layout.wide && c.opened || row >= c.top && row < c.top+c.layout.listRows {
		return false
	}
	c.reveal(row)
	return true
}

// reveal scrolls the list so that row shows, with the heading above it.
func (c *changes) reveal(row int) {
	if row > 0 && c.rows[row-1].entry < 0 {
		c.top = min(c.top, row-1)
	}
	c.top = min(c.top, row)
	c.top = max(c.top, row-max(c.layout.listRows, 1)+1)
}
