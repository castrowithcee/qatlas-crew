package server

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// jobPace is how long files.job.read waits for a job that goes on.
	jobPace = 250 * time.Millisecond
)

func init() {
	methods[api.MethodFilesJobRead] = handle((*client).filesJobRead)
	methods[api.MethodFilesJobEnd] = handle((*client).filesJobEnd)
	methods[api.MethodFilesJobAgain] = handle((*client).filesJobAgain)
}

// fileJobs are the jobs of a server that work on many files, and the folder of its downloads. The zero value is ready.
type fileJobs struct {
	mu   sync.Mutex
	jobs []*fileJob // the oldest first
	last uint64
	// downloads are the jobs whose archive is still there.
	downloads map[string]*fileJob
	folder    string // of this server, empty until the first download
	unlock    func()
}

// fileJob is work on files that goes on in the background. Whoever starts one sets the first group of fields.
type fileJob struct {
	// run does the work until its context ends, and leaves nothing half done. It keeps state up to date.
	run func(context.Context, *fileJob) error
	// owner is the only one that knows the job, which ends with its connection. Without one it goes on for anybody.
	owner    *client
	download bool // the job gets a folder, whose content goes with it
	// repeats says that run goes on where it was if it is called again after it left something out.
	repeats bool
	// g is the sudo that the next run may use, nil without. The run releases it.
	g *sudoGrant
	// ways are those of the next run, for files.Elevated.Guard. mu guards it once the job has started.
	ways []files.Way

	id  string
	dir string // of a download, else empty

	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{} // closed when the job has ended
	state   api.FileJob
	dropped bool // the archive of a download is not wanted any more
}

// startJob runs j in the background and returns its id.
func (s *Server) startJob(j *fileJob) (string, error) {
	a := &s.fileJobs
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.jobs) >= maxJobs {
		i := slices.IndexFunc(a.jobs, (*fileJob).ended)
		if i < 0 {
			return "", invalid("too many jobs are running")
		}
		a.jobs = slices.Delete(a.jobs, i, i+1)
	}
	a.last++
	j.id = strconv.FormatUint(a.last, 10)
	if err := s.enlist(j); err != nil {
		return "", err
	}
	a.jobs = append(a.jobs, j)
	s.launchJob(j)
	return j.id, nil
}

// enlist makes the stop wait for j, and gives a download its folder. The caller holds s.fileJobs.mu.
func (s *Server) enlist(j *fileJob) error {
	if j.owner != nil {
		select {
		case <-j.owner.done:
			return invalid("the connection has ended")
		default:
		}
	}
	if j.download {
		if err := s.addDownload(j); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		delete(s.fileJobs.downloads, j.id) // closeDownloads removes the folder
		return invalid("the server is stopping")
	}
	s.paneWork.Add(1) // the stop waits for the job to clean up
	return nil
}

// launchJob begins a run of j, which is enlisted.
func (s *Server) launchJob(j *fileJob) {
	ctx, cancel := context.WithCancel(context.Background())
	j.mu.Lock()
	j.cancel, j.done, j.state = cancel, make(chan struct{}), api.FileJob{}
	j.mu.Unlock()
	go s.runFileJob(ctx, cancel, j)
}

func (j *fileJob) ended() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.state.Done
}

// unfinished reports that another run of j has something to do. The caller holds j.mu.
func (j *fileJob) unfinished() bool { return j.repeats && (j.state.Failed || j.state.LeftCount > 0) }

func (s *Server) runFileJob(ctx context.Context, cancel context.CancelFunc, j *fileJob) {
	defer s.paneWork.Done()
	defer cancel()
	defer s.guard("file job")
	go func() {
		select {
		case <-s.quit:
			cancel()
		case <-ctx.Done():
		}
	}()
	err := j.run(ctx, j)
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.Done, j.state.Entry = true, ""
	if err != nil {
		j.state.Failed, j.state.Reason = true, jobReason(err)
	}
	// Before done is closed: who learns of the end finds nothing left.
	if j.dir != "" && (err != nil || j.dropped) {
		_ = os.RemoveAll(j.dir)
	}
	close(j.done)
}

// drop stops a job. The archive of a download goes at once or when the job ends.
func (j *fileJob) drop() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.cancel()
	j.dropped = true
	if j.dir != "" && j.state.Done {
		_ = os.RemoveAll(j.dir)
	}
}

// dropJobs ends the jobs of a client that is gone.
func (s *Server) dropJobs(c *client) {
	a := &s.fileJobs
	var gone []*fileJob
	a.mu.Lock()
	for id, j := range a.downloads {
		if j.owner == c {
			gone = append(gone, j)
			delete(a.downloads, id)
		}
	}
	a.jobs = slices.DeleteFunc(a.jobs, func(j *fileJob) bool {
		if j.owner == c && !j.download {
			gone = append(gone, j)
		}
		return j.owner == c
	})
	a.mu.Unlock()
	for _, j := range gone {
		j.drop()
	}
}

// forgetJob takes j off the list.
func (s *Server) forgetJob(j *fileJob) {
	a := &s.fileJobs
	a.mu.Lock()
	defer a.mu.Unlock()
	a.jobs = slices.DeleteFunc(a.jobs, func(other *fileJob) bool { return other == j })
}

// fileJob finds a job that c may know.
func (c *client) fileJob(id string) (*fileJob, error) {
	a := &c.s.fileJobs
	a.mu.Lock()
	defer a.mu.Unlock()
	j := a.downloads[id]
	if j == nil {
		if i := slices.IndexFunc(a.jobs, func(j *fileJob) bool { return j.id == id }); i >= 0 {
			j = a.jobs[i]
		}
	}
	if j == nil || j.owner != nil && j.owner != c {
		return nil, fmt.Errorf("%w: no such job", state.ErrNotFound)
	}
	return j, nil
}

func (c *client) filesJobRead(p api.FileJobRef) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), jobPace)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		j, err := c.fileJob(p.Job)
		if err != nil {
			return nil, err
		}
		j.mu.Lock()
		done := j.done
		j.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
		}
		j.mu.Lock()
		out, keep := j.state, j.unfinished()
		j.mu.Unlock()
		if out.Done && !keep {
			c.s.forgetJob(j)
		}
		return out, nil
	})
}

func (c *client) filesJobEnd(p api.FileJobRef) (any, error) {
	j, err := c.fileJob(p.Job)
	if err != nil {
		return nil, err
	}
	if j.dir != "" {
		a := &c.s.fileJobs
		a.mu.Lock()
		delete(a.downloads, j.id)
		a.mu.Unlock()
	} else if j.repeats && j.ended() { // nobody will read it
		c.s.forgetJob(j)
	}
	j.drop()
	return nil, nil
}

func (c *client) filesJobAgain(p api.FileJobAgain) (any, error) {
	j, err := c.fileJob(p.Job)
	if err != nil {
		return nil, err
	}
	if !p.Sudo {
		return nil, c.launchAgain(j, nil)
	}
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) { return nil, c.againWithSudo(ctx, j) })
}

func (c *client) againWithSudo(ctx context.Context, j *fileJob) error {
	if err := sudoMissing(); err != nil {
		return err
	}
	j.mu.Lock()
	ways := j.ways
	j.mu.Unlock()
	g, err := c.holdFor(ctx, ways)
	if err != nil {
		return err
	}
	if err = c.launchAgain(j, g); err != nil {
		c.releaseSudo(g)
	}
	return err
}

func (c *client) launchAgain(j *fileJob, g *sudoGrant) error {
	a := &c.s.fileJobs
	a.mu.Lock()
	defer a.mu.Unlock()
	j.mu.Lock()
	able := j.state.Done && j.unfinished()
	j.mu.Unlock()
	if !able {
		return invalid("there is nothing left to do for this job")
	}
	if err := c.s.enlist(j); err != nil {
		return err
	}
	j.g = g
	c.s.launchJob(j)
	return nil
}
