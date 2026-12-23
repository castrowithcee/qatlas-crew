package server

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/overview"
	"github.com/castrowithcee/qatlas-crew/internal/session"
)

// countRetry is how often the lock that another server holds is tried again.
const countRetry = 200 * time.Millisecond

func init() { methods[api.MethodOverviewCode] = handle((*client).overviewCode) }

// overviewCode answers when the count is done, however long that takes: it ends early only with the client or the
// server, and keeps what it counted.
func (c *client) overviewCode(p api.GitAt) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		select {
		case <-c.s.quit:
			cancel()
		case <-ctx.Done():
		}
	}()
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		code, err := c.countCode(ctx, p)
		if err != nil {
			return nil, gitError(err)
		}
		out := api.OverviewCode{Commit: code.Commit, Lines: code.Lines, Incomplete: code.Incomplete}
		for _, l := range code.Languages {
			out.Languages = append(out.Languages, api.OverviewLanguage{Name: l.Name, Lines: l.Lines})
		}
		return out, nil
	})
}

func (c *client) countCode(ctx context.Context, at api.GitAt) (overview.Code, error) {
	root, err := c.repository(at)
	if err != nil {
		return overview.Code{}, err
	}
	counter := overview.Counter{}
	if c.s.opts.CacheDir != "" {
		counter.Dir = filepath.Join(c.s.opts.CacheDir, "loc")
	}
	if code, ok, err := counter.Known(ctx, root); ok || err != nil {
		return code, err
	}
	release, err := c.s.countTurn(ctx)
	if err != nil {
		return overview.Code{}, err
	}
	defer release()
	return counter.Count(ctx, root)
}

// countTurn waits until no other repository is counted, by this server or, through a lock in the cache, by another one
// of the same user. Without that lock only this server is kept to one.
func (s *Server) countTurn(ctx context.Context) (release func(), err error) {
	select {
	case s.counting <- struct{}{}:
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	done := func() { <-s.counting }
	dir := filepath.Join(s.opts.CacheDir, "loc")
	if s.opts.CacheDir == "" || os.MkdirAll(dir, 0o700) != nil {
		return done, nil
	}
	for {
		unlock, ok, err := session.TryLock(filepath.Join(dir, "count.lock"))
		switch {
		case err != nil:
			return done, nil
		case ok:
			return func() { unlock(); done() }, nil
		}
		select {
		case <-time.After(countRetry):
		case <-ctx.Done():
			done()
			return nil, context.Cause(ctx)
		}
	}
}
