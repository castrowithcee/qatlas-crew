package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// maxFileWork bounds the file requests one connection may have at a time.
	maxFileWork = 64
	// maxFilePart bounds what one answer holds as JSON, well below proto.MaxFrame.
	maxFilePart = 3 << 19
)

// fileWork is what a connection does with files.
type fileWork struct {
	running atomic.Int32
	mu      sync.Mutex
	stop    context.CancelFunc // ends the latest search
}

func init() {
	methods[api.MethodFilesList] = handle((*client).filesList)
	methods[api.MethodFilesRead] = handle((*client).filesRead)
	methods[api.MethodFilesFind] = handle((*client).filesFind)
	methods[api.MethodFilesGrep] = handle((*client).filesGrep)
	methods[api.MethodFilesMarks] = handle((*client).filesMarks)
}

// fileLater answers from a goroutine of its own, so a slow disk or a long search holds up no key press. ctx ends
// with the connection.
func (c *client) fileLater(ctx context.Context, cancel context.CancelFunc, fn func(context.Context) (any, error)) (any, error) {
	if c.files.running.Add(1) > maxFileWork {
		c.files.running.Add(-1)
		cancel()
		return nil, invalid("too many file requests on one connection")
	}
	return deferred(func() (any, error) {
		defer c.files.running.Add(-1)
		defer cancel()
		go func() {
			select {
			case <-c.done:
				cancel()
			case <-ctx.Done():
			}
		}()
		return fn(ctx)
	}), nil
}

// fileRoot returns the folder the request starts in: the one it names, else that of the space, as git reads it, or of
// the worktree of the group it names.
func (c *client) fileRoot(at api.FilesAt) (string, error) {
	if at.Root != "" {
		if !validDir(at.Root) {
			return "", invalid("the root is not an absolute path")
		}
		return filepath.Clean(at.Root), nil
	}
	c.s.mu.Lock()
	sp, group, err := c.s.session.FindPlace(at.Space)
	var p *pane
	folder := ""
	if err == nil && sp.Host == "" {
		if group != nil {
			folder = group.Path
		} else {
			p = c.s.panes[sp.HomeTab().PaneIDs()[0]]
		}
	}
	c.s.mu.Unlock()
	if err != nil {
		return "", err
	}
	if p != nil {
		folder = p.directory()
	}
	if validDir(folder) {
		return filepath.Clean(folder), nil
	}
	return "", invalid("the folder of the space is not known")
}

// openFiles opens the root of a request.
func (c *client) openFiles(at api.FilesAt) (*files.Tree, string, error) {
	root, err := c.fileRoot(at)
	if err != nil {
		return nil, "", err
	}
	tree, err := files.Open(root)
	if err != nil {
		return nil, "", fileError(err)
	}
	return tree, root, nil
}

// fileError keeps what the system says, which may quote names, out of the answer.
func fileError(err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: no such file or folder", state.ErrNotFound)
	case errors.Is(err, files.ErrOutside):
		return invalid("%v", files.ErrOutside)
	case errors.Is(err, files.ErrKind):
		return invalid("%v", files.ErrKind)
	}
	return invalid("cannot read the file or folder")
}

// revision changes with v. It cannot fail, unlike JSON with a time far in the future.
func revision(v any) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%#v", v))
	return hex.EncodeToString(sum[:16])
}

func (c *client) filesList(p api.FilesList) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(context.Context) (any, error) {
		tree, root, err := c.openFiles(p.FilesAt)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tree.Close() }()
		entries, more, err := tree.List(p.Path)
		if err != nil {
			return nil, fileError(err)
		}
		return listPart(root, entries, more, p), nil
	})
}

// millis leaves out a time that is not known.
func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// listPart puts as many entries from p.Offset on into the answer as fit.
func listPart(root string, entries []files.Entry, more bool, p api.FilesList) api.FileList {
	// The entries hold the time to the nanosecond, so a quick change is not missed.
	out := api.FileList{Root: root, Revision: revision(entries), Entries: []api.FileEntry{}}
	if out.Revision == p.Revision {
		out.Unchanged = true
		return out
	}
	out.Total, out.Truncated = len(entries), more
	size := 0
	for i := max(0, p.Offset); i < len(entries); i++ {
		e := entries[i]
		wire := api.FileEntry{
			Name: e.Name, Kind: string(e.Kind), Size: e.Size, Modified: millis(e.Modified),
			Hidden: e.Hidden, Target: e.Target, OpenDir: e.OpenDir, Broken: e.Broken,
		}
		b, _ := json.Marshal(wire)
		if size += len(b) + 1; size > maxFilePart {
			out.Next = i
			break
		}
		out.Entries = append(out.Entries, wire)
	}
	return out
}

func (c *client) filesRead(p api.FilesRead) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(context.Context) (any, error) {
		tree, root, err := c.openFiles(p.FilesAt)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tree.Close() }()
		f, err := tree.Read(p.Path)
		if err != nil {
			return nil, fileError(err)
		}
		if f.Revision == p.Revision {
			return api.FileContent{Root: root, Revision: f.Revision, Unchanged: true}, nil
		}
		return api.FileContent{
			Root: root, Revision: f.Revision, Status: string(f.Status), Text: f.Text, Encoding: f.Encoding, EOL: f.EOL,
			Size: f.Size, Modified: millis(f.Modified),
		}, nil
	})
}
