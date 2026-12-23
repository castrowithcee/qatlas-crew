package client

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestSidebarStateFollowsEvents(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	space, tab := c.Tab()
	until := func(what string, ok func() bool) {
		t.Helper()
		testutil.WaitFor(t, deadline, what, func() bool {
			if err := c.Sync(); err != nil {
				t.Fatal(err)
			}
			return ok()
		})
	}
	s.SetAgents(space.ID, api.AgentBlocked)
	s.SetAgents(tab.ID, api.AgentWorking)
	s.Describe(api.Pane{ID: c.Focused(), Status: api.StatusRunning, Program: "vim"})
	until("the status", func() bool {
		return c.AgentStatus(space.ID) == api.AgentBlocked && c.AgentStatus(tab.ID) == api.AgentWorking &&
			c.Pane(c.Focused()).Program == "vim"
	})
	s.SetGit(space.ID, api.Git{Branch: "main", Ahead: 1})
	until("the branch", func() bool { got, ok := c.Git(space.ID); return ok && got.Ahead == 1 })
	s.SetGit(space.ID, api.Git{})
	until("no branch", func() bool { _, ok := c.Git(space.ID); return !ok })

	s.SetFolder(space.ID, api.GitFolder{Repos: 3, Dirty: 1})
	until("the folder", func() bool { got, ok := c.Folder(space.ID); return ok && got.Repos == 3 })
	s.SetFolder(space.ID, api.GitFolder{})
	until("no folder", func() bool { _, ok := c.Folder(space.ID); return !ok })
	s.SetPaneGit(api.PaneGit{Pane: c.Focused(), Dir: "/work", Git: &api.Git{Branch: "main", Files: 2}})
	until("the pane", func() bool {
		at, ok := c.PaneGit()
		return ok && at.Pane == c.Focused() && at.Git != nil && at.Git.Files == 2
	})

	s.SetDirs(api.Dirs{Path: "/work"})
	var listed api.Dirs
	c.ListDirs("", func(d api.Dirs, err error) {
		if err != nil {
			t.Error(err)
		}
		listed = d
	})
	until("the folders", func() bool { return listed.Path == "/work" })
}
