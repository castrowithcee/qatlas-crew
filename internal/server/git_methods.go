package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// gitDeadline bounds all git calls of one request.
const gitDeadline = 20 * time.Second

func init() {
	methods[api.MethodGitRepos] = handle((*client).gitRepos)
	methods[api.MethodGitStatus] = handle((*client).gitStatus)
	methods[api.MethodGitDiff] = handle((*client).gitDiff)
	methods[api.MethodGitLog] = handle((*client).gitLog)
	methods[api.MethodGitCommit] = handle((*client).gitCommit)
	methods[api.MethodGitCommitDiff] = handle((*client).gitCommitDiff)
	methods[api.MethodGitBranches] = handle((*client).gitBranches)
}

// gitLater answers from a goroutine of its own, like the file methods.
func (c *client) gitLater(fn func(context.Context) (any, error)) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitDeadline)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		out, err := fn(ctx)
		if err != nil {
			return nil, gitError(err)
		}
		return out, nil
	})
}

// repoLater runs fn with the root of the repository at names.
func (c *client) repoLater(at api.GitAt, fn func(ctx context.Context, root string) (any, error)) (any, error) {
	return c.gitLater(func(ctx context.Context) (any, error) {
		root, err := c.repository(at)
		if err != nil {
			return nil, err
		}
		return fn(ctx, root)
	})
}

// repository is the root of the repository at names, which lies in the folder of its space or around it.
func (c *client) repository(at api.GitAt) (string, error) {
	dir, err := c.fileRoot(api.FilesAt{Space: at.Space})
	if err != nil {
		return "", err
	}
	root, ok := githost.Repo(dir, at.Repo)
	if around, rel := repoAround(dir); rel != "" && rel == at.Repo {
		root, ok = around, true
	}
	if !ok {
		return "", fmt.Errorf("%w: no such repository in the space", state.ErrNotFound)
	}
	return root, nil
}

// repoAround returns the repository dir is a folder in, and the path from dir to it, such as "../..". Both are empty
// if there is none or dir is its root.
func repoAround(dir string) (root, rel string) {
	root = repoRoot(dir)
	if root == "" || root == filepath.Clean(dir) {
		return "", ""
	}
	rel, err := filepath.Rel(dir, root)
	if err != nil {
		return "", ""
	}
	return root, filepath.ToSlash(rel)
}

// gitError passes on what git says, which the frame of errors shortens.
func gitError(err error) error {
	var refused *git.Error
	switch {
	case errors.As(err, &refused):
		return invalid("%s", refused.Text)
	case errors.Is(err, git.ErrMissing):
		return invalid("%v", git.ErrMissing)
	case errors.Is(err, context.DeadlineExceeded):
		return invalid("git did not answer in time")
	}
	return err
}

// fitting returns as many of the items from the first on as one answer holds.
func fitting[T any](items []T) []T {
	size := 0
	for i, item := range items {
		b, _ := json.Marshal(item)
		if size += len(b) + 1; size > maxFilePart {
			return items[:i]
		}
	}
	return items
}

func (c *client) gitRepos(p api.GitReposList) (any, error) {
	return c.gitLater(func(ctx context.Context) (any, error) {
		dir, err := c.fileRoot(api.FilesAt{Space: p.Space})
		if err != nil {
			return nil, err
		}
		found, err := githost.Repos(ctx, dir)
		if err != nil {
			return nil, err
		}
		all := []string{}
		if _, rel := repoAround(dir); rel != "" {
			all = append(all, rel)
		}
		for _, root := range found {
			rel, err := filepath.Rel(dir, root)
			if rel = filepath.ToSlash(rel); rel == "." {
				rel = ""
			}
			if _, ok := githost.Repo(dir, rel); err == nil && ok {
				all = append(all, rel)
			}
		}
		out := api.GitRepos{Root: dir, Repos: fitting(all)}
		out.Truncated = len(out.Repos) < len(all)
		return out, nil
	})
}

func wireChange(c git.Change) api.GitChange {
	letter := func(k git.Kind) string {
		if k == git.Same {
			return ""
		}
		return string(rune(k))
	}
	return api.GitChange{
		Path: c.Path, From: c.From, Index: letter(c.Index), Tree: letter(c.Tree),
		Untracked: c.Untracked, Unmerged: c.Unmerged, Submodule: c.Submodule,
	}
}

func wireChanges(changes []git.Change) []api.GitChange {
	out := make([]api.GitChange, len(changes))
	for i, c := range changes {
		out[i] = wireChange(c)
	}
	return out
}

// findChange looks for the change a client names by the path it was sent, in which JSON has replaced what is not
// UTF-8. Only a change git itself lists is ever compared, so no path of a client reaches git.
func findChange(changes []git.Change, path string) (git.Change, error) {
	for _, c := range changes {
		if c.Path == path || string([]rune(c.Path)) == path {
			return c, nil
		}
	}
	return git.Change{}, fmt.Errorf("%w: the file has no such change", state.ErrNotFound)
}

func (c *client) gitStatus(p api.GitStatusRead) (any, error) {
	return c.repoLater(p.GitAt, func(ctx context.Context, root string) (any, error) {
		w, err := git.Status(ctx, githost.Local, githost.Path(root))
		if err != nil {
			return nil, err
		}
		stamp, err := git.Stamp(ctx, githost.Local, githost.Path(root), w.Changes)
		if err != nil {
			return nil, err
		}
		rev := revision([]any{root, w, stamp})
		if rev == p.Revision {
			return api.GitStatus{Revision: rev, Unchanged: true}, nil
		}
		out := api.GitStatus{
			Revision: rev, Branch: w.Branch, Detached: w.Detached, Commit: w.Commit, Upstream: w.Upstream,
			Ahead: w.Ahead, Behind: w.Behind, Merging: w.Merging,
			Changes: fitting(wireChanges(w.Changes)), Total: len(w.Changes),
		}
		out.Truncated = len(out.Changes) < out.Total
		staged, err := git.Staged(ctx, githost.Local, githost.Path(root))
		if err != nil {
			return nil, err
		}
		revs, err := fileRevisions(ctx, root, w.Changes[:len(out.Changes)], staged)
		if err != nil {
			return nil, err
		}
		for i, rev := range revs {
			out.Changes[i].Revision = rev
		}
		out.Staged = stagedRevision(w, staged)
		return out, nil
	})
}

func (c *client) gitDiff(p api.GitDiffRead) (any, error) {
	return c.repoLater(p.GitAt, func(ctx context.Context, root string) (any, error) {
		w, err := git.Status(ctx, githost.Local, githost.Path(root))
		if err != nil {
			return nil, err
		}
		change, err := findChange(w.Changes, p.Path)
		if err != nil {
			return nil, err
		}
		if p.Staged && !change.Staged() || !p.Staged && !change.Open() {
			return nil, fmt.Errorf("%w: the file has no such change", state.ErrNotFound)
		}
		if strings.HasSuffix(change.Path, "/") {
			return nil, invalid("the path is a repository of its own")
		}
		d, err := git.Compare(ctx, githost.Local, githost.Path(root), change, p.Staged)
		if err != nil {
			return nil, err
		}
		return diffPart(d, p.Offset), nil
	})
}

func (c *client) gitBranches(p api.GitBranchesRead) (any, error) {
	return c.repoLater(p.GitAt, func(ctx context.Context, root string) (any, error) {
		all, err := git.Branches(ctx, githost.Local, githost.Path(root))
		if err != nil {
			return nil, err
		}
		out := make([]api.GitBranch, len(all))
		for i, b := range all {
			out[i] = api.GitBranch{
				Name: b.Name, Remote: b.Remote, Current: b.Current, Upstream: b.Upstream, Gone: b.Gone,
				Ahead: b.Ahead, Behind: b.Behind, When: millis(b.When), Subject: clip(b.Subject, maxGitLine),
			}
		}
		rev := revision([]any{root, out})
		if rev == p.Revision {
			return api.GitBranches{Revision: rev, Unchanged: true}, nil
		}
		part := fitting(out)
		return api.GitBranches{Revision: rev, Branches: part, Total: len(out), Truncated: len(part) < len(out)}, nil
	})
}
