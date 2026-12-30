package server

import (
	"cmp"
	"path/filepath"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() { methods[api.MethodTabOpen] = handle((*client).tabOpen) }

// tabOpen finds the tab for the same, or makes one.
func (c *client) tabOpen(p api.TabOpen) (any, error) {
	if err := checkTabOpen(p); err != nil {
		return nil, err
	}
	if p.Stack != "" {
		var err error
		if p.Space, err = c.stackSpace(p.Stack, p.Space); err != nil {
			return nil, err
		}
	} else if p.Space == "" {
		p.Space = c.lastSpace()
	}
	// Outside of the change, because the system may take its time.
	shows, group, err := c.tabContent(p)
	if err != nil {
		return nil, err
	}
	p.Group = group
	var out api.TabOpened
	if _, err := c.change(func(s *state.Session) (err error) {
		out, err = c.openTab(s, p, shows)
		return err
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func checkTabOpen(p api.TabOpen) error {
	switch {
	case p.Kind == state.KindTerminal:
		return invalid("a kind is needed")
	case p.Kind != state.KindFile && (p.Path != "" || p.Dir != ""):
		return invalid("only a file has a path")
	case p.Of != "" && (p.Kind == state.KindFile || p.Group != ""):
		return invalid("a file or a worktree is not of a pane")
	case p.Of == "" && p.Kind == state.KindMirror:
		return invalid("the pane to mirror is needed")
	case p.Kind == state.KindFile:
		if err := checkTabPath(p.Path); err != nil {
			return err
		}
	}
	return checkTabPlace(p)
}

func checkTabPlace(p api.TabOpen) error {
	switch {
	case p.Index != nil && (*p.Index < 0 || p.Side != ""):
		return invalid("a tab has an index from 0 in its stack, or a stack of its own on a side")
	case p.Side == "" && p.Ratio != 0:
		return invalid("only a new stack has a ratio")
	case p.Side != "":
		if _, err := direction(p.Side); err != nil {
			return err
		}
	}
	return checkShare(p.Ratio)
}

// checkTabPath refuses what cannot be a file below a folder. It need not be there.
func checkTabPath(path string) error {
	if _, err := files.Check(path); err != nil || path == "" || len(path) > maxDir || !utf8.ValidString(path) {
		return invalid("the path of a file below the folder is needed")
	}
	return nil
}

// newTabDir is the folder of the space or worktree group for a new tab, or that of a file. It is "" if the tab of
// another kind is open.
func (c *client) newTabDir(p api.TabOpen) (string, error) {
	c.s.mu.Lock()
	sp, err := c.s.session.FindSpace(p.Space)
	open := err == nil && sp.Showing(p.Kind, p.Group) != nil
	c.s.mu.Unlock()
	if open || err != nil {
		return "", err
	}
	return c.fileRoot(api.FilesAt{Space: cmp.Or(p.Group, p.Space), Root: p.Dir})
}

// tabContent is what the tab shows, and its worktree group.
func (c *client) tabContent(p api.TabOpen) (shows state.Content, group state.ID, err error) {
	switch {
	case p.Kind == state.KindMirror:
		of, err := c.mirrored(p.Of)
		return state.Content{Kind: p.Kind, Of: of}, "", err
	case p.Of != "":
		return c.folderContent(p)
	}
	dir, err := c.newTabDir(p)
	return state.Content{Kind: p.Kind, Dir: dir, Path: p.Path}, p.Group, err
}

// mirrored is the pane that a mirror of a pane, tab or space shows. The session refuses what is none.
func (c *client) mirrored(of state.ID) (state.ID, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	s := c.s.session
	if _, t, err := s.FindTab(of); err == nil {
		return t.Key(), nil
	}
	if _, err := s.FindSpace(of); err != nil {
		return of, nil
	}
	viewer, _ := c.viewer() // "" without one
	if pane := s.LastPane(viewer, of); pane != "" {
		return pane, nil
	}
	return "", invalid("the space has no terminal")
}

// folderContent is for the folder of a pane or tab, which may be that of the space or of one of its worktrees after all.
func (c *client) folderContent(p api.TabOpen) (shows state.Content, group state.ID, err error) {
	type home struct {
		folder
		group state.ID
	}
	var homes []home
	c.s.mu.Lock()
	sp, err := c.s.session.FindSpace(p.Space)
	if err == nil {
		if t := sp.HomeTab(); t.Kind != state.KindMirror && !t.Away {
			homes = append(homes, home{folder: c.s.folderOf(t)})
		}
		for _, g := range sp.Groups {
			homes = append(homes, home{folder{dir: g.Path}, g.ID})
		}
	}
	_, t, found := c.s.session.FindTab(p.Of)
	if found != nil {
		_, t, found = c.s.session.FindKey(p.Of)
	}
	var from folder
	if err = cmp.Or(err, found); err == nil {
		from = c.s.folderOf(t)
	}
	c.s.mu.Unlock()
	if err != nil {
		return shows, "", err
	}
	shows = state.Content{Kind: p.Kind, Dir: from.read()}
	if !validDir(shows.Dir) {
		return shows, "", invalid("the folder of the pane is not known")
	}
	shows.Dir = filepath.Clean(shows.Dir)
	for _, h := range homes {
		if own := h.read(); validDir(own) && githost.SamePath(own, shows.Dir) {
			return shows, h.group, nil
		}
	}
	shows.Away = true
	return shows, "", nil
}

func (c *client) openTab(s *state.Session, p api.TabOpen, shows state.Content) (out api.TabOpened, err error) {
	var viewer state.ClientID
	if p.Focus {
		if viewer, err = c.viewer(); err != nil {
			return out, err
		}
	}
	sp, err := s.FindSpace(p.Space)
	if err != nil {
		return out, err
	}
	t := sp.ShowingSame(shows, p.Group)
	if out.AlreadyOpen = t != nil; t == nil {
		if t, err = newTabAt(s, sp, p, shows); err != nil {
			return out, err
		}
	}
	out.Space, out.Stack, out.Tab = sp.ID, t.Stack, t.ID
	if p.Focus {
		return out, s.SelectTab(viewer, t.ID)
	}
	return out, nil
}

// newTabAt makes the tab where p says. Nothing fails once it is made.
func newTabAt(s *state.Session, sp *state.Space, p api.TabOpen, shows state.Content) (*state.Tab, error) {
	id, err := s.NewTabOf(shows, sp.ID, p.Stack, "", p.Group)
	if err != nil {
		return nil, err
	}
	_, t, err := s.FindTab(id)
	switch {
	case err != nil:
		return nil, err
	case p.Side != "":
		return t, s.MoveTabBeside(id, t.Stack, directions[p.Side], p.Ratio)
	case p.Index != nil:
		return t, s.MoveTabTo(id, t.Stack, *p.Index)
	}
	return t, nil
}

// folder is that of a tab: where the program in the terminal it shows is, or without one that of its content.
type folder struct {
	p   *pane
	dir string
}

// folderOf is called with s.mu held, read on it without.
func (s *Server) folderOf(t *state.Tab) folder { return folder{s.panes[t.Terminal()], t.Dir} }

func (f folder) known() bool { return f.p != nil || f.dir != "" }

// read asks the system where the program is.
func (f folder) read() string {
	if f.p != nil {
		return f.p.directory()
	}
	return f.dir
}

// folderAt is that of the tab with the Key, unknown without one.
func (s *Server) folderAt(key state.ID) folder {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, t, err := s.session.FindKey(key); err == nil {
		return s.folderOf(t)
	}
	return folder{}
}

// needsPanes reports a client that takes every tab for a terminal, see proto.CapTabKinds.
func (c *client) needsPanes() bool { return !c.conn.Agreed().Has(proto.CapTabKinds) }

// standIns are panes for the tabs without a terminal, for a client on a screen that needs
// them. The caller holds s.mu.
func (s *Server) standIns(c *client) (out []api.Pane) {
	if !c.attached || !c.needsPanes() {
		return nil
	}
	for _, sp := range s.session.Spaces {
		for _, t := range sp.Tabs {
			if t.Kind == state.KindTerminal {
				continue
			}
			what := string(t.Kind)
			if t.Kind == state.KindMirror {
				what = "a terminal of another space"
			}
			out = append(out, api.Pane{ID: t.Key(), Status: api.StatusFailed, Dir: t.Dir,
				Error: "this tab shows " + what + ", which needs a newer version of qcrew here"})
		}
	}
	return out
}
