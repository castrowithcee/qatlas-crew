package state

import "fmt"

// Cell is the size of a character cell in pixels, zero if unknown.
type Cell struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// maxCell is more than any font needs.
const maxCell = 512

type client struct {
	id         ClientID
	tab        ID
	cols, rows int
	cell       Cell
	focus      map[ID]ID // tab -> focused pane
	active     map[ID]ID // space -> last viewed tab
	recent     []ID      // panes, newest first
	behind     bool      // in the background, see Behind
	placed     bool      // has been in the foreground
	under      map[ID]ID // pane over its tab -> pane focused before it
}

// ClientView is what a client currently looks at.
type ClientView struct {
	ID         ClientID
	Space      ID
	Tab        ID
	Pane       ID
	Cols, Rows int
}

func (s *Session) client(id ClientID) (*client, error) {
	c, ok := s.clients[id]
	if !ok {
		return nil, fmt.Errorf("%w: client %q", ErrNotFound, id)
	}
	return c, nil
}

// Attach registers a client in the foreground with its screen size, or updates
// a known one. The tab it looks at takes that size.
func (s *Session) Attach(id ClientID, cols, rows int) error {
	if err := s.Join(id, cols, rows); err != nil {
		return err
	}
	if err := s.Front(id); err != nil {
		return err
	}
	s.act(s.clients[id])
	return nil
}

// Join registers a client in the background with its screen size, see Behind,
// or updates the size of a known one.
func (s *Session) Join(id ClientID, cols, rows int) error {
	if id == "" {
		return fmt.Errorf("%w: empty client id", ErrInvalid)
	}
	if s.clients == nil {
		s.clients = map[ClientID]*client{}
	}
	if _, ok := s.clients[id]; ok {
		return s.SetSize(id, cols, rows)
	}
	s.clients[id] = &client{id: id, focus: map[ID]ID{}, active: map[ID]ID{}, behind: true,
		cols: max(cols, 1), rows: max(rows, 1)}
	s.normalize()
	s.emit(Event{Kind: EvClientJoined, Client: id})
	return nil
}

// Behind puts a client into the background: it keeps its place, but decides no
// size. Every tab keeps the one it has until another client acts on it.
func (s *Session) Behind(id ClientID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	c.behind = true
	s.normalize()
	return nil
}

// Front brings a client to the foreground, to the place it had there last. The
// first time it starts where the client that acted last was. The tab takes its
// size only with Touch.
func (s *Session) Front(id ClientID) error {
	c, err := s.client(id)
	if err != nil || !c.behind {
		return err
	}
	if !c.placed {
		s.resume(c)
	}
	c.behind, c.placed = false, true
	s.lastActive = id
	s.normalize()
	return nil
}

// Detach removes a client.
func (s *Session) Detach(id ClientID) error {
	if _, err := s.client(id); err != nil {
		return err
	}
	delete(s.clients, id)
	s.normalize()
	if len(s.clients) == 0 {
		s.forgetCells()
	}
	s.emit(Event{Kind: EvClientLeft, Client: id})
	return nil
}

// SetSize records a new screen size of a client. The tab it looks at follows
// only if this client acted on it last or nobody did yet.
func (s *Session) SetSize(id ClientID, cols, rows int) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	c.cols, c.rows = max(cols, 1), max(rows, 1)
	if _, t, err := s.FindTab(c.tab); err == nil && (t.sizeOwner == id || t.sizeOwner == "") {
		s.act(c)
	}
	return nil
}

// SetCell records the cell size of a client's terminal, which counts for a tab
// as the size does. A client cannot be trusted with it: a size that is none
// means unknown, a huge one is cut down.
func (s *Session) SetCell(id ClientID, cell Cell) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	if cell.Width <= 0 || cell.Height <= 0 {
		cell = Cell{}
	}
	c.cell = Cell{Width: min(cell.Width, maxCell), Height: min(cell.Height, maxCell)}
	return s.SetSize(id, c.cols, c.rows)
}

// CellOf returns the cell size of a client's terminal, zero if unknown.
func (s *Session) CellOf(id ClientID) Cell {
	if c, ok := s.clients[id]; ok {
		return c.cell
	}
	return Cell{}
}

// forgetCells drops the cell sizes once no terminal is left that has them.
func (s *Session) forgetCells() {
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			if t.cell != (Cell{}) {
				t.cell = Cell{}
				s.emit(Event{Kind: EvTabResized, Space: sp.ID, Tab: t.ID})
			}
		}
	}
}

// Touch marks a client as the one acting on its tab, for example when it
// types. The tab takes that client's size.
func (s *Session) Touch(id ClientID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	s.lastActive = id
	s.remember(c)
	s.act(c)
	return nil
}

// act makes c the size owner of its tab, unless it is in the background.
func (s *Session) act(c *client) {
	if c.behind {
		return
	}
	sp, t, err := s.FindTab(c.tab)
	if err != nil {
		return
	}
	t.sizeOwner = c.id
	if t.Cols != c.cols || t.Rows != c.rows || t.cell != c.cell {
		t.Cols, t.Rows, t.cell = c.cols, c.rows, c.cell
		s.emit(Event{Kind: EvTabResized, Space: sp.ID, Tab: t.ID, Client: c.id})
	}
}

// SelectTab shows a tab to a client.
func (s *Session) SelectTab(id ClientID, tab ID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	sp, _, err := s.FindTab(tab)
	if err != nil {
		return err
	}
	c.tab = tab
	c.active[sp.ID] = tab
	s.view(c, EvClientView)
	return nil
}

// SelectSpace shows a space to a client, on the tab it viewed there last.
func (s *Session) SelectSpace(id ClientID, space ID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	sp, err := s.FindSpace(space)
	if err != nil {
		return err
	}
	return s.SelectTab(id, c.lastTab(sp))
}

// FocusPane focuses a pane for a client and shows its tab. A zoom moves to the
// focused pane.
func (s *Session) FocusPane(id ClientID, pane ID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	sp, t, err := s.FindPane(pane)
	if err != nil {
		return err
	}
	c.tab = t.ID
	c.active[sp.ID] = t.ID
	c.focus[t.ID] = pane
	if t.Zoomed != "" && t.Zoomed != pane {
		t.Zoomed = pane
		s.emit(Event{Kind: EvTabZoomed, Space: sp.ID, Tab: t.ID, Pane: pane})
	}
	s.view(c, EvClientFocus)
	return nil
}

func (s *Session) view(c *client, kind string) {
	s.lastActive = c.id
	s.normalize()
	s.act(c)
	sp, t, _ := s.FindTab(c.tab)
	s.emit(Event{Kind: kind, Space: sp.ID, Tab: t.ID, Pane: c.focus[t.ID], Client: c.id})
}

// View returns what a client looks at. Pane is its focused pane in that tab.
func (s *Session) View(id ClientID) (ClientView, error) {
	c, err := s.client(id)
	if err != nil {
		return ClientView{}, err
	}
	v := ClientView{ID: id, Tab: c.tab, Pane: c.focus[c.tab], Cols: c.cols, Rows: c.rows}
	if sp, _, err := s.FindTab(c.tab); err == nil {
		v.Space = sp.ID
	}
	return v, nil
}

// FocusedPane returns the pane a client has focused in a tab, whether or not
// it looks at that tab.
func (s *Session) FocusedPane(id ClientID, tab ID) (ID, error) {
	c, err := s.client(id)
	if err != nil {
		return "", err
	}
	p, ok := c.focus[tab]
	if !ok {
		return "", fmt.Errorf("%w: tab %q", ErrNotFound, tab)
	}
	return p, nil
}
