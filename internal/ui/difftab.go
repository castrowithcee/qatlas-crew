package ui

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/diffview"
)

// A space, and each of its worktrees, has one tab for diffs. The server knows no more of it than its folder. What it
// shows comes from the view of the second sidebar for the same folder.

// DiffsApart tells a view of the second sidebar whether what is chosen in it goes to Host.ShowDiff, for the view stands
// beside the tabs, or shows in the view itself. The latter holds until it is told otherwise.
type DiffsApart bool

// DiffShower is the area of a tab for diffs.
type DiffShower interface {
	Area
	// ShowDiff takes what the view gave to Host.ShowDiff.
	ShowDiff(what any)
}

// CommitShown is a commit that a DiffShower takes beside what Host.ShowDiff gives.
type CommitShown struct {
	Repo, ID, Subject string // Repo as git.repos names it, Subject is untrusted
}

// Titled is an area that gives its tab a name, "" for the usual one.
type Titled interface{ Title() string }

// diffsApart reports that a view has the tab for diffs. A server that does not know it leaves them in the view.
func (m *Model) diffsApart(a *areaTab) bool {
	return a.docked() && m.dockSize() > 0 && m.client.Diffs()
}

// tellApart tells a view that shows where its diffs go, if that is new.
func (m *Model) tellApart(a *areaTab) {
	if now := m.diffsApart(a); now != a.apart {
		a.apart = now
		m.deliver(a, DiffsApart(now))
	}
}

func (h areaHost) ShowDiff(what any, open bool) {
	m := h.m
	_, compared := what.(diffview.Compared) // which also a tab with the files shows
	if h.gone() || m.away() || !m.diffsApart(h.of) && !(compared && m.client.Diffs()) {
		return
	}
	h.of.diff = what
	if sp := m.spaceByID(h.of.space); sp != nil {
		if t := sp.ShowingSame(h.of.diffContent(), h.of.group); t != nil {
			if a := m.areaByID(t.ID); a != nil {
				m.giveDiff(a, what)
				open = open && !a.told // in another group it is in sight already
			}
		}
	}
	if open {
		m.openDiff(h.of)
	}
}

func (a *areaTab) diffContent() state.Content {
	return state.Content{Kind: state.KindDiff, Dir: a.Dir, Away: a.Away}
}

func (m *Model) giveDiff(a *areaTab, what any) {
	if d, ok := a.Area.(DiffShower); ok {
		d.ShowDiff(what)
		m.relayout() // the tab may have another name
	}
}

// fillDiff gives a new area of a tab for diffs what was chosen last in the view for its folder.
func (m *Model) fillDiff(a *areaTab) {
	i := slices.IndexFunc(m.areas.tabs, func(v *areaTab) bool {
		return v.diff != nil && v.space == a.space && v.group == a.group && v.diffContent().Same() == a.Same()
	})
	if d, ok := a.Area.(DiffShower); ok && i >= 0 {
		d.ShowDiff(m.areas.tabs[i].diff)
	}
}

// openDiff brings up the tab for the diffs of a view, wherever it is, or makes one in the active group. The keyboard
// stays where it is.
func (m *Model) openDiff(view *areaTab) {
	p := api.TabOpen{Kind: state.KindDiff, Space: view.space, Group: view.group, Stack: m.client.Stack()}
	if view.Away {
		p.Of = cmp.Or(view.asks, view.tab)
	}
	on := m.client
	m.dock.follows = m.viewWithKeys() != ""
	m.client.OpenTab(p, func(_ api.TabOpened, err error) {
		if err != nil && on.still() {
			m.refused(reasonOf(err))
		}
	})
	m.client.Ordered(func() {
		if _, t := m.client.Tab(); t != nil && m.dock.follows {
			m.dock.over, m.dock.follows = t.ID, false
		}
		m.relayout()
	})
}

// tabName is TabName, or what the area of the tab calls it, which only the machine that shows can tell.
func (m *Model) tabName(c *client.Client, sp *state.Space, t *state.Tab) string {
	if a := m.areaByID(t.ID); a != nil && t.Name == "" && c == m.client.Client {
		if n, ok := a.Area.(Titled); ok && n.Title() != "" {
			return clean(n.Title(), false) + folderSuffix(sp, t)
		}
	}
	return TabName(c, sp, t)
}

// ShowCommit opens the tab for diffs of the folder of the area with a commit of one of its repositories.
func (h areaHost) ShowCommit(c CommitShown) {
	if h.gone() {
		return
	}
	if !h.m.client.Diffs() {
		h.m.tellOutdated(h.m.machine.now.ID, "Showing a commit")
		return
	}
	p := api.TabOpen{Kind: state.KindDiff, Space: h.of.space, Of: h.of.tab, Stack: h.m.client.Stack()}
	h.m.openTab(p, func(a *areaTab) { h.m.giveDiff(a, c) })
}
