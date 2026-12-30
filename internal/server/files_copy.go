package server

import (
	"cmp"
	"context"
	"crypto/rand"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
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
		if err := copyWritable(to, from, p); err != nil {
			return nil, err
		}
		t, err := files.NewTransfer(files.TransferOrder{
			From: from, To: to, Into: p.Path, Paths: p.Paths, Move: p.Move, Taken: taken, Asked: p.Names,
		})
		if err != nil {
			return nil, invalid("%v", err)
		}
		var g *sudoGrant
		if p.Sudo {
			if g, err = c.askedSudo(); err != nil {
				return nil, err
			}
		}
		out, err := c.startCopy(ctx, g, t, p.Taken == "", copyRun{root: to, into: p.Path, undo: rand.Text(), move: p.Move})
		question, err := c.askShared(g, err)
		switch {
		case g == nil || out.Job != "": // which releases it
		case question || len(out.Taken) > 0:
			c.returnSudo(g)
		default:
			c.releaseSudo(g)
		}
		return out, err
	})
}

// copyWritable refuses a copy into an archive and a move out of one.
func copyWritable(to, from string, p api.FilesCopy) error {
	if err := files.Writable(to, []string{p.Path}); err != nil || !p.Move {
		return err
	}
	return files.Writable(from, nil, p.Paths...)
}

// startCopy starts the job for t, or with ask says which names are taken.
func (c *client) startCopy(ctx context.Context, g *sudoGrant, t *files.Transfer, ask bool, r copyRun) (out api.FilesCopying, err error) {
	there, err := t.Taken(ctx, g.service())
	if err != nil {
		return out, g.refused(err, fileError)
	}
	if ask && len(there) > 0 {
		for _, n := range there {
			out.Taken = append(out.Taken, api.CopyTaken{Name: n.Name, Kind: string(n.Kind)})
		}
		return out, nil
	}
	ways := t.Ways()
	if g != nil {
		if err := g.files.Guard(ctx, ways...); err != nil {
			return out, g.refused(err, fileError)
		}
	}
	out.Job, err = c.s.startJob(&fileJob{owner: c, repeats: true, g: g, ways: ways, run: func(ctx context.Context, j *fileJob) error {
		if j.g != nil {
			defer c.releaseSudo(j.g)
			var stop func()
			ctx, stop = j.g.during(ctx)
			defer stop()
		}
		return c.copyFiles(ctx, j, t, r)
	}})
	return out, err
}

// copyRun is what all runs of a job share.
type copyRun struct {
	root, into string
	undo       string
	move       bool
}

// copyFiles is a run of a job. Its undo takes the place of that of an earlier run and covers both.
func (c *client) copyFiles(ctx context.Context, j *fileJob, t *files.Transfer, r copyRun) error {
	out, err := t.Run(ctx, j.g.service(), j.copied)
	if err != nil {
		j.mu.Lock()
		defer j.mu.Unlock()
		j.state.NoRights = j.g == nil && lacking(err) && sudoMissing() == nil
		if j.g.ended(err) || j.g.ended(files.ErrUnfinished) {
			return errSudoEnded
		}
		return err
	}
	c.undo.take(r.undo)
	kept := c.keepUndo(r.undo, r.root, out.Change)
	j.mu.Lock()
	defer j.mu.Unlock()
	j.ways = t.Ways()
	j.state.Root, j.state.Undo = r.root, kept
	for _, e := range out.Entries {
		j.state.Entries = append(j.state.Entries, r.entry(e))
	}
	j.state.LeftCount = len(out.Left)
	for _, l := range out.Left[:min(len(out.Left), maxLeftListed)] {
		j.state.Left = append(j.state.Left, fileLeft(l.Path, l.Err))
	}
	for _, l := range out.Left {
		_, lacks := j.g.left(l.Err, exchange.Reason)
		j.state.NoRights = j.state.NoRights || lacks
	}
	ended := func(l files.Untransferred) bool { return j.g.ended(l.Err) }
	open := func(e files.Transferred) bool { return !e.Done && !e.Skipped }
	if slices.ContainsFunc(out.Entries, open) && (j.g.ended(files.ErrUnfinished) || slices.ContainsFunc(out.Left, ended)) {
		j.state.NoRights = true
		return errSudoEnded
	}
	return ctx.Err()
}

func (r copyRun) entry(e files.Transferred) api.EntryCopied {
	out := api.EntryCopied{Status: api.FileFailed}
	switch {
	case e.Done && r.move:
		out.Status = api.FileMoved
	case e.Done:
		out.Status = api.FileCopied
	case e.Skipped:
		out.Status = api.FileSkipped
	}
	if e.To != "" && path.Dir(e.To) == cmp.Or(r.into, ".") {
		out.Name = path.Base(e.To)
	}
	return out
}

func (j *fileJob) copied(s files.TransferState) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.Entry = clip(strings.ToValidUTF8(s.Now, "?"), maxGitLine)
	j.state.Files, j.state.TotalFiles = s.Done.Entries, s.All.Entries
	j.state.Bytes, j.state.TotalBytes = s.Done.Bytes, s.All.Bytes
}
