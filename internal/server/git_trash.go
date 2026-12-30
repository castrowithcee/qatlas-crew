package server

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

// discardedFolder of the state folder holds what earlier versions have discarded, for discardedAge.
const (
	discardedFolder = "discarded"
	discardedAge    = 30 * 24 * time.Hour
)

// dropOldDiscarded removes the copies in dir that are older than discardedAge. Each lies in a folder of its own,
// which keeps the time of the discard.
func dropOldDiscarded(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && e.IsDir() && now.Sub(info.ModTime()) > discardedAge {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

func (c *client) gitDiscard(p api.GitDiscard) (any, error) {
	if !p.Confirm {
		return nil, invalid("discarding loses changes and needs confirm")
	}
	var out api.GitDiscarded
	return c.alterLater(p.GitAt, &out, func(ctx context.Context, root string, n now) error {
		change, err := n.shown(ctx, root, p.Path, p.Revision)
		if err != nil {
			return err
		}
		if strings.HasSuffix(change.Path, "/") {
			return invalid("the path is a repository of its own, remove it in a pane")
		}
		tree, err := files.Open(root)
		if err != nil {
			return fileError(err)
		}
		defer func() { _ = tree.Close() }()
		if err := discard(ctx, tree, root, change); err != nil {
			return err
		}
		out.Undo = c.keepUndo(rand.Text(), root, tree.Change())
		return nil
	})
}

// discard gives up change, and puts what the working tree holds of it into the trash.
func discard(ctx context.Context, tree *files.Tree, root string, change git.Change) error {
	var kept error
	err := git.Discard(ctx, githost.Local, githost.Path(root), change, func(ctx context.Context, _ string) error {
		kept = tree.Trash(ctx, []string{change.Path})[0].Err
		return kept
	})
	binned := tree.Change()
	switch {
	case errors.Is(kept, files.ErrNoTrash):
		return invalid("no trash takes the file: %s", files.WhyKept(kept))
	case kept != nil:
		return invalid("the file stays: %s", files.WhyKept(kept))
	case errors.Is(err, git.ErrKeeps), errors.Is(err, git.ErrBlocked):
		return invalid("%v", err)
	case binned == nil:
		return err
	case err != nil: // git could not put back what is staged
		if tree.Undo(context.WithoutCancel(ctx), binned, false)[0].Err != nil {
			return invalid("git could not put the file back, what was discarded is in the trash")
		}
		return err
	case !change.Untracked:
		// Undo may delete the file for good only while the index has its content.
		tree.Covered(ctx, binned, func(ctx context.Context) bool {
			w, err := git.Status(ctx, githost.Local, githost.Path(root))
			return err == nil && !slices.ContainsFunc(w.Changes, func(c git.Change) bool { return c.Path == change.Path && c.Open() })
		})
	}
	return nil
}
