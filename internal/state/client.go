package state

import "fmt"

type client struct {
	id         ClientID
	tab        ID
	cols, rows int
	focus      map[ID]ID // tab -> focused pane
	active     map[ID]ID // space -> last viewed tab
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

// Attach registers a client with its screen size, or updates the size of a
// known one. A new client looks at the first tab.
func (s *Session) Attach(id ClientID, cols, rows int) error {
	if id == "" {
		return fmt.Errorf("%w: empty client id", ErrInvalid)
	}
	if s.clients == nil {
		s.clients = map[ClientID]*client{}
	}
	c, ok := s.clients[id]
	if !ok {
		c = &client{id: id, focus: map[ID]ID{}, active: map[ID]ID{}}
		s.clients[id] = c
	}
	c.cols, c.rows = max(cols, 1), max(rows, 1)
	s.normalize()
	if !ok {
		s.emit(Event{Kind: EvClientJoined, Client: id})
	}
	s.act(c)
	return nil
}

// Detach removes a client.
func (s *Session) Detach(id ClientID) error {
	if _, err := s.client(id); err != nil {
		return err
	}
	delete(s.clients, id)
	s.normalize()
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

// Touch marks a client as the one acting on its tab, for example when it
// types. The tab takes that client's size.
func (s *Session) Touch(id ClientID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	s.act(c)
	return nil
}

// act makes c the size owner of its tab.
func (s *Session) act(c *client) {
	sp, t, err := s.FindTab(c.tab)
	if err != nil {
		return
	}
	t.sizeOwner = c.id
	if t.Cols != c.cols || t.Rows != c.rows {
		t.Cols, t.Rows = c.cols, c.rows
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
	tab := sp.Tabs[0].ID
	if last, ok := c.active[space]; ok {
		if _, _, err := s.FindTab(last); err == nil {
			tab = last
		}
	}
	return s.SelectTab(id, tab)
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
