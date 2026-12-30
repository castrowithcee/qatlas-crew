package server

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodGitClone] = handle((*client).gitClone)
	methods[api.MethodGitClones] = handle((*client).gitClones)
}

const (
	// cloneDeadline is longer than that of a fetch: a large repository takes its time.
	cloneDeadline = 2 * time.Hour
	// clonePrefix begins the name of the hidden folder that holds a clone until it is complete.
	clonePrefix fsys.TempPrefix = ".qcrew-clone-"
)

// userInfo is who logs in, as an address in what git says may name it.
var userInfo = regexp.MustCompile(`://[^/\s'"]*@`)

// gitClone checks all of p itself, whatever the client has checked, and starts the job.
func (c *client) gitClone(p api.GitClone) (any, error) {
	return c.gitLater(func(context.Context) (any, error) {
		// The errors of ParseSource never repeat the address, which may hold a password.
		from, err := git.ParseSource(p.Address)
		if err != nil {
			return nil, invalid("%v", err)
		}
		dir, err := cloneTarget(p.Dir, p.Name)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), cloneDeadline)
		j, err := c.s.addJob(cancel, &api.GitCloneRun{Address: from.URL, Dir: dir, Name: p.Name})
		if err != nil {
			cancel()
			return nil, err
		}
		j.explain = func(_ context.Context, err error) string { return cloneHint(err) }
		go c.s.runJob(ctx, j, filepath.Join(dir, p.Name), func(ctx context.Context, target string, r git.Report) error {
			return c.clone(ctx, j, git.CloneSpec{From: from, Dir: githost.Path(dir), Name: p.Name,
				TempPrefix: clonePrefix, Report: masked(r)}, target)
		})
		return api.GitStarted{Job: j.id}, nil
	})
}

func (c *client) gitClones(struct{}) (any, error) {
	c.s.syncs.mu.Lock()
	defer c.s.syncs.mu.Unlock()
	out := api.GitClones{}
	for _, j := range c.s.syncs.jobs {
		if j.clone != nil && !j.ended() {
			run := *j.clone
			run.Job = j.id
			out.Clones = append(out.Clones, run)
		}
	}
	return out, nil
}

// cloneTarget is the folder a clone goes into. name has to be one new entry of it.
func cloneTarget(dir, name string) (string, error) {
	if name == "" || name == "." || strings.Contains(name, "..") || strings.HasPrefix(name, "-") ||
		strings.ContainsAny(name, `/\`) || strings.ContainsFunc(name, unicode.IsControl) {
		return "", invalid("the name is not the name of one new folder")
	}
	home, _ := os.UserHomeDir()
	dir = expandHome(dir, home, runtime.GOOS)
	if !validDir(dir) {
		return "", invalid("the folder is not an absolute path")
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", invalid("the folder is not there")
	}
	if _, err := os.Lstat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
		return "", invalid("%q is there already", name)
	}
	return filepath.Clean(dir), nil
}

// masked takes who logs in out of what git says.
func masked(r git.Report) git.Report {
	hide := func(line string) string { return userInfo.ReplaceAllString(line, "://") }
	return git.Report{
		Say:      func(line string) { r.Say(hide(line)) },
		Progress: func(line string, percent int) { r.Progress(hide(line), percent) },
	}
}

// clone clones and opens the new folder as a space, whether the client is still there or not.
func (c *client) clone(ctx context.Context, j *gitJob, spec git.CloneSpec, target string) error {
	if err := git.Clone(ctx, githost.Local, spec); err != nil {
		var left *git.LeftoverError
		j.change(func() {
			j.login = errors.Is(err, git.ErrLogin)
			if errors.As(err, &left) {
				j.leftover = fsys.Native("", left.Path)
			}
		})
		return err
	}
	made, err := c.create(launch{Launch: api.Launch{Dir: target}}, false, func(s *state.Session) (*state.Tab, error) {
		sp, err := s.FindSpace(s.NewAutoSpace(startName(target), ""))
		if err != nil {
			return nil, err
		}
		return sp.Tabs[0], nil
	})
	if err != nil {
		return errors.New("cloned to " + target + ", but no space was opened: " + err.Error())
	}
	j.change(func() { j.space = made.(api.Created).Space })
	return nil
}

func cloneHint(err error) string {
	var left *git.LeftoverError
	switch {
	case errors.As(err, &left):
		return "An unfinished clone is left at " + fsys.Native("", left.Path) + ". Remove it by hand."
	case errors.Is(err, context.Canceled):
		return "Cancelled."
	case errors.Is(err, context.DeadlineExceeded):
		return "Git did not finish in time and was stopped. Clone in a pane."
	case errors.Is(err, fsys.ErrExist):
		return "The folder is there already."
	}
	return ""
}
