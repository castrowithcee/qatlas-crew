package server

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

func init() {
	methods[api.MethodGitStage] = handle((*client).gitStage)
	methods[api.MethodGitUnstage] = handle((*client).gitUnstage)
	methods[api.MethodGitLines] = handle((*client).gitLines)
	methods[api.MethodGitDiscard] = handle((*client).gitDiscard)
}

// errMoved refuses an action on a state the client does not show any more.
var errMoved = invalid("the file has changed since, look at it again")

// fileRevisions change each with their file: its state, its content and what is staged of it.
func fileRevisions(ctx context.Context, root string, changes []git.Change, staged map[string]string) ([]string, error) {
	stamp, err := git.Stamp(ctx, githost.Local, githost.Path(root), changes)
	if err != nil {
		return nil, err
	}
	// The first line of the stamp is the index as a whole, which other files change too.
	stamps := strings.Split(stamp, "\n")[1:]
	out := make([]string, len(changes))
	for i, c := range changes {
		out[i] = revision([]any{c, stamps[i], staged[c.Path], staged[c.From]})
	}
	return out, nil
}

// stagedRevision changes with what the next commit holds and the commit before it.
func stagedRevision(w git.Work, staged map[string]string) string {
	return revision([]any{w.Commit, w.Merging, staged})
}

// now is a repository as it stands while a change is checked.
type now struct {
	work   git.Work
	staged map[string]string
}

func readNow(ctx context.Context, root string) (now, error) {
	w, err := git.Status(ctx, githost.Local, githost.Path(root))
	if err != nil {
		return now{}, err
	}
	staged, err := git.Staged(ctx, githost.Local, githost.Path(root))
	return now{w, staged}, err
}

// shown is the change of path, if it still is as the client knows it.
func (n now) shown(ctx context.Context, root, path, rev string) (git.Change, error) {
	c, err := findChange(n.work.Changes, path)
	if err != nil {
		return git.Change{}, errMoved
	}
	revs, err := fileRevisions(ctx, root, []git.Change{c}, n.staged)
	if err != nil {
		return git.Change{}, err
	}
	if revs[0] != rev {
		return git.Change{}, errMoved
	}
	return c, nil
}

// files are the changes an action on p means.
func (n now) files(ctx context.Context, root string, p api.GitFiles, staged bool) ([]git.Change, error) {
	if !p.All {
		c, err := n.shown(ctx, root, p.Path, p.Revision)
		return []git.Change{c}, err
	}
	want := stagedRevision(n.work, n.staged)
	if !staged {
		stamp, err := git.Stamp(ctx, githost.Local, githost.Path(root), n.work.Changes)
		if err != nil {
			return nil, err
		}
		want = revision([]any{root, n.work, stamp})
	}
	if p.Revision != want {
		return nil, invalid("the changes are not as shown any more, look again")
	}
	return slices.DeleteFunc(slices.Clone(n.work.Changes), func(c git.Change) bool {
		if staged {
			return !c.Staged()
		}
		// Staging a conflict would call it solved, and a repository inside would become a submodule.
		return !c.Open() || c.Unmerged || strings.HasSuffix(c.Path, "/")
	}), nil
}

// alterLater reads the repository and hands it to fn.
func (c *client) alterLater(at api.GitAt, fn func(ctx context.Context, root string, n now) error) (any, error) {
	return c.repoLater(at, func(ctx context.Context, root string) (any, error) {
		unlock, err := c.s.lockRepo(ctx, root)
		if err != nil {
			return nil, err
		}
		defer unlock()
		n, err := readNow(ctx, root)
		if err != nil {
			return nil, err
		}
		return nil, fn(ctx, root, n)
	})
}

func (c *client) gitStage(p api.GitFiles) (any, error) {
	return c.alterLater(p.GitAt, func(ctx context.Context, root string, n now) error {
		changes, err := n.files(ctx, root, p, false)
		if err != nil {
			return err
		}
		return git.Stage(ctx, githost.Local, githost.Path(root), changes)
	})
}

func (c *client) gitUnstage(p api.GitFiles) (any, error) {
	return c.alterLater(p.GitAt, func(ctx context.Context, root string, n now) error {
		changes, err := n.files(ctx, root, p, true)
		if err != nil {
			return err
		}
		return git.Unstage(ctx, githost.Local, githost.Path(root), changes)
	})
}

func (c *client) gitLines(p api.GitLines) (any, error) {
	return c.alterLater(p.GitAt, func(ctx context.Context, root string, n now) error {
		change, err := findChange(n.work.Changes, p.Path)
		if err != nil {
			return errMoved
		}
		d, err := git.Compare(ctx, githost.Local, githost.Path(root), change, p.Staged)
		if err != nil {
			return err
		}
		if revision(d) != p.Revision {
			return errMoved
		}
		pick := git.Pick{}
		for _, l := range p.Lines {
			pick[[2]int{l.Hunk, l.Line}] = true
		}
		switch err := git.MoveLines(ctx, githost.Local, githost.Path(root), change, p.Staged, d, pick); {
		case errors.Is(err, git.ErrStale):
			return errMoved
		case errors.Is(err, git.ErrNoLines), errors.Is(err, git.ErrFiltered):
			return invalid("%v, stage or unstage the whole file", err)
		default:
			return err
		}
	})
}

func (c *client) gitDiscard(p api.GitDiscard) (any, error) {
	if !p.Confirm {
		return nil, invalid("discarding loses changes and needs confirm")
	}
	return c.alterLater(p.GitAt, func(ctx context.Context, root string, n now) error {
		change, err := n.shown(ctx, root, p.Path, p.Revision)
		if err != nil {
			return err
		}
		if strings.HasSuffix(change.Path, "/") {
			return invalid("the path is a repository of its own, remove it in a pane")
		}
		err = git.Discard(ctx, githost.Local, githost.Path(root), change, func(ctx context.Context, path string) error {
			return c.s.keepDiscarded(ctx, fsys.Native("", path))
		})
		if errors.Is(err, git.ErrKeeps) || errors.Is(err, git.ErrBlocked) || errors.Is(err, errNoKeep) {
			return invalid("%v", err)
		}
		return err
	})
}
