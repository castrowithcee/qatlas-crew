package server

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodGitCompare] = handle((*client).gitCompare)
	methods[api.MethodGitCompareDiff] = handle((*client).gitCompareDiff)
}

// resolveState is the commit a side of a comparison names: a hash, "HEAD" or a branch of the repository. Nothing else
// a client sends reaches git.
func resolveState(ctx context.Context, root, name string) (string, error) {
	switch {
	case name == "HEAD" || commitID.MatchString(name):
	case strings.HasPrefix(name, "refs/"):
		all, err := git.Branches(ctx, githost.Local, githost.Path(root))
		if err != nil {
			return "", err
		}
		for _, b := range all {
			// JSON has replaced what is not UTF-8 in the name that came back.
			if ref := b.Ref(); ref == name || string([]rune(ref)) == name {
				return git.Resolve(ctx, githost.Local, githost.Path(root), ref)
			}
		}
		return "", fmt.Errorf("%w: no such branch", state.ErrNotFound)
	default:
		return "", invalid("not a commit or a branch")
	}
	return git.Resolve(ctx, githost.Local, githost.Path(root), name)
}

// sinceBase sets From to the common ancestor of both sides, or says why there is none.
func sinceBase(ctx context.Context, root string, out *api.GitCompare) error {
	base, err := git.MergeBase(ctx, githost.Local, githost.Path(root), out.Old, out.New)
	switch {
	case errors.Is(err, git.ErrNoBase):
		out.Missing = api.CompareNoBase
	case errors.Is(err, git.ErrShallow):
		out.Missing = api.CompareShallow
	case err != nil:
		return err
	default:
		out.From, out.SinceBase = base, true
	}
	return nil
}

func (c *client) gitCompare(p api.GitCompareRead) (any, error) {
	return c.repoLater(p.GitAt, func(ctx context.Context, root string) (any, error) {
		var out api.GitCompare
		var err error
		if out.Old, err = resolveState(ctx, root, p.Old); err != nil {
			return nil, err
		}
		if out.New, err = resolveState(ctx, root, p.New); err != nil {
			return nil, err
		}
		out.From = out.Old
		if p.SinceBase {
			if err := sinceBase(ctx, root, &out); err != nil {
				return nil, err
			}
		}
		if err := compareFiles(ctx, root, &out); err != nil {
			return nil, err
		}
		return out, nil
	})
}

// compareFiles lists what differs between From and New, with the lines of all files summed.
func compareFiles(ctx context.Context, root string, out *api.GitCompare) error {
	changes, err := git.Touched(ctx, githost.Local, githost.Path(root), out.New, out.From)
	if err != nil {
		return err
	}
	lines, err := git.CountLines(ctx, githost.Local, githost.Path(root), out.New, out.From)
	if err != nil {
		return err
	}
	all := make([]api.GitCompareFile, len(changes))
	for i, ch := range changes {
		n, text := lines[ch.Path]
		all[i] = api.GitCompareFile{GitChange: wireChange(ch), Added: n.Added, Removed: n.Removed, Binary: !text}
		out.Added += n.Added
		out.Removed += n.Removed
	}
	out.Files, out.Total = fitting(all), len(all)
	out.Truncated = len(out.Files) < out.Total
	return nil
}

func (c *client) gitCompareDiff(p api.GitCompareDiffRead) (any, error) {
	if !commitID.MatchString(p.From) || !commitID.MatchString(p.New) {
		return nil, invalid("the commit is not a hash")
	}
	return c.repoLater(p.GitAt, func(ctx context.Context, root string) (any, error) {
		from, err := resolveState(ctx, root, p.From)
		if err != nil {
			return nil, err
		}
		to, err := resolveState(ctx, root, p.New)
		if err != nil {
			return nil, err
		}
		changes, err := git.Touched(ctx, githost.Local, githost.Path(root), to, from)
		if err != nil {
			return nil, err
		}
		change, err := findChange(changes, p.Path)
		if err != nil {
			return nil, err
		}
		d, err := git.CompareCommit(ctx, githost.Local, githost.Path(root), to, from, change)
		if err != nil {
			return nil, err
		}
		return diffPart(d, p.Offset), nil
	})
}
