package server

import (
	"context"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	// pathTime is how long an answer may take.
	pathTime = time.Second
	// maxPathCandidates bounds the texts of a screen that are looked up.
	maxPathCandidates = 4096
	// maxPathBytes bounds the paths of an answer, so that it fits into a frame.
	maxPathBytes = 300 << 10
	// maxPathChecks bounds the panes whose paths are looked up at a time.
	maxPathChecks = 32
)

func init() { methods[api.MethodPanePaths] = handle((*client).panePaths) }

func (c *client) panePaths(at api.Target) (any, error) {
	p, err := c.find(at.ID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), pathTime)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) { return p.paths(ctx) })
}

// paths answers in time even if the file system hangs: then only the goroutine
// that asked it stays behind, and there is at most one of them for a pane.
func (p *pane) paths(ctx context.Context) (api.PanePaths, error) {
	out, text, err := p.pathText(ctx)
	if err != nil || out.Partial {
		return out, err
	}
	candidates, all := text.Candidates(runtime.GOOS == "windows", maxPathCandidates)
	out.Partial = !all
	if len(candidates) == 0 {
		return out, nil
	}
	select {
	case p.pathSlot <- struct{}{}:
	case <-ctx.Done():
		out.Partial = true
		return out, nil
	}
	if p.s.pathChecks.Add(1) > maxPathChecks {
		p.s.pathChecks.Add(-1)
		<-p.pathSlot
		out.Partial = true
		return out, nil
	}
	hits := make(chan api.PanePath, len(candidates)) // never blocks
	var whole atomic.Bool
	go func() {
		defer close(hits)
		defer func() { p.s.pathChecks.Add(-1); <-p.pathSlot }()
		defer p.s.guard("looking up paths")
		whole.Store(p.lookUp(ctx, candidates, hits))
	}()
	for size := 0; ; {
		select {
		case hit, more := <-hits:
			if size += len(hit.Path) + 32*len(hit.Spans); !more || size > maxPathBytes {
				out.Partial = out.Partial || more || !whole.Load()
				return out, nil
			}
			out.Paths = append(out.Paths, hit)
		case <-ctx.Done():
			out.Partial = true
			return out, nil
		}
	}
}

// pathText reads the screen together with its revision. While the program draws
// it, what clients show is older than the emulator, and the answer is partial.
func (p *pane) pathText(ctx context.Context) (out api.PanePaths, text vt.PathText, err error) {
	select {
	case <-p.emuReady:
	case <-p.quit:
		return out, text, errNotRunning
	case <-ctx.Done():
		return out, text, errNotRunning
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.emu == nil {
		return out, text, errNotRunning
	}
	if p.dirty && p.held() || !p.refresh() {
		return api.PanePaths{Revision: p.grid.revision, Partial: true}, text, nil
	}
	text, err = p.emu.PathText()
	return api.PanePaths{Revision: p.grid.revision}, text, err
}

// lookUp sends the candidates that exist, and reports whether it came to the end.
// The caller holds no lock.
func (p *pane) lookUp(ctx context.Context, candidates []vt.PathCandidate, hits chan<- api.PanePath) bool {
	dir, _ := p.folder()
	home, _ := os.UserHomeDir()
	host, _ := os.Hostname()
	l := &lookup{goos: runtime.GOOS, lstat: p.s.opts.PathStat, readlink: os.Readlink, seen: map[string]pathEntry{}}
	if l.lstat == nil {
		l.lstat = os.Lstat
	}
	taken := map[vt.ViewPos]bool{}
	for _, c := range candidates {
		if ctx.Err() != nil {
			return false
		}
		hit := writtenPath(l.goos, dir, home, host, c)
		if hit.Path == "" || anyCell(c.Spans, taken, false) {
			continue
		}
		folder, found := l.find(ctx, hit.Path)
		if !found {
			continue
		}
		hit.Kind = api.FileKindFile
		if folder {
			hit.Kind = api.FileKindDir
		}
		for _, s := range c.Spans {
			hit.Spans = append(hit.Spans, api.LinkSpan{Row: s.Row, Start: s.Start, End: s.End})
		}
		anyCell(c.Spans, taken, true)
		hits <- hit
	}
	return ctx.Err() == nil
}

// writtenPath is the full path that a candidate means, "" for none that may be
// looked up, with its line and column.
func writtenPath(goos, dir, home, host string, c vt.PathCandidate) api.PanePath {
	hit := api.PanePath{Line: c.Line, Column: c.Column}
	p := c.Text
	switch {
	case c.URL:
		var line, column int
		if p, line, column = fileURL(goos, p, host); line > 0 {
			hit.Line, hit.Column = line, column
		}
	case strings.HasPrefix(p, "~/") || goos == "windows" && strings.HasPrefix(p, `~\`):
		dir, p = home, "./"+p[2:]
	}
	hit.Path = localPath(goos, dir, p)
	return hit
}

// anyCell reports whether one of the cells is taken, or takes them all.
func anyCell(spans []vt.Span, taken map[vt.ViewPos]bool, take bool) bool {
	for _, s := range spans {
		for col := s.Start; col <= s.End; col++ {
			at := vt.ViewPos{Col: col, Row: s.Row}
			if take {
				taken[at] = true
			} else if taken[at] {
				return true
			}
		}
	}
	return false
}
