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
	space      ID
	cols, rows int
	cell       Cell
	oneTab     bool      // see SetOneTab
	stack      map[ID]ID // space -> active stack
	active     map[ID]ID // stack -> active tab
	recent     []ID      // see Session.Recent
	behind     bool      // in the background, see Behind
	placed     bool      // has been in the foreground
}

// tab is the active one of the active stack of the space c looks at.
func (c *client) tab() ID { return c.active[c.stack[c.space]] }

// show takes c to a tab.
func (c *client) show(sp *Space, t *Tab) {
	c.space, c.stack[sp.ID], c.active[t.Stack] = sp.ID, t.Stack, t.ID
}

// ClientView is what a client currently looks at. Tab is the active one of the
// active stack, ShownTabs lists those of the other stacks too. Pane is that of
// Tab.Terminal, so for a mirror it is in another space.
type ClientView struct {
	ID         ClientID
	Space      ID
	Stack      ID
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
// a known one. The space it looks at takes that size.
func (s *Session) Attach(id ClientID, cols, rows int) error {
	if err := s.Join(id, cols, rows); err != nil {
		return err
	}
	if err := s.Front(id); err != nil {
		return err
	}
	s.act(s.clients[id])
	s.sizeHere(s.clients[id])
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
	s.clients[id] = &client{id: id, stack: map[ID]ID{}, active: map[ID]ID{}, behind: true,
		cols: max(cols, 1), rows: max(rows, 1)}
	s.normalize()
	s.emit(Event{Kind: EvClientJoined, Client: id})
	return nil
}

// Behind puts a client into the background: it keeps its place, but decides no
// size. Every space keeps the one it has until another client acts in it.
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
// first time it starts where the client that acted last was. The space takes its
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

// SetSize records a new screen size of a client. The space it looks at follows
// only if this client acted in it last or nobody did yet.
func (s *Session) SetSize(id ClientID, cols, rows int) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	c.cols, c.rows = max(cols, 1), max(rows, 1)
	if sp, err := s.FindSpace(c.space); err == nil && (sp.sizeOwner == id || sp.sizeOwner == "") {
		s.act(c)
	}
	return nil
}

// SetCell records the cell size of a client's terminal, which counts for a space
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

// SetOneTab records that a client shows one tab at a time, whatever the stacks. It
// is a part of its size: once that counts for a space, every tab there has all of it.
func (s *Session) SetOneTab(id ClientID, on bool) error {
	c, err := s.client(id)
	if err != nil || c.oneTab == on {
		return err
	}
	c.oneTab = on
	if err := s.SetSize(id, c.cols, c.rows); err != nil {
		return err
	}
	if !c.behind { // it has other tabs in sight, whether or not a size changed
		s.emitView(c, EvClientView)
		s.settlePlaces()
	}
	return nil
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
		sp.cell = Cell{}
		s.fit(sp, "")
	}
}

// Touch marks a client as the one acting in its space, for example when it
// types. The space takes that client's size, and the terminal of the tab it is at the
// room it has there.
func (s *Session) Touch(id ClientID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	s.touch(c)
	s.sizeHere(c)
	return nil
}

func (s *Session) touch(c *client) {
	s.lastActive = c.id
	s.remember(c)
	s.act(c)
}

func (s *Session) sizeHere(c *client) {
	if _, t, err := s.FindTab(c.tab()); err == nil {
		s.sizeAt(c, t)
	}
}

// act makes c the size owner of its space, unless it is in the background.
func (s *Session) act(c *client) {
	if c.behind {
		return
	}
	sp, err := s.FindSpace(c.space)
	if err != nil {
		return
	}
	sp.sizeOwner = c.id
	other := sp.OneTab != c.oneTab
	if other || sp.Cols != c.cols || sp.Rows != c.rows || sp.cell != c.cell {
		sp.Cols, sp.Rows, sp.cell, sp.OneTab = c.cols, c.rows, c.cell, c.oneTab
		if other {
			s.emit(Event{Kind: EvStacksChanged, Space: sp.ID, Client: c.id})
		}
		s.fit(sp, c.id)
		if other {
			s.settlePlaces() // other tabs are in sight
		}
	}
}

// SelectTab shows a tab to a client, which makes its stack the active one.
func (s *Session) SelectTab(id ClientID, tab ID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	sp, t, err := s.FindTab(tab)
	if err != nil {
		return err
	}
	c.show(sp, t)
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
	c.space = sp.ID
	s.view(c, EvClientView)
	return nil
}

// FocusPane shows the tab of a pane to a client, or one without a terminal, by its
// Key.
func (s *Session) FocusPane(id ClientID, pane ID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	sp, t, err := s.FindKey(pane)
	if err != nil {
		return err
	}
	c.show(sp, t)
	if t.Kind != KindTerminal {
		s.view(c, EvClientView)
		return nil
	}
	s.view(c, EvClientFocus)
	return nil
}

func (s *Session) view(c *client, kind string) {
	s.lastActive = c.id
	s.normalize()
	s.act(c)
	s.sizeHere(c)
	s.emitView(c, kind)
}

func (s *Session) emitView(c *client, kind string) {
	s.emit(Event{Kind: kind, Space: c.space, Stack: c.stack[c.space], Tab: c.tab(), Pane: s.focused(c), Client: c.id})
}

// key is that of the tab c is at, "" without one.
func (s *Session) key(c *client) ID {
	if _, t, err := s.FindTab(c.tab()); err == nil {
		return t.Key()
	}
	return ""
}

// focused is the pane whose terminal the tab c is at shows, "" without one.
func (s *Session) focused(c *client) ID {
	if _, t, err := s.FindTab(c.tab()); err == nil {
		return t.Terminal()
	}
	return ""
}

// View returns what a client looks at. Pane is that of its tab.
func (s *Session) View(id ClientID) (ClientView, error) {
	c, err := s.client(id)
	if err != nil {
		return ClientView{}, err
	}
	return ClientView{ID: id, Space: c.space, Stack: c.stack[c.space], Tab: c.tab(), Pane: s.focused(c),
		Cols: c.cols, Rows: c.rows}, nil
}

// ActiveStack returns the stack a client has active in a space, "" without the
// client.
func (s *Session) ActiveStack(id ClientID, space ID) ID {
	if c, ok := s.clients[id]; ok {
		return c.stack[space]
	}
	return ""
}

// ActiveTab returns the tab a client has active in a stack, "" without the
// client.
func (s *Session) ActiveTab(id ClientID, stack ID) ID {
	if c, ok := s.clients[id]; ok {
		return c.active[stack]
	}
	return ""
}
