package ui

import (
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// removeWorktree looks at what removing the worktree of a group would end and
// lose, and asks.
func (m *Model) removeWorktree(id state.ID) {
	sp, g := m.groupByID(id)
	if g == nil {
		return
	}
	path := g.Path
	m.findRepo(sp.ID, id, func(at api.GitAt) { m.checkWorktree(at, id, path, "") })
}

// findRepo calls then with the repository that has the worktree of a group. The
// group itself names it, unless its folder is gone.
func (m *Model) findRepo(space, group state.ID, then func(api.GitAt)) {
	var try func(at api.GitAt, rest []string)
	try = func(at api.GitAt, rest []string) {
		request(m, api.MethodGitWorktrees, at, func(res api.GitWorktrees, err error) {
			for _, w := range res.Worktrees {
				if w.Group == group {
					then(at)
					return
				}
			}
			switch {
			case at.Space == group:
				request(m, api.MethodGitRepos, api.GitReposList{Space: space}, func(repos api.GitRepos, err error) {
					if err != nil || len(repos.Repos) == 0 {
						m.inform("Worktrees", "The repository of this worktree was not found.")
						return
					}
					try(api.GitAt{Space: space, Repo: repos.Repos[0]}, repos.Repos[1:])
				})
			case len(rest) > 0:
				try(api.GitAt{Space: space, Repo: rest[0]}, rest[1:])
			default:
				m.inform("Worktrees", "The repository of this worktree was not found.")
			}
		})
	}
	try(api.GitAt{Space: group}, nil)
}

func (m *Model) checkWorktree(at api.GitAt, id state.ID, path, hint string) {
	request(m, api.MethodGitWorktreeCheck, api.WorktreeAt{GitAt: at, Path: path},
		func(res api.WorktreeCheck, err error) {
			if err != nil {
				m.inform("Worktree not removed", why(err))
				return
			}
			m.askRemove(at, id, res, hint)
		})
}

// askRemove always asks. Where something is lost or still runs, Cancel is the
// choice of enter. A late answer never takes the place of what the user has
// opened since, so that no enter meant for that deletes anything.
func (m *Model) askRemove(at api.GitAt, id state.ID, check api.WorktreeCheck, hint string) {
	if !m.free() {
		return
	}
	unsaved, forgo := append(m.keepNote(id), m.promptNote(id)...), m.forgoes(id)
	var lines []string
	if hint != "" {
		lines = append(lines, hint)
	}
	lines = append(append(lines, removeLines(check)...), unsaved...)
	for i, line := range lines {
		lines[i] = clean(line, false)
	}
	remove := func(m *Model) {
		forgo()
		m.runRemove(at, id, check)
	}
	risk := check.NeedsConfirm || check.Ignored > 0 || len(check.Programs) > 0 || unsaved != nil
	d := &dialog{
		title: "Delete worktree checkout?", lines: lines,
		buttons: []string{"Delete", "Cancel"}, picks: []func(*Model){remove, nil},
		lost: func(m *Model) bool { _, g := m.groupByID(id); return g == nil },
	}
	if risk {
		d.buttons, d.picks = []string{"Cancel", "Delete"}, []func(*Model){nil, remove}
	}
	m.show(d)
}

// removeLines says what a removal ends and loses.
func removeLines(c api.WorktreeCheck) []string {
	lines := []string{c.Path}
	named := func(n int, title string, names []string) {
		if n == 0 {
			return
		}
		lines = append(lines, title)
		for _, name := range names {
			lines = append(lines, "  "+name)
		}
		if n > len(names) {
			lines = append(lines, fmt.Sprintf("  and %d more", n-len(names)))
		}
	}
	named(c.Modified+c.Added,
		fmt.Sprintf("Files that will be lost: %d changed, %d new", c.Modified, c.Added), c.Files)
	named(c.Ignored, fmt.Sprintf("Ignored files that will be deleted: %d", c.Ignored), c.IgnoredNames)
	if c.Submodules {
		lines = append(lines, "Its submodules and their changes will be deleted.")
	}
	programs := func(what string, all []api.WorktreeProgram) {
		if len(all) == 0 {
			return
		}
		lines = append(lines, what+":")
		for _, p := range all {
			text := "  " + p.Name
			if p.Status != "" {
				text += " (" + p.Status + ")"
			}
			if !p.Group {
				text += ", outside this group, keeps running"
			}
			lines = append(lines, text)
		}
	}
	programs("Running agents", c.Agents)
	programs("Other running programs", c.Programs)
	switch {
	case c.Detached:
		lines = append(lines, "The head is detached: commits on no branch can be lost.")
	case c.Branch != "":
		lines = append(lines, "The branch "+c.Branch+" is kept.")
	}
	return lines
}

func (m *Model) runRemove(at api.GitAt, id state.ID, check api.WorktreeCheck) {
	wait := &dialog{title: "Removing worktree", lines: []string{"Removing the folder..."}}
	m.show(wait)
	req := api.WorktreeRemove{GitAt: at, Path: check.Path, Revision: check.Revision, Confirm: check.NeedsConfirm}
	request(m, api.MethodGitWorktreeRemove, req, func(res api.WorktreeRemoved, err error) {
		if m.pop == wait {
			m.closePopup()
		}
		switch {
		case err != nil:
			m.inform("Worktree not removed", why(err))
		case res.Check != nil:
			m.askRemove(at, id, *res.Check, res.Hint)
		case res.Status != api.ActionDone:
			m.inform("Worktree not removed", append(res.Output, res.Hint)...)
		case res.Hint != "":
			m.inform("Worktree removed", res.Hint)
		}
	})
}
