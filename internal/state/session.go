package state

import (
	"fmt"
	"strconv"
	"strings"
)

// Default tab size until a client reports one.
const (
	DefaultCols = 80
	DefaultRows = 24
)

// Session holds all spaces. Its exported fields are the persistent state.
// Clients and the event log are runtime only.
type Session struct {
	ID       ID       `json:"id"`
	Spaces   []*Space `json:"spaces"`
	NextID   uint64   `json:"next_id"`
	EventSeq uint64   `json:"event_seq"`
	// Recent is the panes the client that acted last has used, newest first.
	// A new client starts from it.
	Recent []ID `json:"recent,omitempty"`

	clients    map[ClientID]*client
	lastActive ClientID
	log        []Event
}

// Space is a named set of tabs. Host names the machine it runs on and is
// empty for the local one. Pinned spaces come before all others in the list.
type Space struct {
	ID   ID     `json:"id"`
	Name string `json:"name"`
	// AutoName says that nobody gave the name, so it follows the folder.
	AutoName bool     `json:"auto_name,omitempty"`
	Host     string   `json:"host,omitempty"`
	Tabs     []*Tab   `json:"tabs"`
	Groups   []*Group `json:"groups,omitempty"`
	Pinned   bool     `json:"pinned,omitempty"`
	// Root divides the space into stacks, the leaves of the tree. Each shows one
	// of its tabs, which are those of Tabs that name it, in the same order. Cols
	// and Rows are the size of the client that acted last in the space, and OneTab
	// says that it shows one tab at a time. Zoomed is set by ZoomStacks.
	Root   *Node `json:"root,omitempty"`
	Cols   int   `json:"cols"`
	Rows   int   `json:"rows"`
	OneTab bool  `json:"one_tab,omitempty"`
	Zoomed bool  `json:"zoomed,omitempty"`

	cell      Cell // of the size owner, zero if unknown
	sizeOwner ClientID
}

// Group collects the tabs of one worktree under a space.
type Group struct {
	ID     ID     `json:"id"`
	Name   string `json:"name"`
	Path   string `json:"path,omitempty"`
	Branch string `json:"branch,omitempty"`
}

// Tab holds one pane, the only leaf of Root. A Root with more of them and Zoomed
// come only from a server or a saved session of format 1. An empty Name stands for
// the position in the space. Cols and Rows are the size of the contents of its
// stack, whether it shows or not. Back is the tab it was opened from, see
// NewTabFrom. It may be gone.
type Tab struct {
	ID     ID     `json:"id"`
	Name   string `json:"name"`
	Group  ID     `json:"group,omitempty"`
	Stack  ID     `json:"stack,omitempty"`
	Back   ID     `json:"back,omitempty"`
	Root   *Node  `json:"root"`
	Zoomed ID     `json:"zoomed,omitempty"`
	Cols   int    `json:"cols"`
	Rows   int    `json:"rows"`

	cell Cell
}

// Cell returns the size in pixels of a cell of the tab, zero if unknown.
func (t *Tab) Cell() Cell { return t.cell }

// New returns an empty session.
func New() *Session {
	s := &Session{}
	s.ID = s.newID(prefixSession)
	return s
}

// PaneIDs lists the panes of the tab in tree order.
func (t *Tab) PaneIDs() []ID {
	var ids []ID
	for _, p := range t.Root.leaves() {
		ids = append(ids, p.ID)
	}
	return ids
}

func (t *Tab) hasPane(id ID) bool { return t.Pane(id) != nil }

// Pane returns a pane of the tab, nil if it has none with that ID.
func (t *Tab) Pane(id ID) *Pane {
	if l, _ := findLeaf(t.Root, nil, id); l != nil {
		return l.Pane
	}
	return nil
}

// Layout returns where each pane sits. A zoomed pane fills the tab alone.
func (t *Tab) Layout() []Tile {
	full := Rect{0, 0, t.Cols, t.Rows}
	if t.Zoomed != "" {
		return []Tile{{t.Zoomed, full}}
	}
	return t.Root.tiles(full, nil)
}

// Border is where two parts of a split meet. SetStackBorder moves one between stacks
// when given Stack and Side. Area is the room of the whole split, and Pos the first
// column or row of the second part.
type Border struct {
	Pane  ID
	Stack ID
	Side  Direction
	Area  Rect
	Pos   int
}

// Borders lists the borders that show in the tab, none while a pane is zoomed.
func (t *Tab) Borders() []Border {
	if t.Zoomed != "" {
		return nil
	}
	return t.Root.borders(Rect{0, 0, t.Cols, t.Rows}, nil)
}

// FindSpace returns the space with the given ID.
func (s *Session) FindSpace(id ID) (*Space, error) {
	for _, sp := range s.Spaces {
		if sp.ID == id {
			return sp, nil
		}
	}
	return nil, fmt.Errorf("%w: space %q", ErrNotFound, id)
}

// FindTab returns the tab with the given ID and its space.
func (s *Session) FindTab(id ID) (*Space, *Tab, error) {
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			if t.ID == id {
				return sp, t, nil
			}
		}
	}
	return nil, nil, fmt.Errorf("%w: tab %q", ErrNotFound, id)
}

// FindPane returns the tab holding the pane and that tab's space.
func (s *Session) FindPane(id ID) (*Space, *Tab, error) {
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			if t.hasPane(id) {
				return sp, t, nil
			}
		}
	}
	return nil, nil, fmt.Errorf("%w: pane %q", ErrNotFound, id)
}

// FindPlace returns the space id names, or the worktree group and the space it is under. The group is nil for a space.
func (s *Session) FindPlace(id ID) (*Space, *Group, error) {
	for _, sp := range s.Spaces {
		if sp.ID == id {
			return sp, nil, nil
		}
		for _, g := range sp.Groups {
			if g.ID == id {
				return sp, g, nil
			}
		}
	}
	return nil, nil, fmt.Errorf("%w: space %q", ErrNotFound, id)
}

// HomeTab is the tab that stands for the folder of the space: the first one outside every group, else the first one.
func (sp *Space) HomeTab() *Tab {
	for _, t := range sp.Tabs {
		if t.Group == "" {
			return t
		}
	}
	return sp.Tabs[0]
}

func checkName(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: empty name", ErrInvalid)
	}
	return nil
}

func defaultName(name string, n int) string {
	if name == "" {
		return strconv.Itoa(n)
	}
	return name
}
