package server

import (
	"cmp"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() { methods[api.MethodTabOpen] = handle((*client).tabOpen) }

// tabOpen finds the tab of the kind, or makes one for the folder.
func (c *client) tabOpen(p api.TabOpen) (any, error) {
	if p.Kind == state.KindTerminal {
		return nil, invalid("a kind is needed")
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
	dir, err := c.newTabDir(p)
	if err != nil {
		return nil, err
	}
	var out api.TabOpened
	if _, err := c.change(func(s *state.Session) (err error) {
		out, err = c.openTab(s, p, dir)
		return err
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// newTabDir is the folder of the space or worktree group for a new tab, "" if the tab is open.
func (c *client) newTabDir(p api.TabOpen) (string, error) {
	c.s.mu.Lock()
	sp, err := c.s.session.FindSpace(p.Space)
	open := err == nil && sp.Showing(p.Kind, p.Group) != nil
	c.s.mu.Unlock()
	if open || err != nil {
		return "", err
	}
	return c.fileRoot(api.FilesAt{Space: cmp.Or(p.Group, p.Space)})
}

func (c *client) openTab(s *state.Session, p api.TabOpen, dir string) (out api.TabOpened, err error) {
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
	t := sp.Showing(p.Kind, p.Group)
	if out.AlreadyOpen = t != nil; t == nil {
		id, err := s.NewTabOf(p.Kind, dir, sp.ID, p.Stack, "", p.Group)
		if err != nil {
			return out, err
		}
		if _, t, err = s.FindTab(id); err != nil {
			return out, err
		}
	}
	out.Space, out.Stack, out.Tab = sp.ID, t.Stack, t.ID
	if p.Focus {
		return out, s.SelectTab(viewer, t.ID)
	}
	return out, nil
}

// folder is that of a tab: where its program is, or without a terminal the one it shows.
type folder struct {
	p   *pane
	dir string
}

// folderOf is called with s.mu held, read on it without.
func (s *Server) folderOf(t *state.Tab) folder { return folder{s.panes[t.Pane.ID], t.Dir} }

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
			if t.Kind != state.KindTerminal {
				out = append(out, api.Pane{ID: t.Key(), Status: api.StatusFailed, Dir: t.Dir,
					Error: "this tab shows " + string(t.Kind) + ", which needs a newer version of qcrew here"})
			}
		}
	}
	return out
}
