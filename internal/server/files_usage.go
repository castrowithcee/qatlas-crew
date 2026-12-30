package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/diskusage"
	"github.com/castrowithcee/qatlas-kit/fsys"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// maxUsageEntries is how many entries of a folder an answer names, the rest are added up.
const maxUsageEntries = 2000

// usageFiles lets a test put itself into the way of a count.
var usageFiles = func(f fsys.FS) fsys.FS { return f }

func init() {
	methods[api.MethodFilesUsageStart] = handle((*client).filesUsageStart)
	methods[api.MethodFilesUsageRead] = handle((*client).filesUsageRead)
	methods[api.MethodFilesUsageEnd] = handle((*client).filesUsageEnd)
}

// usageCount is the count of a connection.
type usageCount struct {
	id     string
	usage  *diskusage.Usage
	cancel context.CancelFunc
	done   chan struct{} // closed when the count has ended
	err    error         // set before done is closed
}

func (c *client) filesUsageStart(p api.FilesAt) (any, error) {
	root, err := c.fileRoot(p)
	if err != nil {
		return nil, err
	}
	c.endUsage()
	ctx, cancel := context.WithCancel(context.Background())
	c.files.counts++
	u := &usageCount{id: strconv.FormatUint(c.files.counts, 10), usage: diskusage.New(), cancel: cancel,
		done: make(chan struct{})}
	c.files.count = u
	c.s.clientWork.Add(1) // the stop waits, the connection itself keeps the count above zero
	go c.s.runUsage(ctx, u, root, p.Path)
	return api.FileUsageStarted{Job: u.id}, nil
}

func (s *Server) runUsage(ctx context.Context, u *usageCount, root, rel string) {
	defer s.clientWork.Done()
	defer close(u.done)
	defer u.cancel()
	defer s.guard("disk usage")
	u.err = countUsage(ctx, u.usage, root, rel)
}

// countUsage counts the folder rel of root on this machine, through the same way as all other access to files.
func countUsage(ctx context.Context, u *diskusage.Usage, root, rel string) error {
	tree, err := files.Open(root)
	if err != nil {
		return err
	}
	defer func() { _ = tree.Close() }()
	access, err := tree.Access(ctx, false)
	if err != nil {
		return err
	}
	at, err := access.Folder(rel)
	if err != nil {
		return err
	}
	return u.Read(ctx, diskusage.Tree{Files: usageFiles(access), Root: at})
}

// endUsage stops the count of the connection, if there is one, and forgets it.
func (c *client) endUsage() {
	if u := c.files.count; u != nil {
		u.cancel()
		c.files.count = nil
	}
}

func (c *client) filesUsageEnd(p api.FileUsageRef) (any, error) {
	if u := c.files.count; u != nil && u.id == p.Job {
		c.endUsage()
	}
	return nil, nil
}

func (c *client) filesUsageRead(p api.FileUsageRead) (any, error) {
	u := c.files.count
	if u == nil || u.id != p.Job {
		return nil, fmt.Errorf("%w: no such count", state.ErrNotFound)
	}
	ctx, cancel := context.WithTimeout(context.Background(), jobPace)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		select {
		case <-u.done:
		case <-ctx.Done():
		}
		return u.state(p.Path)
	})
}

// state is how the folder path stands.
func (u *usageCount) state(path string) (api.FileUsage, error) {
	var out api.FileUsage
	select {
	case <-u.done: // looked at before the folder, so a done answer holds all
		out.Done = true
	default:
	}
	if out.Done && u.err != nil {
		out.Failed, out.Reason = true, usageReason(u.err)
		return out, nil
	}
	folder, ok := u.usage.Folder(path)
	if !ok && out.Done {
		return out, fmt.Errorf("%w: no such folder in the count", state.ErrNotFound)
	}
	status := u.usage.Status()
	out.Used, out.Partly, out.Counted, out.Sizes = folder.Used, folder.Partly, status.Entries, status.Sizes
	out.Entries = usageEntries(folder.Entries)
	return out, nil
}

// usageEntries puts as many of the largest entries into the answer as fit and adds up the rest.
func usageEntries(all []diskusage.Entry) (out []api.FileUsageEntry) {
	var rest api.FileUsageEntry
	size := 0
	for _, e := range all {
		wire := api.FileUsageEntry{Name: strings.ToValidUTF8(e.Name, "\ufffd"), Used: e.Used, Dir: e.Dir,
			Unreadable: e.Unreadable, Partly: e.Partly}
		b, _ := json.Marshal(wire)
		size += len(b) + 1
		if e.Name != "" && len(out) < maxUsageEntries && size <= maxFilePart {
			out = append(out, wire)
			continue
		}
		rest.Count, rest.Used, rest.Partly = rest.Count+e.Count, rest.Used+e.Used, rest.Partly || e.Partly
	}
	if rest.Count > 0 {
		out = append(out, rest)
	}
	return out
}

// usageReason says why, without what the system says, which may quote names.
func usageReason(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "Cancelled."
	case errors.Is(err, fsys.ErrPermission):
		return "no permission"
	case errors.Is(err, fsys.ErrNotExist):
		return "no such file or folder"
	}
	return exchange.Reason(err)
}
