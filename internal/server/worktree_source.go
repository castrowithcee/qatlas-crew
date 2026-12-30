package server

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// trees reads the worktrees of the repository that dir or else at names. An empty Repo also means the one the folder of
// the space lies in. The space of the result is the one new groups go under, empty if a folder was named and no space
// is in its repository.
func (c *client) trees(ctx context.Context, at api.GitAt, dir string) (repoTrees, error) {
	if at.Space == "" && dir == "" {
		var err error
		if at.Space, err = c.viewedSpace(); err != nil {
			return repoTrees{}, err
		}
	}
	root, err := c.treeRoot(at, dir)
	if err != nil {
		return repoTrees{}, err
	}
	list, err := githost.Worktrees(ctx, root)
	if err != nil {
		return repoTrees{}, err
	}
	if len(list) == 0 {
		return repoTrees{}, fmt.Errorf("%w: git lists no worktree", state.ErrNotFound)
	}
	if dir != "" {
		return repoTrees{space: c.spaceIn(list[0].Path), list: list}, nil
	}
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	sp, _, err := c.s.session.FindPlace(at.Space)
	if err != nil {
		return repoTrees{}, err
	}
	return repoTrees{space: sp.ID, list: list}, nil
}

// treeRoot is a folder of the repository that dir or else at names.
func (c *client) treeRoot(at api.GitAt, dir string) (string, error) {
	switch {
	case dir != "":
		if !validDir(dir) {
			return "", invalid("the folder is not an absolute path")
		}
		dir = filepath.Clean(dir)
	case at.Repo != "":
		return c.repository(at)
	default:
		var err error
		if dir, err = c.fileRoot(api.FilesAt{Space: at.Space}); err != nil {
			return "", err
		}
	}
	root := repoRoot(dir)
	if root == "" {
		return "", fmt.Errorf("%w: no repository in the folder", state.ErrNotFound)
	}
	return root, nil
}

// viewedSpace is the space of the view that a command without a target acts on.
func (c *client) viewedSpace() (state.ID, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if viewer, err := c.viewer(); err == nil {
		if v, err := c.s.session.View(viewer); err == nil && v.Space != "" {
			return v.Space, nil
		}
	}
	return "", invalid("no space is in view, name a space or a folder")
}

// spaceIn is the first space whose folder is in the working tree at root, "" for none.
func (c *client) spaceIn(root string) state.ID {
	c.s.mu.Lock()
	var ids []state.ID
	for _, sp := range c.s.session.Spaces {
		if sp.HomeTab().Kind != state.KindMirror { // it has no folder of its own
			ids = append(ids, sp.ID)
		}
	}
	c.s.mu.Unlock()
	for _, id := range ids {
		if dir, err := c.fileRoot(api.FilesAt{Space: id}); err == nil {
			if own := repoRoot(dir); own != "" && githost.SamePath(own, root) {
				return id
			}
		}
	}
	return ""
}
