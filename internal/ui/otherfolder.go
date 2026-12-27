package ui

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// otherTab is the tab that names the folder for the areas opened from t where that is not the one of its space or
// worktree, else nil: a mirror, an area for its folder, or for a file the tab with the folder it is from.
func (m *Model) otherTab(sp *state.Space, t *state.Tab) *state.Tab {
	if t.Kind == state.KindMirror || t.Away {
		return t
	}
	if t.Kind != state.KindFile || t.Group != "" {
		return nil
	}
	if a := m.areaByID(t.ID); a != nil && a.from != "" {
		if i := slices.IndexFunc(sp.Tabs, func(o *state.Tab) bool { return o.ID == a.from }); i >= 0 {
			return sp.Tabs[i]
		}
	}
	return m.tabForDir(sp, t.Dir)
}

// tabForDir is a mirror, or an area for the folder of one, that has the folder dir, nil without one.
func (m *Model) tabForDir(sp *state.Space, dir string) *state.Tab {
	i := slices.IndexFunc(sp.Tabs, func(o *state.Tab) bool {
		return (o.Kind == state.KindMirror || o.Away) && m.dirOfOther(o) == dir
	})
	if i < 0 {
		return nil
	}
	return sp.Tabs[i]
}

// dirOfOther is the folder of an otherTab.
func (m *Model) dirOfOther(t *state.Tab) string {
	if t.Kind == state.KindMirror {
		return m.client.Pane(t.Of).Dir
	}
	return t.Dir
}

// areaFrom has p open what it names for the folder of the tab t.
func (m *Model) areaFrom(p api.TabOpen, sp *state.Space, t *state.Tab) api.TabOpen {
	p.Space, p.Group = sp.ID, t.Group
	if o := m.otherTab(sp, t); o != nil && p.Kind != state.KindFile {
		p.Of, p.Group = o.ID, ""
	}
	return p
}

// terminal is the focused pane, or the one that goes with a tab without a terminal: that of the mirror whose folder it
// shows, else the one used last in the space. It is empty if there is none.
func (m *Model) terminal() state.ID {
	sp, t := m.client.Tab()
	if t != nil && t.Terminal() == "" {
		if o := m.otherTab(sp, t); o != nil {
			dir := m.dirOfOther(o)
			for _, one := range sp.Tabs {
				if one.Kind == state.KindMirror && m.client.Pane(one.Of).Dir == dir {
					return one.Of
				}
			}
		}
	}
	return m.client.Terminal()
}

// stand is how git stands in the folder that openArea is about: that of a repository, or the sums of a folder with
// some. Both are nil without one.
func (m *Model) stand() (git *api.Git, sum *api.GitFolder) {
	sp, t := m.client.Tab()
	if t == nil {
		return nil, nil
	}
	id := cmp.Or(t.Group, sp.ID)
	if o := m.otherTab(sp, t); o != nil {
		// Nothing but this tells of a folder that is not that of a space.
		if at, ok := m.client.PaneGit(); ok && (at.Pane == t.Key() || at.Dir == m.dirOfOther(o)) {
			return at.Git, at.Folder
		}
		if o.Kind != state.KindMirror {
			return nil, nil
		}
		home, own := m.client.Home(o.Of)
		if own == nil {
			return nil, nil
		}
		id = cmp.Or(own.Group, home.ID) // until the server has told
	}
	if info, ok := m.client.Git(id); ok {
		git = &info
	}
	if all, ok := m.client.Folder(id); ok {
		sum = &all
	}
	return git, sum
}

// showsKind reports that there is something to show for a kind of area in the folder openArea is about. Only one with
// repositories has something for the overview and git.
func (m *Model) showsKind(kind state.Kind) bool {
	sp, t := m.client.Tab()
	o := m.otherTab(sp, t)
	if kind == state.KindFiles || o == nil && (len(m.areaSpace().Groups) > 0 || sp.Showing(kind, t.Group) != nil) {
		return true
	}
	if o != nil && sp.ShowingSame(state.Content{Kind: kind, Dir: m.dirOfOther(o), Away: true}, "") != nil {
		return true
	}
	git, sum := m.stand()
	return git != nil || sum != nil && sum.Repos > 0
}
