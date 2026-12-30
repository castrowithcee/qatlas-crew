package server

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

func init() {
	methods[api.MethodGitBranchCreate] = handle((*client).gitBranchCreate)
	methods[api.MethodGitBranchSwitch] = handle((*client).gitBranchSwitch)
	methods[api.MethodGitStashList] = handle((*client).gitStashList)
	methods[api.MethodGitStashPush] = handle((*client).gitStashPush)
	methods[api.MethodGitStashApply] = handle((*client).gitStashApply)
	methods[api.MethodGitStashPop] = handle((*client).gitStashPop)
	methods[api.MethodGitStashDrop] = handle((*client).gitStashDrop)
}

const overwriteHint = "Nothing was changed. Commit the changes or stash them, then try again."

// action runs fn on the repository at names, alone, with the time hooks may take. A refusal of git is an answer with a
// hint, not an error.
func (c *client) action(at api.GitAt, hint func(ctx context.Context, root, said string) string,
	fn func(ctx context.Context, root string) error) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commitDeadline)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		root, err := c.repository(at)
		if err != nil {
			return nil, gitError(err)
		}
		unlock, err := c.s.lockRepo(ctx, root)
		if err != nil {
			return nil, err
		}
		defer unlock()
		err = fn(ctx, root)
		var refused *git.Error
		switch {
		case err == nil:
			return api.GitDone{Status: api.ActionDone}, nil
		case errors.As(err, &refused):
			said := clip(strings.ToValidUTF8(refused.Text, "?"), maxOutput)
			return api.GitDone{Status: api.ActionFailed, Output: strings.Split(said, "\n"), Hint: hint(ctx, root, said)}, nil
		}
		return nil, gitError(err)
	})
}

// switchHint names the next step where git lists the files that stand in the way.
func switchHint(_ context.Context, _, said string) string {
	if strings.Contains(said, "\n\t") {
		return overwriteHint
	}
	return ""
}

func (c *client) gitBranchCreate(p api.GitBranchCreate) (any, error) {
	return c.action(p.GitAt, switchHint, func(ctx context.Context, root string) error {
		return git.NewBranch(ctx, githost.Local, githost.Path(root), p.Name)
	})
}

func (c *client) gitBranchSwitch(p api.GitBranchSwitch) (any, error) {
	return c.action(p.GitAt, switchHint, func(ctx context.Context, root string) error {
		all, err := git.Branches(ctx, githost.Local, githost.Path(root))
		if err != nil {
			return err
		}
		i := slices.IndexFunc(all, func(b git.Branch) bool { return b.Name == p.Name && b.Remote == p.Remote })
		if i < 0 {
			return invalid("there is no such branch any more")
		}
		return git.Switch(ctx, githost.Local, githost.Path(root), all[i])
	})
}

func stashList(ctx context.Context, root string) (string, []api.GitStash, error) {
	all, err := git.Stashes(ctx, githost.Local, githost.Path(root))
	if err != nil {
		return "", nil, err
	}
	out := make([]api.GitStash, len(all))
	for i, s := range all {
		out[i] = api.GitStash{Ref: s.Ref, Message: clip(s.Message, maxGitLine), When: millis(s.When)}
	}
	return revision([]any{root, out}), out, nil
}

func (c *client) gitStashList(p api.GitStashRead) (any, error) {
	return c.repoLater(p.GitAt, func(ctx context.Context, root string) (any, error) {
		rev, all, err := stashList(ctx, root)
		if err != nil {
			return nil, err
		}
		if rev == p.Revision {
			return api.GitStashes{Revision: rev, Unchanged: true}, nil
		}
		part := fitting(all)
		return api.GitStashes{Revision: rev, Stashes: part, Total: len(all), Truncated: len(part) < len(all)}, nil
	})
}

func (c *client) gitStashPush(p api.GitStashPush) (any, error) {
	if len(p.Message) > maxMessage {
		return nil, invalid("the message is too long")
	}
	return c.action(p.GitAt, switchHint, func(ctx context.Context, root string) error {
		w, err := git.Status(ctx, githost.Local, githost.Path(root))
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(w.Changes, func(ch git.Change) bool { return p.Untracked || !ch.Untracked }) {
			return invalid("there is nothing to stash")
		}
		return git.StashPush(ctx, githost.Local, githost.Path(root), p.Message, p.Untracked)
	})
}

// stashHint names the next step after an entry did not apply cleanly.
func stashHint(ctx context.Context, root, _ string) string {
	w, err := git.Status(ctx, githost.Local, githost.Path(root))
	if err == nil && slices.ContainsFunc(w.Changes, func(ch git.Change) bool { return ch.Unmerged }) {
		return "There are conflicts, resolve them in the files. The stash entry is kept."
	}
	return "Commit your changes or stash them first. The stash entry is kept."
}

// useStash runs fn on the entry p names, if the stash still is as the client knows it.
func (c *client) useStash(p api.GitStashUse, fn func(ctx context.Context, h git.Host, root, ref string) error) (any, error) {
	return c.action(p.GitAt, stashHint, func(ctx context.Context, root string) error {
		rev, _, err := stashList(ctx, root)
		if err != nil {
			return err
		}
		if rev != p.Revision {
			return invalid("the stash has changed, look at it again")
		}
		return fn(ctx, githost.Local, githost.Path(root), p.Ref)
	})
}

func (c *client) gitStashApply(p api.GitStashUse) (any, error) { return c.useStash(p, git.StashApply) }

func (c *client) gitStashPop(p api.GitStashUse) (any, error) { return c.useStash(p, git.StashPop) }

func (c *client) gitStashDrop(p api.GitStashUse) (any, error) {
	if !p.Confirm {
		return nil, invalid("dropping a stash loses it and needs confirm")
	}
	return c.useStash(p, git.StashDrop)
}
