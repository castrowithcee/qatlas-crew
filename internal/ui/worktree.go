// The worktree entries follow herdr (src/client/shell/context_menu.rs and
// worktrees.rs), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// RepoArea is an area that knows whether a space holds repositories, also
// below a folder that is none itself.
type RepoArea interface {
	Area
	HasRepos(space *state.Space) bool
}

// request sends a request and decodes its answer, which a later Sync brings.
func request[T any](m *Model, method string, params any, done func(T, error)) {
	m.client.Call(method, params, func(res json.RawMessage, err error) {
		var out T
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		done(out, err)
	})
}

// why is what the server said about a refusal.
func why(err error) string {
	var refused *proto.Error
	if errors.As(err, &refused) {
		return refused.Message
	}
	return err.Error()
}

// inform shows a notice.
func (m *Model) inform(title string, lines ...string) {
	for i, line := range lines {
		lines[i] = clean(line, false)
	}
	m.show(&dialog{title: title, lines: lines})
}

// free reports that nothing else has the keyboard alone, so a late answer may
// open something.
func (m *Model) free() bool {
	return m.pop == nil && m.prompt == nil && m.picker == nil && m.float == nil && m.rename == nil
}

func (m *Model) groupByID(id state.ID) (*state.Space, *state.Group) {
	for _, sp := range m.client.Spaces() {
		for _, g := range sp.Groups {
			if g.ID == id {
				return sp, g
			}
		}
	}
	return nil, nil
}

// hasRepo reports whether the worktree entries make sense for a space.
func (m *Model) hasRepo(sp *state.Space) bool {
	if _, ok := m.client.Git(sp.ID); ok || len(sp.Groups) > 0 {
		return true
	}
	return slices.ContainsFunc(m.areas.list, func(a Area) bool {
		r, ok := a.(RepoArea)
		return ok && r.HasRepos(sp)
	})
}

func (m *Model) worktreeEntries(sp *state.Space) []entry {
	if !m.hasRepo(sp) {
		return nil
	}
	id := sp.ID
	return []entry{
		{label: "New worktree...", run: func(m *Model) { m.newWorktree(id) }, key: m.boundKey("new_worktree", 0)},
		{label: "Open worktree...", run: func(m *Model) { m.openWorktree(id) }, key: m.boundKey("open_worktree", 0),
			as: "Open a worktree"},
	}
}

// groupMenu opens the menu of a worktree group.
func (m *Model) groupMenu(id state.ID, x, y int) {
	if _, g := m.groupByID(id); g == nil {
		return
	}
	lost := func(m *Model) bool { _, g := m.groupByID(id); return g == nil }
	entries := []entry{{label: "Open", run: func(m *Model) { m.openEntry(id) }, as: "Open entry"}, sep}
	entries = append(entries, m.pathEntries(api.PathAt{FilesAt: api.FilesAt{Space: id}})...)
	m.openMenu(x, y, lost, append(entries, sep,
		entry{label: "Close", run: func(m *Model) { m.askCloseGroup(id) }, as: "Close the space"},
		entry{label: "Delete worktree checkout...", run: func(m *Model) { m.removeWorktree(id) },
			key: m.boundKey("remove_worktree", 0), as: "Delete the worktree checkout"}))
}

func (m *Model) askCloseGroup(id state.ID) {
	if _, g := m.groupByID(id); g != nil {
		m.askClose("Close worktree group?",
			`All programs in "`+clean(g.Name, false)+`" will end. The folder and the branch stay.`,
			api.MethodGroupClose, id, id, func(m *Model) bool { _, g := m.groupByID(id); return g == nil })
	}
}

// chooseRepo calls then with the repository of a space, asking which one if it
// holds several.
func (m *Model) chooseRepo(space state.ID, then func(*Model, api.GitAt)) {
	request(m, api.MethodGitRepos, api.GitReposList{Space: space}, func(res api.GitRepos, err error) {
		if !m.free() {
			return
		}
		switch {
		case err != nil:
			m.inform("Worktrees", why(err))
		case len(res.Repos) == 0:
			m.inform("Worktrees", "There is no repository in this space.")
		case len(res.Repos) == 1:
			then(m, api.GitAt{Space: space, Repo: res.Repos[0]})
		default:
			entries := make([]entry, len(res.Repos))
			for i, repo := range res.Repos {
				label := clean(repo, false)
				if repo == "" {
					label = "(folder of the space)"
				}
				at := api.GitAt{Space: space, Repo: repo}
				entries[i] = entry{label: label, run: func(m *Model) { then(m, at) }}
			}
			m.openMenu(0, 0, nil, entries)
		}
	})
}

// currentGroup is the space and group of the shown tab.
func (m *Model) currentGroup() (space, group state.ID) {
	sp, tab := m.client.Tab()
	if tab == nil {
		return "", ""
	}
	return sp.ID, tab.Group
}

func newWorktreeAction(m *Model) {
	space, _ := m.currentGroup()
	m.newWorktree(space)
}

func openWorktreeAction(m *Model) {
	space, _ := m.currentGroup()
	m.openWorktree(space)
}

func removeWorktreeAction(m *Model) {
	if _, group := m.currentGroup(); group != "" {
		m.removeWorktree(group)
	} else {
		m.inform("Worktrees", "This tab is not in a worktree.")
	}
}
