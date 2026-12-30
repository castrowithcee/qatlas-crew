// Package githost is the git of this device as the server and the overview ask it. The kit takes paths with slashes,
// so the functions here take and return those of the system.
package githost

import (
	"context"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"
)

var (
	// Local starts git for what somebody waits for or looks at.
	Local = git.Local(git.LocalOptions{})
	// Background starts git with a low priority, for work nobody waits for.
	Background = git.Local(git.LocalOptions{LowPriority: true})
)

// Path is dir as the kit takes it.
func Path(dir string) string { return fsys.ParsePath(dir) }

func native(dir string) string { return fsys.Native("", dir) }

// IsRoot is git.IsRoot.
func IsRoot(dir string) bool { return git.IsRoot(context.Background(), Local, Path(dir)) }

// Repo is git.Repo.
func Repo(root, rel string) (string, bool) {
	dir, ok := git.Repo(context.Background(), Local, Path(root), rel)
	return native(dir), ok
}

// Repos is git.Repos.
func Repos(ctx context.Context, root string) ([]string, error) {
	all, err := git.Repos(ctx, Local, Path(root))
	for i := range all {
		all[i] = native(all[i])
	}
	return all, err
}

// Worktrees is git.Worktrees.
func Worktrees(ctx context.Context, root string) ([]git.Worktree, error) {
	all, err := git.Worktrees(ctx, Local, Path(root))
	for i := range all {
		all[i].Path = native(all[i].Path)
	}
	return all, err
}

// SamePath is git.SamePath.
func SamePath(a, b string) bool { return git.SamePath(context.Background(), Local, Path(a), Path(b)) }
