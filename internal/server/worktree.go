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

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/git"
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
		if git.SamePath(w.Path, path) {
			return w, nil
		}
	}
	return git.Worktree{}, fmt.Errorf("%w: no such worktree of the repository", state.ErrNotFound)
}

// trees reads the worktrees of the repository at names. An empty Repo also means the one the folder lies in.
func (c *client) trees(ctx context.Context, at api.GitAt) (repoTrees, error) {
	var root string
	var err error
	if at.Repo != "" {
		root, err = c.repository(at)
	} else {
		var dir string
		if dir, err = c.fileRoot(api.FilesAt{Space: at.Space}); err == nil && repoRoot(dir) == "" {
			err = fmt.Errorf("%w: no repository in the folder of the space", state.ErrNotFound)
		} else if err == nil {
			root = repoRoot(dir)
		}
	}
	if err != nil {
		return repoTrees{}, err
	}
	list, err := git.Worktrees(ctx, root)
	if err != nil {
		return repoTrees{}, err
	}
	if len(list) == 0 {
		return repoTrees{}, fmt.Errorf("%w: git lists no worktree", state.ErrNotFound)
	}
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	sp, _, err := c.s.session.FindPlace(at.Space)
	if err != nil {
		return repoTrees{}, err
	}
	return repoTrees{space: sp.ID, list: list}, nil
}

// treeLater runs fn on the worktrees of the repository at names, alone among the actions on that repository.
func (c *client) treeLater(at api.GitAt, fn func(context.Context, repoTrees) (any, error)) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commitDeadline)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		t, err := c.trees(ctx, at)
		if err != nil {
			return nil, gitError(err)
		}
		unlock, err := c.s.lockRepo(ctx, t.main())
		if err != nil {
			return nil, err
		}
		defer unlock()
		// The list may have changed while this waited.
		if t, err = c.trees(ctx, at); err != nil {
			return nil, gitError(err)
		}
		out, err := fn(ctx, t)
		if err != nil {
			return nil, gitError(err)
		}
		return out, nil
	})
}

// openGroup is a worktree group of the session with its first pane, empty where it has no tab.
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
			if i := slices.IndexFunc(sp.Tabs, func(t *state.Tab) bool { return t.Group == g.ID }); i >= 0 {
				o.tab, o.pane = sp.Tabs[i].ID, sp.Tabs[i].PaneIDs()[0]
			}
			all = append(all, o)
		}
	}
	return all
}

// groupAt returns the group that has the worktree at path open.
func (s *Server) groupAt(path string) (openGroup, bool) {
	for _, o := range s.openGroups() {
		if git.SamePath(o.path, path) {
			return o, true
		}
	}
	return openGroup{}, false
}

func (c *client) worktrees(p api.GitAt) (any, error) {
	return c.gitLater(func(ctx context.Context) (any, error) {
		t, err := c.trees(ctx, p)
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
		t, err := c.trees(ctx, p.GitAt)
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

func (c *client) worktreeCreate(p api.WorktreeCreate) (any, error) {
	if p.Branch == "" {
		return nil, invalid("a branch is needed")
	}
	return c.treeLater(p.GitAt, func(ctx context.Context, t repoTrees) (any, error) {
		path, err := c.newFolder(t.main(), p)
		if err != nil {
			return nil, err
		}
		added := git.AddWorktree(ctx, t.main(), path, p.Branch, p.New)
		var refused *git.Error
		if added != nil && !errors.As(added, &refused) {
			return nil, added
		}
		list, err := git.Worktrees(ctx, t.main())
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
		return c.openTree(t.space, w, p.Focus), nil
	})
}

func said(refused *git.Error) []string {
	return strings.Split(clip(strings.ToValidUTF8(refused.Text, "?"), maxOutput), "\n")
}

func (c *client) worktreeOpen(p api.WorktreeOpen) (any, error) {
	return c.treeLater(p.GitAt, func(_ context.Context, t repoTrees) (any, error) {
		w, err := t.find(p.Path)
		if err != nil {
			return nil, err
		}
		if w.Main || w.Bare {
			return nil, invalid("the main worktree belongs to its space")
		}
		if info, err := os.Stat(w.Path); w.Prunable || err != nil || !info.IsDir() {
			return nil, invalid("the folder of the worktree is gone")
		}
		return c.openTree(t.space, w, p.Focus), nil
	})
}

// openTree shows the group of the worktree, or makes one under space. A failure is an answer: the worktree exists.
// A client that went into the background while git was at work keeps its view.
func (c *client) openTree(space state.ID, w git.Worktree, focus bool) api.WorktreeOpened {
	out := api.WorktreeOpened{Status: api.ActionDone, Path: w.Path, Branch: w.Branch}
	o, open := c.s.groupAt(w.Path)
	var err error
	if open && o.pane != "" {
		out.Space, out.Group, out.Tab, out.Pane = o.space, o.group, o.tab, o.pane
		if focus {
			_, err = c.change(func(s *state.Session) error {
				viewer, err := c.viewer()
				if err != nil {
					return err
				}
				return s.FocusPane(viewer, o.pane)
			})
		}
	} else {
		if open {
			space = o.space
		}
		out.Space, out.Group, out.Tab, out.Pane, err = c.addGroup(space, o.group, w, focus)
	}
	if focus && errors.Is(err, errBackground) { // refused before any change
		return c.openTree(space, w, false)
	}
	if err != nil {
		out = api.WorktreeOpened{
			Status: api.ActionFailed, Path: w.Path, Branch: w.Branch,
			Hint: "The worktree exists but could not be opened. Open it from the list.",
		}
	}
	return out
}

// addGroup makes a tab in the folder of the worktree, in group, or in a new one if that is empty.
func (c *client) addGroup(space, group state.ID, w git.Worktree, focus bool) (sp, gr, tab, pane state.ID, err error) {
	name := w.Branch
	if name == "" {
		name = filepath.Base(w.Path)
	}
	if name = cleanText(name, maxName); strings.TrimSpace(name) == "" {
		name = worktreePrefix
	}
	l := launch{Launch: api.Launch{Dir: w.Path}, inheritedDir: true}
	res, err := c.create(l, focus, func(s *state.Session) (*state.Tab, state.ID, error) {
		if group == "" {
			id, err := s.AddGroup(space, name, w.Path, w.Branch)
			if err != nil {
				return nil, "", err
			}
			group = id
		}
		id, err := s.NewTab(space, "", group)
		if err != nil {
			return nil, "", err
		}
		_, t, err := s.FindTab(id)
		if err != nil {
			return nil, "", err
		}
		return t, t.PaneIDs()[0], nil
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
			if list, err := git.Worktrees(ctx, dir); err == nil && len(list) > 0 {
				home = list[0].Path
			}
		}
		return nil, c.closeGroup(p.ID, home)
	})
}
