package state

import (
	"encoding/json"
	"fmt"
	"slices"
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
	// Recent is the tabs the client that acted last has used, by Tab.Key and
	// newest first. A new client starts from it.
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

// Tab holds one pane, or what its Kind says. An empty Name stands for the position in
// the space. Cols and Rows are the size of the contents of its stack, whether it shows or
// not. Back is the tab it was opened from, see NewTabFrom. It may be gone. Dir is unset
// for a terminal, whose folder is that of its program. Of is the pane of a mirror.
type Tab struct {
	ID    ID     `json:"id"`
	Kind  Kind   `json:"kind,omitempty"`
	Dir   string `json:"dir,omitempty"`
	Path  string `json:"path,omitempty"`
	Of    ID     `json:"of,omitempty"`
	Away  bool   `json:"away,omitempty"`
	Name  string `json:"name"`
	Group ID     `json:"group,omitempty"`
	Stack ID     `json:"stack,omitempty"`
	Back  ID     `json:"back,omitempty"`
	Pane  Pane   `json:"-"` // see TabJSON, zero without a terminal
	Cols  int    `json:"cols"`
	Rows  int    `json:"rows"`

	cell Cell
}

// Pane is what a tab shows. The terminal behind it lives elsewhere.
type Pane struct {
	ID   ID     `json:"id"`
	Name string `json:"name,omitempty"`
	// AgentName names the agent in the pane, see NameAgent.
	AgentName string `json:"agent_name,omitempty"`
	// Place is the mirror whose room decides the size of the terminal, unset for the
	// tab of the pane, see SizeTab.
	Place ID `json:"place,omitempty"`
}

// TabJSON is a Tab as clients and the saved session have it. A client from the time
// when tabs were divided finds its pane as the only leaf of the tree it knows. One that
// does not know Kind needs a pane in every tab: without a terminal it has the Key as ID.
type TabJSON struct {
	tabFields
	Root TabRoot `json:"root"`
}

type tabFields Tab

// TabRoot is the pane of a TabJSON.
type TabRoot struct {
	Pane Pane `json:"pane"`
}

// MarshalJSON writes a TabJSON. Space reads it.
func (t *Tab) MarshalJSON() ([]byte, error) {
	pane := t.Pane
	pane.ID = t.Key()
	return json.Marshal(TabJSON{tabFields(*t), TabRoot{pane}})
}

// Cell returns the size in pixels of a cell of the tab, zero if unknown.
func (t *Tab) Cell() Cell { return t.cell }

// New returns an empty session.
func New() *Session {
	s := &Session{}
	s.ID = s.newID(prefixSession)
	return s
}

// Border is where two parts of a split meet. SetStackBorder moves it when given Stack
// and Side. Area is the room of the whole split, and Pos the first column or row of the
// second part.
type Border struct {
	Stack ID
	Side  Direction
	Area  Rect
	Pos   int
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

// FindPane returns the tab holding the pane and that tab's space. The Key of a tab
// without a terminal is ErrInvalid.
func (s *Session) FindPane(id ID) (*Space, *Tab, error) {
	sp, t, err := s.FindKey(id)
	switch {
	case err != nil:
		return nil, nil, err
	case t.Kind != KindTerminal:
		return nil, nil, t.noTerminal()
	}
	return sp, t, nil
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

// HomeTab is the tab that stands for the folder of the space: the first one outside every group, else the first one. A
// terminal comes before the others outside the groups. A file and what is Away, whose folder may be another one, come
// after those, and a mirror last.
func (sp *Space) HomeTab() *Tab {
	rank := func(t *Tab) int {
		switch {
		case t.Kind == KindMirror:
			return 4
		case t.Group != "":
			return 3
		case t.Kind == KindFile || t.Away:
			return 2
		case t.Kind != KindTerminal:
			return 1
		}
		return 0
	}
	return slices.MinFunc(sp.Tabs, func(a, b *Tab) int { return rank(a) - rank(b) })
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
