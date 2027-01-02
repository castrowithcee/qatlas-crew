package client

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// FolderRepo is the repository that the folder of a space, worktree group or tab stands for.
type FolderRepo struct {
	Folder string // the folder itself
	Repo   string // as git.repos names it, which overview.large takes
	Root   string // of the repository
}

type folderRecord struct {
	of      string // the folder asked for, as the session knows it
	repo    FolderRepo
	asking  bool
	present bool // there is such a repository
}

// FolderKey names the folder of the active tab in the requests about it, as FolderKeyOf does. It is empty without a
// tab.
func (c *Client) FolderKey() state.ID {
	sp, tab := c.Tab()
	switch {
	case tab == nil:
		return ""
	case tab.Group != "":
		return c.FolderKeyOf(tab.ID, tab.Group)
	}
	return c.FolderKeyOf(tab.ID, sp.ID)
}

// FolderKeyOf names the folder of a tab in the requests about it: place, its space or worktree group, or the tab where
// its folder is another one. Every part of the client asks under this name, so the server measures once.
func (c *Client) FolderKeyOf(tab, place state.ID) state.ID {
	for _, sp := range c.Spaces() {
		for _, t := range sp.Tabs {
			if t.ID == tab && t.Away {
				return tab
			}
		}
	}
	return place
}

// FolderRepo is the repository the folder of at is in, or the only one it holds, as last asked by AskFolderRepo.
func (c *Client) FolderRepo(at state.ID) (FolderRepo, bool) {
	r := c.folder[at]
	return r.repo, r.present
}

// AskFolderRepo asks which repository FolderRepo is, once for each folder of at. done may be nil.
func (c *Client) AskFolderRepo(at state.ID, done func()) {
	dir := c.folderDir(at)
	r, asked := c.folder[at]
	if at == "" || !c.Can(proto.CapLargeFiles) || r.asking || asked && r.of == dir {
		return
	}
	if asked { // the folder has changed, what was measured is not of it
		for key := range c.large {
			if key.space == at {
				delete(c.large, key)
			}
		}
	}
	c.noteFolder(at, folderRecord{of: dir, asking: true})
	c.Call(api.MethodGitRepos, api.GitReposList{Space: at}, func(res json.RawMessage, err error) {
		var out api.GitRepos
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		r := folderRecord{of: dir}
		if err == nil {
			r.repo, r.present = folderRepoOf(out)
		}
		c.noteFolder(at, r)
		if done != nil {
			done()
		}
	})
}

func (c *Client) noteFolder(at state.ID, r folderRecord) {
	if c.folder == nil {
		c.folder = map[state.ID]folderRecord{}
	}
	c.folder[at] = r
}

// folderRepoOf takes the repository around or at the folder, or else the only one inside.
func folderRepoOf(all api.GitRepos) (FolderRepo, bool) {
	i := slices.IndexFunc(all.Repos, func(r string) bool { return r == "" || r == ".." || strings.HasPrefix(r, "../") })
	if i < 0 {
		if len(all.Repos) != 1 {
			return FolderRepo{}, false
		}
		i = 0
	}
	repo := all.Repos[i]
	root := all.Root
	if repo != "" {
		root = path.Join(strings.ReplaceAll(root, `\`, "/"), repo)
	}
	return FolderRepo{Folder: all.Root, Repo: repo, Root: root}, true
}

// folderDir is the folder at stands for: that of the first pane of its first tab, or that of a tab.
func (c *Client) folderDir(at state.ID) string {
	for _, sp := range c.Spaces() {
		for _, t := range sp.Tabs {
			switch {
			case t.ID == at && t.Away:
				return t.Dir
			case sp.ID == at || t.Group == at:
				return c.Pane(t.Pane.ID).Dir
			}
		}
	}
	return ""
}
