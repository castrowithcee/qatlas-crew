package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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

// maxCounts is how many counts a connection has at a time: two folders can show side by side.
const maxCounts = 2

// usageFiles lets a test put itself into the way of a count.
var usageFiles = func(f fsys.FS) fsys.FS { return f }

func init() {
	methods[api.MethodFilesUsageStart] = handle((*client).filesUsageStart)
	methods[api.MethodFilesUsageRead] = handle((*client).filesUsageRead)
	methods[api.MethodFilesUsageEnd] = handle((*client).filesUsageEnd)
}

// usageCount is a count of a connection.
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
	c.makeRoomForCount()
	ctx, cancel := context.WithCancel(context.Background())
	c.files.lastCount++
	u := &usageCount{id: strconv.FormatUint(c.files.lastCount, 10), usage: diskusage.New(), cancel: cancel,
		done: make(chan struct{})}
	c.files.counts = append(c.files.counts, u)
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

// makeRoomForCount gives up the oldest count once there are as many as there may be, first one that is over.
func (c *client) makeRoomForCount() {
	if len(c.files.counts) >= maxCounts {
		c.endCount(max(slices.IndexFunc(c.files.counts, (*usageCount).over), 0))
	}
}

func (u *usageCount) over() bool {
	select {
	case <-u.done:
		return true
	default:
		return false
	}
}

// endCount stops a count and forgets it.
func (c *client) endCount(i int) {
	c.files.counts[i].cancel()
	c.files.counts = slices.Delete(c.files.counts, i, i+1)
}

// endUsage ends all counts of the connection.
func (c *client) endUsage() {
	for len(c.files.counts) > 0 {
		c.endCount(0)
	}
}

// countOf is the place of a count, -1 if there is none with that id.
func (c *client) countOf(id string) int {
	return slices.IndexFunc(c.files.counts, func(u *usageCount) bool { return u.id == id })
}

func (c *client) filesUsageEnd(p api.FileUsageRef) (any, error) {
	if i := c.countOf(p.Job); i >= 0 {
		c.endCount(i)
	}
	return nil, nil
}

func (c *client) filesUsageRead(p api.FileUsageRead) (any, error) {
	i := c.countOf(p.Job)
	if i < 0 {
		return nil, fmt.Errorf("%w: no such count", state.ErrNotFound)
	}
	u := c.files.counts[i]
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
	out.Done = u.over() // looked at before the folder, so a done answer holds all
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
