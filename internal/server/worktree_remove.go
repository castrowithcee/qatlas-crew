package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodGitWorktreeCheck] = handle((*client).worktreeCheck)
	methods[api.MethodGitWorktreeRemove] = handle((*client).worktreeRemove)
}

const (
	// endWait is how long the programs of a group may take to end before the removal gives up.
	endWait = 10 * time.Second
	// maxNames are the names a check gives of each kind.
	maxNames = 10
)

// removable returns the worktree at path, unless it must never be removed.
func (t repoTrees) removable(path string) (git.Worktree, error) {
	w, err := t.find(path)
	switch {
	case err != nil:
		return w, err
	case w.Main:
		return w, invalid("%v", git.ErrMainWorktree)
	case w.Locked:
		return w, invalid("the worktree is locked, unlock it with git worktree unlock first")
	}
	// git would delete another worktree inside this one without a word if it is ignored.
	for _, other := range t.list {
		if !githost.SamePath(other.Path, w.Path) && within(w.Path, other.Path) {
			return w, invalid("another worktree lies in the folder, remove that one first")
		}
	}
	return w, nil
}

// within reports whether dir is root or lies in it, also through a link or another spelling of the name.
func within(root, dir string) bool {
	want, err := os.Stat(root)
	if err != nil || dir == "" {
		return false
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	for {
		if info, err := os.Stat(dir); err == nil && os.SameFile(want, info) {
			return true
		}
		if parent := filepath.Dir(dir); parent != dir {
			dir = parent
			continue
		}
		return false
	}
}

// checkFiles fills in what of the files of w would be lost, and returns what tells two states of them apart.
func checkFiles(ctx context.Context, w git.Worktree, out *api.WorktreeCheck) (any, error) {
	// Without a linked folder git would answer for a repository around it.
	if w.Prunable {
		return nil, nil
	}
	work, err := git.Status(ctx, githost.Local, githost.Path(w.Path))
	if err != nil {
		return nil, err
	}
	for _, ch := range work.Changes {
		if ch.Untracked || ch.Index == git.Added {
			out.Added++
		} else {
			out.Modified++
		}
		if len(out.Files) < maxNames {
			out.Files = append(out.Files, ch.Path)
		}
	}
	ignored, err := git.Ignored(ctx, githost.Local, githost.Path(w.Path))
	if err != nil {
		return nil, err
	}
	out.Ignored, out.IgnoredNames = len(ignored), ignored[:min(len(ignored), maxNames)]
	_, err = os.Stat(filepath.Join(w.Path, ".gitmodules"))
	out.Submodules = err == nil
	stamp, err := git.Stamp(ctx, githost.Local, githost.Path(w.Path), work.Changes)
	if err != nil {
		return nil, err
	}
	return []any{work.Changes, stamp, ignored}, nil
}

// place is a pane and where it is in the session.
type place struct {
	p        *pane
	space    state.ID
	groupDir string
}

func (s *Server) places() (all []place) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sp := range s.session.Spaces {
		dirs := map[state.ID]string{}
		for _, g := range sp.Groups {
			dirs[g.ID] = g.Path
		}
		for _, t := range sp.Tabs {
			if p := s.panes[t.Pane.ID]; p != nil {
				all = append(all, place{p, sp.ID, dirs[t.Group]})
			}
		}
	}
	return all
}

// running fills in what runs in the worktree at path and returns the panes of its group.
func (c *client) running(path string, out *api.WorktreeCheck) (group []*pane) {
	for _, at := range c.s.places() {
		own := at.groupDir != "" && githost.SamePath(at.groupDir, path)
		if own {
			group = append(group, at.p)
		} else if !within(path, at.p.directory()) {
			continue
		}
		c.s.mu.Lock()
		info := c.s.paneFor(c, at.p)
		c.s.mu.Unlock()
		found := api.WorktreeProgram{Space: at.space, Pane: at.p.id, Name: info.Agent, Status: info.AgentStatus, Group: own}
		if found.Name != "" {
			out.Agents = append(out.Agents, found)
		} else if found.Name = c.s.busyWith(at.p); found.Name != "" {
			out.Programs = append(out.Programs, found)
		}
	}
	return group
}

// busyWith is the program in the foreground of the pane, "" for none and for a shell that waits.
func (s *Server) busyWith(p *pane) string {
	p.inMu.Lock()
	term := p.term
	p.inMu.Unlock()
	if term == nil {
		return ""
	}
	front, name := lookAtProgram(term, s.opts.Agents)
	if front.Prompt {
		return ""
	}
	return cleanText(name, maxName)
}

// check reads what removing w would end and lose, and returns the panes of its group too.
func (c *client) check(ctx context.Context, w git.Worktree) (api.WorktreeCheck, []*pane, error) {
	out := api.WorktreeCheck{Path: w.Path, Branch: w.Branch, Detached: w.Detached}
	files, err := checkFiles(ctx, w, &out)
	if err != nil {
		return out, nil, err
	}
	group := c.running(w.Path, &out)
	// The status of an agent changes all the time and is left out: any agent needs the confirmation.
	var runs []string
	for _, r := range slices.Concat(out.Agents, out.Programs) {
		runs = append(runs, string(r.Pane)+" "+r.Name)
	}
	slices.Sort(runs)
	out.Revision = revision([]any{w, files, runs})
	out.NeedsConfirm = out.Modified+out.Added > 0 || len(out.Agents) > 0 || out.Detached || out.Submodules
	return out, group, nil
}

func (c *client) worktreeCheck(p api.WorktreeAt) (any, error) {
	return c.gitLater(func(ctx context.Context) (any, error) {
		t, err := c.trees(ctx, p.GitAt, "")
		if err != nil {
			return nil, err
		}
		w, err := t.removable(p.Path)
		if err != nil {
			return nil, err
		}
		out, _, err := c.check(ctx, w)
		return out, err
	})
}

func (c *client) worktreeRemove(p api.WorktreeRemove) (any, error) {
	return c.treeLater(p.GitAt, "", func(ctx context.Context, t repoTrees) (any, error) {
		w, err := t.removable(p.Path)
		if err != nil {
			return nil, err
		}
		// Actions of the worktree itself lock its own folder.
		unlock, err := c.s.lockRepo(ctx, w.Path)
		if err != nil {
			return nil, err
		}
		defer unlock()
		now, group, err := c.check(ctx, w)
		switch {
		case err != nil:
			return nil, err
		case now.Revision != p.Revision:
			return api.WorktreeRemoved{
				Status: api.ActionFailed, Check: &now, Hint: "The worktree has changed. Nothing was removed, look at it again.",
			}, nil
		case now.NeedsConfirm && !p.Confirm:
			return nil, invalid("removing this worktree needs confirm")
		}
		// The caller may be a program of the group, which ends and takes its connection with it.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), commitDeadline)
		defer cancel()
		return c.remove(ctx, t.main(), w, now, group)
	})
}

// remove ends the programs of the group, removes the folder and closes the group, in this order: a program keeps its
// folder from being removed on Windows.
func (c *client) remove(ctx context.Context, main string, w git.Worktree, now api.WorktreeCheck,
	group []*pane) (any, error) {
	if !endPrograms(group) {
		c.s.startAgain(group)
		return api.WorktreeRemoved{
			Status: api.ActionFailed, Hint: "A program did not end in time. The worktree and its branch are unchanged.",
		}, nil
	}
	// Without a change to lose git needs no force, and refuses if one has appeared since.
	err := git.RemoveWorktree(ctx, githost.Local, githost.Path(main), githost.Path(w.Path), now.Modified+now.Added > 0 || now.Submodules)
	if err != nil {
		c.s.startAgain(group)
		var refused *git.Error
		if !errors.As(err, &refused) {
			return nil, err
		}
		hint := "The worktree is still at its folder, check what is left in it. The branch is kept."
		if _, err := os.Stat(w.Path); err != nil {
			hint = "The folder is gone but git still lists the worktree. The branch is kept."
		}
		return api.WorktreeRemoved{Status: api.ActionFailed, Output: said(refused), Hint: hint}, nil
	}
	for _, o := range c.s.openGroups() {
		if githost.SamePath(o.path, w.Path) {
			if err := c.closeGroup(o.group, main); err != nil && !errors.Is(err, state.ErrNotFound) {
				return api.WorktreeRemoved{Status: api.ActionDone, Hint: "The folder is removed, its group is still open."}, nil
			}
		}
	}
	return api.WorktreeRemoved{Status: api.ActionDone}, nil
}

// endPrograms closes the panes and waits until their programs have ended. It reports whether all did in time.
func endPrograms(panes []*pane) bool {
	for _, p := range panes {
		p.close()
	}
	late := time.After(endWait)
	for _, p := range panes {
		select {
		case <-p.gone:
		case <-late:
			return false
		}
	}
	return true
}

// startAgain gives panes whose programs were ended for a removal that failed a new program each.
func (s *Server) startAgain(panes []*pane) {
	_ = s.update(launch{}, func() error {
		for _, old := range panes {
			if s.panes[old.id] != old {
				continue
			}
			if old.launch.scratch != "" { // its file is gone
				_ = s.session.ClosePane(old.id)
				continue
			}
			s.replace(old, old.again(), nil)
		}
		s.sync(launch{})
		return nil
	})
}
