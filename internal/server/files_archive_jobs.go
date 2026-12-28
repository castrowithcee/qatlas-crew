package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/archive"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// jobPace is how long files.job.read waits for a job that goes on.
	jobPace = 250 * time.Millisecond
	// maxLeftListed bounds how many entries of each list an answer holds, well below proto.MaxFrame.
	maxLeftListed = 100
)

func init() {
	methods[api.MethodFilesJobRead] = handle((*client).filesJobRead)
	methods[api.MethodFilesJobEnd] = handle((*client).filesJobEnd)
}

// archiveJobs are the jobs of a server that pack or unpack, and the folder of its downloads. The zero value is ready.
type archiveJobs struct {
	mu   sync.Mutex
	jobs []*archiveJob // the oldest first
	last uint64
	// downloads are the jobs whose archive is still there.
	downloads map[string]*archiveJob
	folder    string // of this server, empty until the first download
	unlock    func()
}

// archiveJob is a pack or unpack.
type archiveJob struct {
	id     string
	cancel context.CancelFunc
	done   chan struct{} // closed when the job has ended
	owner  *client       // of a download, else nil
	dir    string        // of a download, else empty

	mu      sync.Mutex
	state   api.FileJob
	dropped bool // the archive of a download is not wanted any more
}

func (j *archiveJob) progress(p archive.Progress) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.Entry = clip(strings.ToValidUTF8(p.Entry, "?"), maxGitLine)
	j.state.Files, j.state.TotalFiles, j.state.Bytes, j.state.TotalBytes = p.Files, p.TotalFiles, p.Bytes, p.TotalBytes
}

func (j *archiveJob) made(root, path string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.Root, j.state.Path = root, path
}

func (j *archiveJob) leftOut(left, unread []archive.Left, leftover error) {
	list := func(all []archive.Left) (out []api.FileLeft) {
		for _, l := range all[:min(len(all), maxLeftListed)] {
			out = append(out, api.FileLeft{Name: clip(strings.ToValidUTF8(l.Name, "?"), maxGitLine), Reason: archiveReason(l.Err)})
		}
		return out
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.Left, j.state.LeftCount = list(left), len(left)
	j.state.Unread, j.state.UnreadCount = list(unread), len(unread)
	j.state.Leftover = leftover != nil
}

// archiveReason says why, without what the system says, which may quote names.
func archiveReason(err error) string {
	for _, known := range []error{
		archive.ErrNoArchive, archive.ErrDamaged, archive.ErrTooLarge, archive.ErrChanged, archive.ErrEncrypted,
		archive.ErrUnsafe, archive.ErrOutside, archive.ErrSpecial, archive.ErrReplaced, archive.ErrName,
		archive.ErrIncomplete, archive.ErrNothing, files.ErrName,
	} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "Cancelled."
	case files.IsNoRoom(err):
		return files.ErrNoRoom.Error()
	case errors.Is(err, fs.ErrExist):
		return "the name is taken"
	case errors.Is(err, fs.ErrInvalid):
		return files.ErrName.Error()
	case errors.Is(err, errors.ErrUnsupported):
		return "this system cannot make it"
	}
	return exchange.Reason(err)
}

// startArchive runs fn in the background. With an owner it is a download: it gets a folder and ends with the owner.
func (s *Server) startArchive(owner *client, fn func(context.Context, *archiveJob) error) (string, error) {
	a := &s.archives
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.jobs) >= maxJobs {
		i := slices.IndexFunc(a.jobs, (*archiveJob).ended)
		if i < 0 {
			return "", invalid("too many jobs are running")
		}
		a.jobs = slices.Delete(a.jobs, i, i+1)
	}
	a.last++
	ctx, cancel := context.WithCancel(context.Background())
	j := &archiveJob{id: strconv.FormatUint(a.last, 10), owner: owner, cancel: cancel, done: make(chan struct{})}
	if err := s.enlist(j); err != nil {
		cancel()
		return "", err
	}
	a.jobs = append(a.jobs, j)
	go s.runArchive(ctx, j, fn)
	return j.id, nil
}

// enlist makes the stop wait for j, and gives a download its folder. The caller holds s.archives.mu.
func (s *Server) enlist(j *archiveJob) error {
	if j.owner != nil {
		if err := s.addDownload(j); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		delete(s.archives.downloads, j.id) // closeDownloads removes the folder
		return invalid("the server is stopping")
	}
	s.paneWork.Add(1) // the stop waits for the job to clean up
	return nil
}

func (j *archiveJob) ended() bool {
	select {
	case <-j.done:
		return true
	default:
		return false
	}
}

func (s *Server) runArchive(ctx context.Context, j *archiveJob, fn func(context.Context, *archiveJob) error) {
	defer s.paneWork.Done()
	defer j.cancel()
	defer s.guard("archive")
	go func() {
		select {
		case <-s.quit:
			j.cancel()
		case <-ctx.Done():
		}
	}()
	err := fn(ctx, j)
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.Done, j.state.Entry = true, ""
	if err != nil {
		j.state.Failed, j.state.Reason = true, archiveReason(err)
	}
	// Before done is closed: who learns of the end finds nothing left.
	if j.dir != "" && (err != nil || j.dropped) {
		_ = os.RemoveAll(j.dir)
	}
	close(j.done)
}

// drop stops a download and removes its archive, at once or when the job ends.
func (j *archiveJob) drop() {
	j.cancel()
	j.mu.Lock()
	defer j.mu.Unlock()
	j.dropped = true
	if j.ended() {
		_ = os.RemoveAll(j.dir)
	}
}

func (s *Server) archiveJob(id string) *archiveJob {
	a := &s.archives
	a.mu.Lock()
	defer a.mu.Unlock()
	if j := a.downloads[id]; j != nil {
		return j
	}
	if i := slices.IndexFunc(a.jobs, func(j *archiveJob) bool { return j.id == id }); i >= 0 {
		return a.jobs[i]
	}
	return nil
}

func (c *client) filesJobRead(p api.FileJobRef) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), jobPace)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		j := c.s.archiveJob(p.Job)
		if j == nil {
			return nil, fmt.Errorf("%w: no such job", state.ErrNotFound)
		}
		select {
		case <-j.done:
		case <-ctx.Done():
		}
		j.mu.Lock()
		out := j.state
		j.mu.Unlock()
		if out.Done {
			a := &c.s.archives
			a.mu.Lock()
			a.jobs = slices.DeleteFunc(a.jobs, func(other *archiveJob) bool { return other == j })
			a.mu.Unlock()
		}
		return out, nil
	})
}

func (c *client) filesJobEnd(p api.FileJobRef) (any, error) {
	j := c.s.archiveJob(p.Job)
	if j == nil {
		return nil, fmt.Errorf("%w: no such job", state.ErrNotFound)
	}
	if j.dir == "" {
		j.cancel()
		return nil, nil
	}
	a := &c.s.archives
	a.mu.Lock()
	delete(a.downloads, j.id)
	a.mu.Unlock()
	j.drop()
	return nil, nil
}
