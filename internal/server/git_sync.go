package server

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodGitFetch] = handle((*client).gitFetch)
	methods[api.MethodGitPull] = handle((*client).gitPull)
	methods[api.MethodGitPush] = handle((*client).gitPush)
	methods[api.MethodGitJobRead] = handle((*client).gitJobRead)
	methods[api.MethodGitJobCancel] = handle((*client).gitJobCancel)
}

const (
	// syncDeadline ends a job even where something waits for an answer nobody can give.
	syncDeadline = 15 * time.Minute
	// readWait is how long git.job.read waits for news.
	readWait = 5 * time.Second
	// maxJobLines are the lines a job keeps, and maxJobs the jobs a server keeps.
	maxJobLines = 1000
	maxJobs     = 16
)

// gitSyncs are the locks of the repositories and the jobs of a server. The zero value is ready.
type gitSyncs struct {
	mu    sync.Mutex
	locks map[string]chan struct{}
	jobs  []*gitJob // the oldest first
	last  uint64

	running int  // actions, also those that wait for a lock
	closed  bool // the server leaves, see finishGit
}

// lockRepo waits until no other action changes the repository root.
func (s *Server) lockRepo(ctx context.Context, root string) (unlock func(), err error) {
	// A link or a short name must not give the same folder a second lock.
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	s.syncs.mu.Lock()
	if s.syncs.closed {
		s.syncs.mu.Unlock()
		return nil, errStopping
	}
	s.syncs.running++
	if s.syncs.locks == nil {
		s.syncs.locks = map[string]chan struct{}{}
	}
	l := s.syncs.locks[root]
	if l == nil {
		l = make(chan struct{}, 1)
		s.syncs.locks[root] = l
	}
	s.syncs.mu.Unlock()
	select {
	case l <- struct{}{}:
		return func() { <-l; s.gitOver() }, nil
	case <-ctx.Done():
		s.gitOver()
		return nil, invalid("another git action is running on this repository")
	}
}

// gitJob is a fetch, pull, push or clone.
type gitJob struct {
	id     string
	cancel context.CancelFunc
	clone  *api.GitCloneRun // nil unless it is a clone, without the job
	// explain says what to do next after a failure.
	explain func(ctx context.Context, err error) string

	mu       sync.Mutex
	lines    []string
	first    int // the number of lines[0]
	progress string
	percent  int
	done     bool
	failed   bool
	hint     string
	login    bool
	leftover string
	space    state.ID
	news     chan struct{} // closed and replaced with every change
}

func (j *gitJob) change(fn func()) {
	j.mu.Lock()
	defer j.mu.Unlock()
	fn()
	close(j.news)
	j.news = make(chan struct{})
}

func (j *gitJob) say(line string) {
	j.change(func() {
		j.lines = append(j.lines, clip(strings.ToValidUTF8(line, "?"), maxGitLine))
		if over := len(j.lines) - maxJobLines; over > 0 {
			j.lines = slices.Delete(j.lines, 0, over)
			j.first += over
		}
	})
}

func (j *gitJob) report() git.Report {
	return git.Report{Say: j.say, Progress: func(line string, percent int) {
		j.change(func() { j.progress, j.percent = clip(strings.ToValidUTF8(line, "?"), maxGitLine), percent })
	}}
}

// ended reports whether the job is over, which read says only along with the last lines.
func (j *gitJob) ended() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.done
}

// read is the state from line from on, and a channel that closes with the next change.
func (j *gitJob) read(from int) (api.GitJob, <-chan struct{}) {
	j.mu.Lock()
	defer j.mu.Unlock()
	from = max(min(from, j.first+len(j.lines)), j.first)
	part := fitting(j.lines[from-j.first:])
	out := api.GitJob{
		Lines: slices.Clone(part), Next: from + len(part), Progress: j.progress, Percent: j.percent,
	}
	if out.Next == j.first+len(j.lines) {
		out.Done, out.Failed, out.Hint = j.done, j.failed, j.hint
		out.Login, out.Leftover, out.Space = j.login, j.leftover, j.space
	}
	return out, j.news
}

// startJob runs fn in the background, once no other action changes the repository.
func (c *client) startJob(at api.GitAt, fn func(ctx context.Context, root string, r git.Report) error) (any, error) {
	return c.gitLater(func(context.Context) (any, error) {
		root, err := c.repository(at)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), syncDeadline)
		j, err := c.s.addJob(cancel, nil)
		if err != nil {
			cancel()
			return nil, err
		}
		j.explain = func(ctx context.Context, err error) string { return syncHint(ctx, root, err) }
		go c.s.runJob(ctx, j, root, fn)
		return api.GitStarted{Job: j.id}, nil
	})
}

func (s *Server) addJob(cancel context.CancelFunc, clone *api.GitCloneRun) (*gitJob, error) {
	s.syncs.mu.Lock()
	defer s.syncs.mu.Unlock()
	if len(s.syncs.jobs) >= maxJobs {
		i := slices.IndexFunc(s.syncs.jobs, func(j *gitJob) bool {
			out, _ := j.read(0)
			return out.Done
		})
		if i < 0 {
			return nil, invalid("too many git jobs are running")
		}
		s.syncs.jobs = slices.Delete(s.syncs.jobs, i, i+1)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return nil, invalid("the server is stopping")
	}
	s.paneWork.Add(1) // the stop waits for git to end
	s.syncs.last++
	j := &gitJob{id: strconv.FormatUint(s.syncs.last, 10), cancel: cancel, clone: clone,
		news: make(chan struct{})}
	s.syncs.jobs = append(s.syncs.jobs, j)
	return j, nil
}

func (s *Server) runJob(ctx context.Context, j *gitJob, root string,
	fn func(ctx context.Context, root string, r git.Report) error) {
	defer s.paneWork.Done()
	defer j.cancel()
	defer s.guard("git")
	go func() {
		select {
		case <-s.quit:
			j.cancel()
		case <-ctx.Done():
		}
	}()
	unlock, err := s.lockRepo(ctx, root)
	if err == nil {
		err = fn(ctx, root, j.report())
		unlock()
	} else if ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	hint := ""
	if err != nil {
		var refused *git.Error
		if !errors.As(err, &refused) {
			j.say(err.Error())
		}
		hint = j.explain(ctx, err)
	}
	j.change(func() { j.done, j.failed, j.hint, j.progress = true, err != nil, hint, "" })
}

// syncHints are the next steps for the reasons package git knows.
var syncHints = []struct {
	reason error
	hint   string
}{
	{git.ErrRejected, "The remote is ahead. Pull first, then push again. There is no force push."},
	{git.ErrDiverged, "Run git pull --rebase or git pull --no-rebase in a pane, or set pull.rebase."},
	{git.ErrNoRemote, "Add a remote with git remote add in a pane."},
	{git.ErrWhichRemote, "Choose one with git push -u REMOTE BRANCH in a pane."},
	{git.ErrNoUpstream, "Push first, or set one with git branch --set-upstream-to in a pane."},
	{git.ErrOtherName, "Push in a pane and name the remote branch."},
	{git.ErrMoved, "Look at the branches again."},
	{context.Canceled, "Cancelled."},
	{context.DeadlineExceeded, "Git did not finish in time and was stopped. Run it in a pane."},
}

// askedFor are the words of git and ssh where they wanted to ask something.
var askedFor = []string{
	"terminal prompts disabled", "could not read Username", "could not read Password", "Permission denied",
	"Host key verification failed", "passphrase", "Authentication failed", "/dev/tty",
}

func syncHint(ctx context.Context, root string, err error) string {
	for _, h := range syncHints {
		if errors.Is(err, h.reason) {
			return h.hint
		}
	}
	said := err.Error()
	if slices.ContainsFunc(askedFor, func(sign string) bool { return strings.Contains(said, sign) }) {
		return "Git may have asked for input, which nothing here can give. Load the key with ssh-add or set up a " +
			"credential helper, or run the command once in a pane, which also accepts an unknown host."
	}
	if w, err := git.Status(ctx, githost.Local, githost.Path(root)); err == nil && slices.ContainsFunc(w.Changes, func(c git.Change) bool { return c.Unmerged }) {
		return "There are conflicts. Resolve them in the files, then commit."
	}
	return switchHint(ctx, root, said)
}

func (c *client) gitFetch(p api.GitAt) (any, error) {
	return c.startJob(p, func(ctx context.Context, root string, r git.Report) error {
		return git.Fetch(ctx, githost.Local, githost.Path(root), r)
	})
}

func (c *client) gitPull(p api.GitSync) (any, error) {
	return c.startJob(p.GitAt, func(ctx context.Context, root string, r git.Report) error {
		return git.Pull(ctx, githost.Local, githost.Path(root), p.Branch, r)
	})
}

func (c *client) gitPush(p api.GitSync) (any, error) {
	return c.startJob(p.GitAt, func(ctx context.Context, root string, r git.Report) error {
		return git.Push(ctx, githost.Local, githost.Path(root), p.Branch, r)
	})
}

func (s *Server) job(id string) (*gitJob, error) {
	s.syncs.mu.Lock()
	defer s.syncs.mu.Unlock()
	if i := slices.IndexFunc(s.syncs.jobs, func(j *gitJob) bool { return j.id == id }); i >= 0 {
		return s.syncs.jobs[i], nil
	}
	return nil, fmt.Errorf("%w: no such git job", state.ErrNotFound)
}

func (s *Server) dropJob(j *gitJob) {
	s.syncs.mu.Lock()
	defer s.syncs.mu.Unlock()
	s.syncs.jobs = slices.DeleteFunc(s.syncs.jobs, func(other *gitJob) bool { return other == j })
}

func (c *client) gitJobRead(p api.GitJobRead) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readWait)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		j, err := c.s.job(p.Job)
		if err != nil {
			return nil, err
		}
		out, news := j.read(p.From)
		if len(out.Lines) == 0 && !out.Done {
			select {
			case <-news:
			case <-ctx.Done():
			}
			out, _ = j.read(p.From)
		}
		// Every client that follows a clone has to learn how it ended. addJob makes room.
		if out.Done && j.clone == nil {
			c.s.dropJob(j)
		}
		return out, nil
	})
}

func (c *client) gitJobCancel(p api.GitJobRef) (any, error) {
	j, err := c.s.job(p.Job)
	if err != nil {
		return nil, err
	}
	j.cancel()
	return nil, nil
}
