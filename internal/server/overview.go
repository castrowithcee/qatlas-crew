package server

import (
	"context"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/overview"
)

func init() { methods[api.MethodOverviewRepo] = handle((*client).overviewRepo) }

func (c *client) overviewRepo(p api.GitAt) (any, error) {
	return c.repoLater(p, func(ctx context.Context, root string) (any, error) {
		dir, err := c.fileRoot(api.FilesAt{Space: p.Space})
		if err != nil {
			return nil, err
		}
		r, err := overview.Read(ctx, root, time.Now())
		if err != nil {
			return nil, err
		}
		out := api.OverviewRepo{
			Path: r.Path, Tree: wireTree(r.Tree), Commits: r.Commits, Branches: r.Branches, Weeks: r.Weeks, Linked: r.Linked,
		}
		for _, e := range r.Recent {
			commit := wireCommit(e)
			commit.Body = ""
			out.Recent = append(out.Recent, commit)
		}
		all := make([]api.OverviewWorktree, len(r.Worktrees))
		for i, w := range r.Worktrees {
			all[i] = api.OverviewWorktree{Path: w.Path, Tree: wireTree(w.Tree)}
			all[i].Repo, all[i].Inside = repoIn(dir, w.Path)
			if w.Err != nil {
				all[i].Error = clip(w.Err.Error(), maxGitLine)
			}
		}
		out.Worktrees = fitting(all)
		return out, nil
	})
}

func wireTree(t overview.Tree) api.OverviewTree {
	return api.OverviewTree{Branch: t.Branch, Detached: t.Detached, Unborn: t.Commit == "", Upstream: t.Upstream,
		Gone: t.Gone, Ahead: t.Ahead, Behind: t.Behind, Changes: t.Changes}
}

// repoIn names path as git.repos would, if it is one of the repositories in dir. Git resolves links, so both are.
func repoIn(dir, path string) (string, bool) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", false
	}
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return "", false
	}
	rel, err := filepath.Rel(real, path)
	if err != nil {
		return "", false
	}
	if rel = filepath.ToSlash(rel); rel == "." {
		rel = ""
	}
	_, ok := githost.Repo(dir, rel)
	return rel, ok
}
