package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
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
	running  atomic.Int32
	searches latest
	blames   latest
	// finds and lastFind belong to the goroutine that serves the connection.
	finds    []*searchJob // the oldest first
	lastFind uint64
	// counts and lastCount belong to the goroutine that serves the connection.
	counts    []*usageCount // the oldest first
	lastCount uint64
}

// latest keeps one run for each name. The zero value is ready.
type latest struct {
	mu   sync.Mutex
	runs map[string]*context.CancelFunc
}

// end stops the run of that name, if there is one.
func (l *latest) end(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if stop := l.runs[name]; stop != nil {
		(*stop)()
		delete(l.runs, name)
	}
}

// begin has the run that cancel ends take the place of the one of that name. ended is to be called after it.
func (l *latest) begin(name string, cancel context.CancelFunc) (ended func()) {
	l.end(name)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.runs == nil {
		l.runs = map[string]*context.CancelFunc{}
	}
	l.runs[name] = &cancel
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.runs[name] == &cancel {
			delete(l.runs, name)
		}
	}
}

func init() {
	methods[api.MethodFilesRead] = handle((*client).filesRead)
	methods[api.MethodFilesFind] = handle((*client).filesFind)
	methods[api.MethodFilesGrep] = handle((*client).filesGrep)
	methods[api.MethodFilesMarks] = handle((*client).filesMarks)
	methods[api.MethodFilesSum] = exchanged((*exchange.Files).Sum)
	methods[api.MethodFilesReadable] = exchanged((*exchange.Files).Readable)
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

// fileRoot returns the folder the request starts in: the one it names, else that of the space, as git reads it, of the
// worktree of the group it names, or the one of a tab without a terminal of its own.
func (c *client) fileRoot(at api.FilesAt) (string, error) {
	if at.Root != "" {
		if !validDir(at.Root) {
			return "", invalid("the root is not an absolute path")
		}
		return filepath.Clean(at.Root), nil
	}
	c.s.mu.Lock()
	found, err := c.s.placeFolder(at.Space)
	c.s.mu.Unlock()
	if err != nil {
		return "", err
	}
	if dir := found.read(); validDir(dir) {
		return filepath.Clean(dir), nil
	}
	return "", invalid("the folder of the space is not known")
}

// placeFolder is the folder of a space, worktree group or tab without a terminal of its own, unknown for one on another
// machine.
// The caller holds s.mu.
func (s *Server) placeFolder(id state.ID) (folder, error) {
	if sp, t, err := s.session.FindTab(id); err == nil && t.Kind != state.KindTerminal && sp.Host == "" {
		return s.folderOf(t), nil
	}
	sp, group, err := s.session.FindPlace(id)
	switch {
	case err != nil || sp.Host != "":
		return folder{}, err
	case group != nil:
		return folder{dir: group.Path}, nil
	}
	return s.folderOf(sp.HomeTab()), nil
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
func fileError(err error) error { return exchange.Refused(err) }

// revision changes with v. It cannot fail, unlike JSON with a time far in the future.
func revision(v any) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%#v", v))
	return hex.EncodeToString(sum[:16])
}

// millis leaves out a time that is not known.
func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}
