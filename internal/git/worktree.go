package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Worktree is a working tree of a repository, the one it was made with or one linked to it.
type Worktree struct {
	// Path is the root of the working tree.
	Path string
	// Head is the commit that is checked out, and Branch the branch without refs/heads/, empty where Detached.
	Head, Branch string
	Detached     bool
	// Main is the working tree of the repository itself, the first one git lists. Bare is a repository without one.
	Main, Bare bool
	// Locked and Prunable say that the state holds, LockedBy and PrunableBy carry the reason where git names one.
	Locked, Prunable     bool
	LockedBy, PrunableBy string
}

// ErrMainWorktree means a request to remove the working tree of the repository itself.
var ErrMainWorktree = errors.New("the main working tree cannot be removed")

// Worktrees lists the working trees of the repository root belongs to, the main one first. It changes nothing.
func Worktrees(ctx context.Context, root string) ([]Worktree, error) {
	out, err := run(ctx, root, nil, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var all []Worktree
	var w *Worktree
	for field := range strings.SplitSeq(out, "\x00") {
		key, value, _ := strings.Cut(field, " ")
		if key == "worktree" {
			all = append(all, Worktree{Path: filepath.Clean(filepath.FromSlash(value)), Main: len(all) == 0})
			w = &all[len(all)-1]
			continue
		}
		if w == nil {
			continue
		}
		switch key {
		case "HEAD":
			w.Head = value
		case "branch":
			w.Branch = strings.TrimPrefix(value, heads)
		case "detached":
			w.Detached = true
		case "bare":
			w.Bare = true
		case "locked":
			w.Locked, w.LockedBy = true, value
		case "prunable":
			w.Prunable, w.PrunableBy = true, value
		}
	}
	return all, nil
}

// AddWorktree puts branch into a new working tree at path. With create the branch is new and starts at base, or
// without one at the commit that is checked out in root. Else it must exist and be free: git refuses a branch that
// another working tree has, and base is ignored.
func AddWorktree(ctx context.Context, root, path, branch, base string, create bool) error {
	if err := validBranch(ctx, root, branch); err != nil {
		return err
	}
	if strings.HasPrefix(base, "-") {
		return &Error{Text: "the base " + strconv.Quote(base) + " is not supported"}
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	args := []string{"worktree", "add"}
	if create {
		args = append(args, "-b", branch, "--", path)
		if base != "" {
			args = append(args, base)
		}
	} else {
		args = append(args, "--", path, branch)
	}
	return act(ctx, root, Report{}, nil, args...)
}

// RemoveWorktree removes the linked working tree at path. Where it holds a change, tracked or not, git refuses and
// nothing is deleted, unless force says the person has been asked. The branch stays in every case, and the main working
// tree is never removed.
func RemoveWorktree(ctx context.Context, root, path string, force bool) error {
	list, err := Worktrees(ctx, root)
	if err != nil {
		return err
	}
	for _, w := range list {
		if !SamePath(w.Path, path) {
			continue
		}
		if w.Main {
			return ErrMainWorktree
		}
		args := []string{"worktree", "remove"}
		if force {
			args = append(args, "--force")
		}
		return alter(ctx, root, nil, append(args, "--", w.Path)...)
	}
	return &Error{Text: "there is no working tree at " + path}
}

// SamePath reports whether a and b are one place, also where a link or the case of a name tells them apart.
func SamePath(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// Linked tells which working trees are linked to which repository. The key is the root in roots, such as one that Repos
// found, whose repository it is, else the path git lists. A root that is itself linked counts for its repository, and a
// submodule is a repository of its own, not a working tree of the one that holds it. Repositories without a linked
// working tree are keys too.
func Linked(ctx context.Context, roots []string) (map[string][]Worktree, error) {
	owners := map[string][]Worktree{}
	for _, root := range roots {
		list, err := Worktrees(ctx, root)
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			continue
		}
		key := list[0].Path
		for _, r := range roots {
			if SamePath(r, key) {
				key = r
				break
			}
		}
		if _, done := owners[key]; !done {
			owners[key] = list[1:]
		}
	}
	return owners, nil
}
