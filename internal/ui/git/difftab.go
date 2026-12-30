package git

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/diffview"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// chosen is what a list hands to the tab for diffs: a side of a changed file, or a commit.
type chosen struct {
	from *Area // to ask anew once the tab has changed something
	repo string
	name string // of the repository, "" for the only one
	key
	info api.GitCommit
	spec rangeSpec // of a comparison, if key.span is set
}

func (c chosen) same(other chosen) bool { return c.repo == other.repo && c.key == other.key }

// NewDiff returns the area of the tab for diffs. It has no lists, and shows what those of another area hand to it.
func NewDiff(c *client.Client) *Area {
	a := New(c)
	a.alone = true
	return a
}

// ShowDiff implements ui.DiffShower.
func (a *Area) ShowDiff(what any) {
	if two, ok := what.(diffview.Compared); ok && a.alone {
		a.one, a.at.views, a.at.view = chosen{}, []view{a.newCompared(two)}, 0
		return
	}
	one, ok := what.(chosen)
	if c, commit := what.(ui.CommitShown); commit {
		one, ok = chosen{repo: c.Repo, key: key{commit: c.ID}, info: api.GitCommit{ID: c.ID, Subject: c.Subject}}, true
	}
	if !ok || !a.alone {
		return
	}
	other := a.one.repo != one.repo
	a.one = one
	if one.span != "" {
		a.showOne(one)
	} else if one.commit != "" {
		h, ok := a.current().(*history)
		if !ok || other {
			h = a.newHistory(a.at, one.repo).(*history)
			a.at.views = []view{h}
		}
		if h.commit == nil || h.commit.info.ID != one.commit {
			h.commit = h.newCommit(one.info)
		}
	} else {
		c, ok := a.current().(*changes)
		if !ok || other {
			c = a.newChanges(a.at, one.repo).(*changes)
			a.at.views = []view{c}
		}
		c.pick(one.key)
	}
	a.askAnew()
}

// askAnew reads what is shown again after something has changed, also if a question from before is still open.
func (a *Area) askAnew() {
	if !a.shown || len(a.at.views) == 0 {
		return
	}
	if c, ok := a.at.views[0].(*changes); ok {
		c.reread()
		return
	}
	a.at.views[0].refresh()
}

// Title implements ui.Titled.
func (a *Area) Title() string {
	if !a.alone || a.at.views == nil {
		return ""
	}
	if a.one.span != "" {
		return a.one.spec.title()
	}
	if c, ok := a.current().(*compared); ok {
		return look.BaseName(c.shown.Name)
	}
	if a.one.commit != "" {
		return short(a.one.commit)
	}
	return look.BaseName(a.one.path)
}

// oneTitle is the head of the tab for diffs in room cells.
func (a *Area) oneTitle(room int) string {
	if c, ok := a.current().(*compared); ok {
		return a.styles.Render(tui.StyleTitle, a.styles.TruncateLeft(tui.Escape(c.shown.Name), room))
	}
	var line string
	if a.one.name != "" {
		line = a.styles.Render(tui.StyleHint, a.styles.Truncate(tui.Escape(a.one.name), room)) + strings.Repeat(" ", look.HeadGap)
	}
	if a.one.commit != "" {
		line += a.styles.Render(tui.StyleTitle, tui.Escape(short(a.one.commit))) + strings.Repeat(" ", look.HeadGap)
		return ansi.Truncate(line+tui.Escape(a.one.info.Subject), max(room, 0), "…")
	}
	path := tui.Escape(a.one.path)
	if a.current().(*changes).sel.staged {
		path += " (staged)"
	}
	line += a.styles.Render(tui.StyleTitle, a.styles.TruncateLeft(path, max(room-width(line), 0)))
	return ansi.Truncate(line, max(room, 0), "")
}

// besideList reports that a diff shows beside its list in width cells.
func (a *Area) besideList(width int) bool { return width >= wideFrom && !a.apart }

// setApart moves the diffs into their tab, or back beside or behind the lists.
func (a *Area) setApart(apart bool) {
	a.apart = apart
	now, ok := a.selected()
	if apart {
		a.at.compared = nil
	}
	for _, v := range a.at.views {
		switch v := v.(type) {
		case *changes:
			v.clearDiff()
			v.back()
			if a.shown {
				v.catchUp()
			}
		case *history:
			if apart {
				v.commit = nil
			}
		}
	}
	if ok && a.one.key != (key{}) {
		a.hand(now, false)
	}
}

// selected is what is chosen in the shown view, false for nothing.
func (a *Area) selected() (chosen, bool) {
	switch v := a.current().(type) {
	case *compare:
		return a.rangeChoice(v.repo, v.spec), true
	case *changes:
		return a.choice(v.repo, v.sel, api.GitCommit{}), v.has
	case *history:
		if v.commit != nil {
			return a.choice(v.repo, key{commit: v.commit.info.ID}, v.commit.info), true
		}
	}
	return chosen{}, false
}

func (a *Area) choice(repo string, k key, info api.GitCommit) chosen {
	one := chosen{from: a, repo: repo, key: k, info: info}
	if len(a.at.repos) > 1 {
		one.name = look.RepoName(a.at.root, repo)
	}
	return one
}

// hand gives what is chosen to the tab, and with open brings that up.
func (a *Area) hand(one chosen, open bool) {
	if a.apart {
		a.one = one
		a.host.ShowDiff(one, open)
	}
}

// goOn has the tab go on with now if it was handed before, whose place in the list now has.
func (a *Area) goOn(before, now chosen) {
	if a.one.key != (key{}) && a.one.same(before) {
		a.hand(now, false)
	}
}

// tellOthers has the list ask anew after a change in the tab, and the tab after one in the list.
func (a *Area) tellOthers() {
	switch from := a.one.from; {
	case a.alone && from != nil:
		from.askAnew()
	case a.apart && a.one.key != (key{}):
		a.host.ShowDiff(a.one, false)
	}
}

// pick shows a side of a file in the tab for diffs.
func (c *changes) pick(k key) {
	c.opened, c.inDiff = true, true
	if c.has && c.sel == k {
		return
	}
	c.sel, c.has = k, true
	c.clearDiff()
	c.loadDiff()
}

// tookOne shows a new status in the tab for diffs, which stays with its file.
func (c *changes) tookOne(res api.GitStatus) {
	c.status, c.loaded, c.err = res, true, ""
	c.entries, c.rows = list(res.Changes)
	if c.selected() < 0 && !c.otherSide() {
		c.clearDiff()
		c.doc.message = "No changes are left in this file. Choose another one in Git."
		return
	}
	c.loadDiff()
}
