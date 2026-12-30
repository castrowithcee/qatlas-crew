// Package overview reads how a repository stands. It reads local data only and never fetches.
package overview

import (
	"context"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

// recentCommits is how many of the last commits are read.
const recentCommits = 3

// activeWeeks is how many weeks of commits are counted.
const activeWeeks = 12

// Tree is how a working tree stands. Without a commit, Commit is empty.
type Tree struct {
	Path          string
	Branch        string
	Commit        string
	Detached      bool
	Upstream      string
	Gone          bool // the upstream no longer exists
	Ahead, Behind int
	Changes       int
}

// Worktree is a linked working tree of a repository. Err says why it could not be read.
type Worktree struct {
	Tree
	Err error
}

// Repo is how a repository stands.
type Repo struct {
	Tree
	Commits  int
	Branches int // local ones
	Recent   []git.LogEntry
	Weeks    []int // commits in each of the last weeks, the oldest first
	// Linked says that root is a linked working tree, whose repository lists the others.
	Linked    bool
	Worktrees []Worktree
}

// Read asks for everything about the working tree root, one git after the other.
func Read(ctx context.Context, root string, now time.Time) (Repo, error) {
	var r Repo
	var err error
	if r.Tree, err = tree(ctx, root); err != nil {
		return r, err
	}
	if r.Commit != "" {
		if r.Commits, err = git.Count(ctx, githost.Local, githost.Path(root)); err != nil {
			return r, err
		}
		if r.Recent, err = git.Log(ctx, githost.Local, githost.Path(root), "", "", 0, recentCommits); err != nil {
			return r, err
		}
		if r.Weeks, err = weekly(ctx, githost.Local, root, now, activeWeeks); err != nil {
			return r, err
		}
	}
	gone, err := r.branches(ctx, root)
	if err != nil {
		return r, err
	}
	if err := r.worktrees(ctx, root); err != nil {
		return r, err
	}
	r.mark(gone)
	return r, nil
}

func tree(ctx context.Context, root string) (Tree, error) {
	w, err := git.Status(ctx, githost.Local, githost.Path(root))
	if err != nil {
		return Tree{}, err
	}
	return Tree{Path: root, Branch: w.Branch, Commit: w.Commit, Detached: w.Detached, Upstream: w.Upstream,
		Ahead: w.Ahead, Behind: w.Behind, Changes: len(w.Changes)}, nil
}

// branches counts the local branches and returns those whose upstream no longer exists.
func (r *Repo) branches(ctx context.Context, root string) (map[string]bool, error) {
	all, err := git.Branches(ctx, githost.Local, githost.Path(root))
	if err != nil {
		return nil, err
	}
	gone := map[string]bool{}
	for _, b := range all {
		if !b.Remote {
			r.Branches++
			gone[b.Name] = b.Gone
		}
	}
	return gone, nil
}

func (r *Repo) mark(gone map[string]bool) {
	r.Gone = !r.Detached && gone[r.Branch]
	for i := range r.Worktrees {
		t := &r.Worktrees[i].Tree
		t.Gone = !t.Detached && gone[t.Branch]
	}
}

// worktrees reads the linked working trees. One that fails does not fail the repository.
func (r *Repo) worktrees(ctx context.Context, root string) error {
	list, err := githost.Worktrees(ctx, root)
	if err != nil || len(list) == 0 {
		return err
	}
	// The first one is the repository itself. For a submodule git names its git folder there, so root is looked for
	// among the others.
	for _, w := range list[1:] {
		if githost.SamePath(w.Path, root) {
			r.Linked = true
			return nil
		}
	}
	for _, w := range list[1:] {
		t, err := tree(ctx, w.Path)
		if err != nil {
			if cause := context.Cause(ctx); cause != nil {
				return cause
			}
			t = Tree{Path: w.Path, Branch: w.Branch, Detached: w.Detached}
		}
		r.Worktrees = append(r.Worktrees, Worktree{Tree: t, Err: err})
	}
	return nil
}
