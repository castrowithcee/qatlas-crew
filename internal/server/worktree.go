package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodGitWorktrees] = handle((*client).worktrees)
	methods[api.MethodGitWorktreeSuggest] = handle((*client).worktreeSuggest)
	methods[api.MethodGitWorktreeCreate] = handle((*client).worktreeCreate)
	methods[api.MethodGitWorktreeOpen] = handle((*client).worktreeOpen)
	methods[api.MethodGroupClose] = handle((*client).groupClose)
}

// repoTrees are the worktrees of the repository of a space. git lists the main one first.
type repoTrees struct {
	space state.ID
	list  []git.Worktree
}

func (t repoTrees) main() string { return t.list[0].Path }

// find returns the worktree at path. Only one git lists for the repository counts.
func (t repoTrees) find(path string) (git.Worktree, error) {
	for _, w := range t.list {
		if githost.SamePath(w.Path, path) {
			return w, nil
		}
	}
	return git.Worktree{}, fmt.Errorf("%w: no such worktree of the repository", state.ErrNotFound)
}

// treeLater runs fn on the worktrees of the repository that dir or at names, alone among the actions on that
// repository.
func (c *client) treeLater(at api.GitAt, dir string, fn func(context.Context, repoTrees) (any, error)) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commitDeadline)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		t, err := c.trees(ctx, at, dir)
		if err != nil {
			return nil, gitError(err)
		}
		unlock, err := c.s.lockRepo(ctx, t.main())
		if err != nil {
			return nil, err
		}
		defer unlock()
		// The list may have changed while this waited.
		if t, err = c.trees(ctx, at, dir); err != nil {
			return nil, gitError(err)
		}
		out, err := fn(ctx, t)
		if err != nil {
			return nil, gitError(err)
		}
		return out, nil
	})
}

// openGroup is a worktree group of the session with its first pane, empty where it has no terminal.
type openGroup struct {
	space, group, tab, pane state.ID
	path                    string
}

// openGroups are the groups of all spaces.
func (s *Server) openGroups() (all []openGroup) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sp := range s.session.Spaces {
		for _, g := range sp.Groups {
			o := openGroup{space: sp.ID, group: g.ID, path: g.Path}
			if i := slices.IndexFunc(sp.Tabs, func(t *state.Tab) bool { return t.Group == g.ID && t.Kind == state.KindTerminal }); i >= 0 {
				o.tab, o.pane = sp.Tabs[i].ID, sp.Tabs[i].Pane.ID
			}
			all = append(all, o)
		}
	}
	return all
}

// groupAt returns the group that has the worktree at path open.
func (s *Server) groupAt(path string) (openGroup, bool) {
	for _, o := range s.openGroups() {
		if githost.SamePath(o.path, path) {
			return o, true
		}
	}
	return openGroup{}, false
}

func (c *client) worktrees(p api.WorktreesRead) (any, error) {
	return c.gitLater(func(ctx context.Context) (any, error) {
		t, err := c.trees(ctx, p.GitAt, p.Dir)
		if err != nil {
			return nil, err
		}
		all := make([]api.GitWorktree, len(t.list))
		for i, w := range t.list {
			all[i] = api.GitWorktree{
				Path: w.Path, Branch: w.Branch, Detached: w.Detached, Main: w.Main,
				Locked: w.Locked, LockedBy: clip(w.LockedBy, maxGitLine), Prunable: w.Prunable,
			}
			if o, ok := c.s.groupAt(w.Path); ok {
				all[i].Space, all[i].Group = o.space, o.group
			}
		}
		return api.GitWorktrees{Root: t.main(), Worktrees: fitting(all)}, nil
	})
}

func (c *client) worktreeSuggest(p api.WorktreeSuggest) (any, error) {
	return c.gitLater(func(ctx context.Context) (any, error) {
		t, err := c.trees(ctx, p.GitAt, "")
		if err != nil {
			return nil, err
		}
		branch := p.Branch
		if branch == "" {
			branch = newBranchSuggestion()
		}
		path, err := c.s.checkoutPath(t.main(), branch)
		if err != nil {
			return nil, err
		}
		return api.WorktreeSuggestion{Branch: branch, Path: path}, nil
	})
}

// newFolder is the folder a new worktree goes to. Nothing may be there, so nothing is ever written over.
func (c *client) newFolder(main string, p api.WorktreeCreate) (string, error) {
	path := p.Path
	if path == "" {
		var err error
		if path, err = c.s.checkoutPath(main, p.Branch); err != nil {
			return "", err
		}
	}
	if !validDir(path) {
		return "", invalid("the folder is not an absolute path")
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return "", invalid("the folder exists already")
	}
	return filepath.Clean(path), nil
}

// groupLabel is the label as a name of a group, "" for none.
func groupLabel(label string) (string, error) {
	name := cleanText(label, maxName)
	if label != "" && strings.TrimSpace(name) == "" {
		return "", invalid("the label is empty")
	}
	return name, nil
}

// newBranch fills in the branch of p and whether it is to be created, where p asks for that.
func newBranch(ctx context.Context, main string, p *api.WorktreeCreate) error {
	if !p.Reuse {
		return nil
	}
	if p.Branch == "" {
		p.Branch = newBranchSuggestion()
	}
	branches, err := git.Branches(ctx, githost.Local, githost.Path(main))
	if err != nil {
		return err
	}
	p.New = !slices.ContainsFunc(branches, func(b git.Branch) bool { return !b.Remote && b.Name == p.Branch })
	return nil
}

func (c *client) worktreeCreate(p api.WorktreeCreate) (any, error) {
	if p.Branch == "" && !p.Reuse {
		return nil, invalid("a branch is needed")
	}
	label, err := groupLabel(p.Label)
	if err != nil {
		return nil, err
	}
	return c.treeLater(p.GitAt, p.Dir, func(ctx context.Context, t repoTrees) (any, error) {
		return c.addTree(ctx, t, p, label)
	})
}

// addTree creates the worktree of p and opens it.
func (c *client) addTree(ctx context.Context, t repoTrees, p api.WorktreeCreate, label string) (any, error) {
	if err := newBranch(ctx, t.main(), &p); err != nil {
		return nil, err
	}
	path, err := c.newFolder(t.main(), p)
	if err != nil {
		return nil, err
	}
	added := git.AddWorktree(ctx, githost.Local, githost.Path(t.main()), githost.Path(path), p.Branch, p.Base, p.New)
	var refused *git.Error
	if added != nil && !errors.As(added, &refused) {
		return nil, added
	}
	list, err := githost.Worktrees(ctx, t.main())
	if err != nil {
		return nil, err
	}
	t.list = list
	w, missing := t.find(path)
	if added != nil {
		out := api.WorktreeOpened{Status: api.ActionFailed, Output: said(refused)}
		if missing == nil {
			// Such as a hook that failed after the checkout.
			out.Path, out.Branch, out.Hint = w.Path, w.Branch, "The worktree was created all the same, open it from the list."
		}
		return out, nil
	}
	if missing != nil {
		return nil, missing
	}
	return c.openTree(t, w, label, p.Focus), nil
}

func said(refused *git.Error) []string {
	return strings.Split(clip(strings.ToValidUTF8(refused.Text, "?"), maxOutput), "\n")
}

// onBranch returns the worktree that has branch checked out.
func (t repoTrees) onBranch(branch string) (git.Worktree, error) {
	var found []git.Worktree
	for _, w := range t.list {
		if !w.Bare && !w.Prunable && !w.Detached && w.Branch == branch {
			found = append(found, w)
		}
	}
	switch len(found) {
	case 0:
		return git.Worktree{}, fmt.Errorf("%w: no worktree has the branch", state.ErrNotFound)
	case 1:
		return found[0], nil
	}
	return git.Worktree{}, invalid("several worktrees have the branch, name the folder")
}

func (c *client) worktreeOpen(p api.WorktreeOpen) (any, error) {
	if (p.Path == "") == (p.Branch == "") {
		return nil, invalid("either a folder or a branch is needed")
	}
	label, err := groupLabel(p.Label)
	if err != nil {
		return nil, err
	}
	return c.treeLater(p.GitAt, p.Dir, func(_ context.Context, t repoTrees) (any, error) {
		find, name := t.find, p.Path
		if p.Path == "" {
			find, name = t.onBranch, p.Branch
		}
		w, err := find(name)
		if err != nil {
			return nil, err
		}
		if info, err := os.Stat(w.Path); w.Bare || w.Prunable || err != nil || !info.IsDir() {
			return nil, invalid("the folder of the worktree is gone")
		}
		return c.openTree(t, w, label, p.Focus), nil
	})
}

// openTree shows the group of the worktree, or makes one. The main worktree is shown as its space. A space is made
// where the repository has none. A failure is an answer: the worktree exists.
// A client that went into the background while git was at work keeps its view.
func (c *client) openTree(t repoTrees, w git.Worktree, label string, focus bool) api.WorktreeOpened {
	out := api.WorktreeOpened{Status: api.ActionDone, Path: w.Path, Branch: w.Branch}
	var err error
	if w.Main {
		err = c.showMain(t.main(), label, focus, &out)
	} else {
		err = c.showGroup(t, w, label, focus, &out)
	}
	if focus && errors.Is(err, errBackground) {
		if t.space == "" { // it may just have been made
			t.space = c.spaceIn(t.main())
		}
		return c.openTree(t, w, label, false)
	}
	if err != nil {
		return api.WorktreeOpened{
			Status: api.ActionFailed, Path: w.Path, Branch: w.Branch,
			Hint: "The worktree exists but could not be opened. Open it from the list.",
		}
	}
	return out
}

func (c *client) showGroup(t repoTrees, w git.Worktree, label string, focus bool, out *api.WorktreeOpened) (err error) {
	o, open := c.s.groupAt(w.Path)
	if open && label != "" {
		if _, err := c.change(func(s *state.Session) error { return s.RenameGroup(o.group, label) }); err != nil {
			return err
		}
	}
	if open && o.pane != "" {
		out.Space, out.Group, out.Tab, out.Pane, out.AlreadyOpen = o.space, o.group, o.tab, o.pane, true
		return c.focusPane(o.pane, focus)
	}
	space := t.space
	if open {
		space = o.space
	} else if space == "" {
		if space, err = c.addSpace(t.main(), ""); err != nil {
			return err
		}
	}
	out.Space, out.Group, out.Tab, out.Pane, err = c.addGroup(space, o.group, w, label, focus)
	return err
}

// showMain shows the space of the main worktree, or makes one.
func (c *client) showMain(main, label string, focus bool, out *api.WorktreeOpened) (err error) {
	space := c.spaceIn(main)
	out.AlreadyOpen = space != ""
	if space == "" {
		if space, err = c.addSpace(main, label); err != nil {
			return err
		}
	} else if label != "" {
		if _, err := c.change(func(s *state.Session) error { return s.RenameSpace(space, label) }); err != nil {
			return err
		}
	}
	var key state.ID
	c.s.mu.Lock()
	sp, err := c.s.session.FindSpace(space)
	if err == nil {
		tab := sp.HomeTab()
		out.Space, out.Tab, out.Pane, key = space, tab.ID, tab.Pane.ID, tab.Key()
	}
	c.s.mu.Unlock()
	if err != nil {
		return err
	}
	return c.focusPane(key, focus)
}

// focusPane shows the pane, or a tab without one by its Key, to the caller if focus asks for it.
func (c *client) focusPane(pane state.ID, focus bool) error {
	if !focus {
		return nil
	}
	_, err := c.change(func(s *state.Session) error {
		viewer, err := c.viewer()
		if err != nil {
			return err
		}
		return s.FocusPane(viewer, pane)
	})
	return err
}

// addSpace makes a space in dir.
func (c *client) addSpace(dir, name string) (state.ID, error) {
	l := launch{Launch: api.Launch{Dir: dir}, inheritedDir: true}
	title := startName(dir)
	res, err := c.create(l, false, func(s *state.Session) (*state.Tab, error) {
		newSpace, name := s.NewSpace, name
		if name == "" {
			newSpace, name = s.NewAutoSpace, title
		}
		sp, err := s.FindSpace(newSpace(name, ""))
		if err != nil {
			return nil, err
		}
		return sp.Tabs[0], nil
	})
	if err != nil {
		return "", err
	}
	return res.(api.Created).Space, nil
}

// addGroup makes a tab in the folder of the worktree, in group, or in a new one if that is empty.
func (c *client) addGroup(space, group state.ID, w git.Worktree, name string,
	focus bool) (sp, gr, tab, pane state.ID, err error) {
	if name == "" {
		name = w.Branch
	}
	if name == "" {
		name = filepath.Base(w.Path)
	}
	if name = cleanText(name, maxName); strings.TrimSpace(name) == "" {
		name = worktreePrefix
	}
	l := launch{Launch: api.Launch{Dir: w.Path}, inheritedDir: true}
	res, err := c.create(l, focus, func(s *state.Session) (*state.Tab, error) {
		if group == "" {
			id, err := s.AddGroup(space, name, w.Path, w.Branch)
			if err != nil {
				return nil, err
			}
			group = id
		}
		id, err := s.NewTab(space, "", group)
		if err != nil {
			return nil, err
		}
		_, t, err := s.FindTab(id)
		if err != nil {
			return nil, err
		}
		return t, nil
	})
	if err != nil {
		return "", "", "", "", err
	}
	made := res.(api.Created)
	return made.Space, group, made.Tab, made.Pane, nil
}

// closeGroup removes the group and its tabs. Where the space has no other tab, it gets one in home first, so the
// space of the repository does not end with its worktree.
func (c *client) closeGroup(id state.ID, home string) error {
	l := launch{inheritedDir: true}
	if validDir(home) {
		l.Dir = home
	}
	return c.s.update(l, func() error {
		sp, g, err := c.s.session.FindPlace(id)
		if err != nil || g == nil {
			return fmt.Errorf("%w: group %q", state.ErrNotFound, truncate(string(id), 64))
		}
		if !slices.ContainsFunc(sp.Tabs, func(t *state.Tab) bool { return t.Group != id }) {
			if _, err := c.s.session.NewTab(sp.ID, "", ""); err != nil {
				return err
			}
		}
		return c.s.session.RemoveGroup(sp.ID, id)
	})
}

func (c *client) groupClose(p api.Target) (any, error) {
	return c.gitLater(func(ctx context.Context) (any, error) {
		home := ""
		// Without git or the folder the new tab, if one is needed, starts where the server does.
		if dir := c.groupDir(p.ID, ""); dir != "" {
			if list, err := githost.Worktrees(ctx, dir); err == nil && len(list) > 0 {
				home = list[0].Path
			}
		}
		return nil, c.closeGroup(p.ID, home)
	})
}
