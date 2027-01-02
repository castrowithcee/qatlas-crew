package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/fsys"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// maxSearchJobs is how many searches of files.search a connection has at a time.
const maxSearchJobs = 4

var errExpression = errors.New("invalid regular expression")

// machineTree and scanFiles let a test put its own folders in place of the machine, and itself into the way.
var (
	machineTree = func(ctx context.Context) (files.ScanTree, error) { return files.MachineTree(ctx, runtime.GOOS, "/") }
	scanFiles   = func(f fsys.FS) fsys.FS { return f }
)

func init() {
	methods[api.MethodFilesSearchStart] = handle((*client).filesSearchStart)
	methods[api.MethodFilesSearchRead] = handle((*client).filesSearchRead)
	methods[api.MethodFilesSearchEnd] = handle((*client).filesSearchEnd)
	errorCodes = append(errorCodes, []struct {
		err  error
		code string
	}{{errExpression, api.CodeExpression}}...)
}

// searchJob is a search of a connection.
type searchJob struct {
	id, name string
	scan     *files.Scan
	cancel   context.CancelFunc
}

func (c *client) filesSearchStart(p api.FileSearchStart) (any, error) {
	if p.Query == "" || len(p.Query) > maxPattern || len(p.Search) > maxSearchName {
		return nil, invalid("the query is empty, or it or the name of the search is too long")
	}
	var root string
	if !p.Machine {
		var err error
		if root, err = c.fileRoot(p.FilesAt); err != nil {
			return nil, err
		}
	}
	scan, err := files.NewScan(files.ScanQuery{Text: p.Query, Content: p.Content, Regexp: p.Regexp, Hidden: p.Hidden})
	if err != nil {
		return nil, fmt.Errorf("%w: %s", errExpression, err)
	}
	if i := slices.IndexFunc(c.files.finds, func(j *searchJob) bool { return j.name == p.Search }); i >= 0 {
		c.endSearchJob(i)
	}
	if len(c.files.finds) >= maxSearchJobs {
		c.endSearchJob(0)
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.files.lastFind++
	job := &searchJob{id: strconv.FormatUint(c.files.lastFind, 10), name: p.Search, scan: scan, cancel: cancel}
	c.files.finds = append(c.files.finds, job)
	c.s.clientWork.Add(1) // the stop waits, the connection itself keeps the count above zero
	go c.s.runSearch(ctx, job, root, p)
	return api.FileSearchStarted{Job: job.id}, nil
}

func (s *Server) runSearch(ctx context.Context, job *searchJob, root string, p api.FileSearchStart) {
	defer s.clientWork.Done()
	defer job.cancel()
	defer s.guard("file search")
	scanTree(ctx, job.scan, root, p)
}

// scanTree runs the scan over the machine, or over the folder through the same way as all other access to files.
func scanTree(ctx context.Context, scan *files.Scan, root string, p api.FileSearchStart) {
	var at files.ScanTree
	var err error
	if p.Machine {
		if at, err = machineTree(ctx); err == nil {
			defer func() { _ = at.Close() }()
		}
	} else {
		var tree *files.Tree
		if tree, err = files.Open(root); err == nil {
			defer func() { _ = tree.Close() }()
			at, err = tree.ScanTree(ctx, p.Path, root)
		}
	}
	if err != nil {
		scan.Fail(err)
		return
	}
	at.Files = scanFiles(at.Files)
	scan.Run(ctx, at)
}

// endSearchJob stops a search and forgets it.
func (c *client) endSearchJob(i int) {
	c.files.finds[i].cancel()
	c.files.finds = slices.Delete(c.files.finds, i, i+1)
}

// endSearchJobs ends all searches of the connection.
func (c *client) endSearchJobs() {
	for len(c.files.finds) > 0 {
		c.endSearchJob(0)
	}
}

// searchOf is the place of a search, -1 if there is none with that id.
func (c *client) searchOf(id string) int {
	return slices.IndexFunc(c.files.finds, func(j *searchJob) bool { return j.id == id })
}

func (c *client) filesSearchEnd(p api.FileSearchRef) (any, error) {
	if i := c.searchOf(p.Job); i >= 0 {
		c.endSearchJob(i)
	}
	return nil, nil
}

func (c *client) filesSearchRead(p api.FileSearchRead) (any, error) {
	i := c.searchOf(p.Job)
	if i < 0 {
		return nil, fmt.Errorf("%w: no such search", state.ErrNotFound)
	}
	scan := c.files.finds[i].scan
	ctx, cancel := context.WithTimeout(context.Background(), jobPace)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		select {
		case <-scan.Done():
		case <-ctx.Done():
		}
		return searchState(scan.Since(p.Since), max(p.Since, 0)), nil
	})
}

// searchState is the answer to a read, with as many of the new hits as fit.
func searchState(st files.ScanState, since int) api.FileSearch {
	out := api.FileSearch{Total: st.Total, End: string(st.End), Limit: st.Limit, Network: st.Network,
		Skipped: st.Skipped, Unreadable: st.Unreadable, Large: st.Large}
	size := 0
	for _, h := range st.Hits {
		hit := api.FileSearchHit{Root: h.Root, Path: h.Path, Kind: api.FileKindFile, Line: h.Line, Text: h.Text, Marks: h.Marks}
		if h.Dir {
			hit.Kind = api.FileKindDir
		}
		b, _ := json.Marshal(hit)
		if size += len(b) + 1; size > maxFilePart && len(out.Hits) > 0 {
			break
		}
		out.Hits = append(out.Hits, hit)
	}
	out.Next = since + len(out.Hits)
	out.Done = st.Done && len(out.Hits) == len(st.Hits)
	if st.Done && st.Err != nil {
		out.Failed, out.Reason = true, usageReason(st.Err)
	}
	return out
}
