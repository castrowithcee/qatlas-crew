package server

import (
	"cmp"
	"context"
	"crypto/rand"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
)

func init() { methods[api.MethodFilesCopy] = handle((*client).filesCopy) }

var decisions = map[string]files.Decision{
	"": files.KeepBoth, api.CopyKeepBoth: files.KeepBoth, api.CopyReplace: files.Replace, api.CopySkip: files.Skip,
}

func (c *client) filesCopy(p api.FilesCopy) (any, error) {
	taken, known := decisions[p.Taken]
	switch {
	case !known:
		return nil, invalid("taken is both, replace or skip")
	case len(p.Paths) == 0 || len(p.Paths) > api.MaxCopyEntries || len(p.Names) > api.MaxCopyEntries:
		return nil, invalid("between 1 and %d paths", api.MaxCopyEntries)
	}
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		to, err := c.fileRoot(p.FilesAt)
		if err != nil {
			return nil, err
		}
		from, err := c.fileRoot(p.From)
		if err != nil {
			return nil, err
		}
		t, err := files.NewTransfer(files.TransferOrder{
			From: from, To: to, Into: p.Path, Paths: p.Paths, Move: p.Move, Taken: taken, Asked: p.Names,
		})
		if err != nil {
			return nil, invalid("%v", err)
		}
		there, err := t.Taken(ctx)
		if err != nil {
			return nil, fileError(err)
		}
		if p.Taken == "" && len(there) > 0 {
			out := api.FilesCopying{Taken: make([]api.CopyTaken, len(there))}
			for i, n := range there {
				out.Taken[i] = api.CopyTaken{Name: n.Name, Kind: string(n.Kind)}
			}
			return out, nil
		}
		undo := rand.Text()
		id, err := c.s.startJob(&fileJob{owner: c, repeats: true, run: func(ctx context.Context, j *fileJob) error {
			return c.copyFiles(ctx, j, t, copyRun{root: to, into: p.Path, undo: undo, move: p.Move})
		}})
		return api.FilesCopying{Job: id}, err
	})
}

// copyRun is what all runs of a job share.
type copyRun struct {
	root, into string
	undo       string
	move       bool
}

// copyFiles is a run of a job. Its undo takes the place of that of an earlier run and covers both.
func (c *client) copyFiles(ctx context.Context, j *fileJob, t *files.Transfer, r copyRun) error {
	out, err := t.Run(ctx, j.copied)
	if err != nil {
		return err
	}
	c.undo.take(r.undo)
	kept := c.keepUndo(r.undo, r.root, out.Change)
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.Root, j.state.Undo = r.root, kept
	for _, e := range out.Entries {
		one := api.EntryCopied{Status: api.FileFailed}
		switch {
		case e.Done && r.move:
			one.Status = api.FileMoved
		case e.Done:
			one.Status = api.FileCopied
		case e.Skipped:
			one.Status = api.FileSkipped
		}
		if e.To != "" && path.Dir(e.To) == cmp.Or(r.into, ".") {
			one.Name = path.Base(e.To)
		}
		j.state.Entries = append(j.state.Entries, one)
	}
	j.state.LeftCount = len(out.Left)
	for _, l := range out.Left[:min(len(out.Left), maxLeftListed)] {
		j.state.Left = append(j.state.Left, fileLeft(l.Path, l.Err))
	}
	return ctx.Err()
}

func (j *fileJob) copied(s files.TransferState) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.Entry = clip(strings.ToValidUTF8(s.Now, "?"), maxGitLine)
	j.state.Files, j.state.TotalFiles = s.Done.Entries, s.All.Entries
	j.state.Bytes, j.state.TotalBytes = s.Done.Bytes, s.All.Bytes
}
