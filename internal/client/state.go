package client

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Spaces lists the spaces of the session. The caller must not change them.
func (c *Client) Spaces() []*state.Space { return c.session.Spaces }

// Tab returns the tab the client looks at and its space, nil if there is none.
func (c *Client) Tab() (*state.Space, *state.Tab) {
	sp, t, _ := c.session.FindTab(c.view.Tab)
	return sp, t
}

// Focused returns the focused pane, empty if there is none.
func (c *Client) Focused() state.ID { return c.view.Pane }

// Pane returns what the server knows about a pane. Its texts come from
// programs and are untrusted.
func (c *Client) Pane(id state.ID) api.Pane { return c.panes[id] }

// Screen returns the last screen of a pane, nil if none has arrived.
func (c *Client) Screen(id state.ID) *proto.Screen {
	if s := c.screens[id]; s != nil {
		return s.Screen()
	}
	return nil
}

// Notice returns what the server says about trouble with the saved session,
// empty if there is none. It is untrusted.
func (c *Client) Notice() string { return c.notice }

// Copied returns the text a program put on the clipboard since the last call.
// Of several only the last counts.
func (c *Client) Copied() (string, bool) {
	text := c.copied
	c.copied = ""
	return text, text != ""
}

func (c *Client) setState(raw json.RawMessage) error {
	var st api.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return err
	}
	c.seq = st.Seq
	if c.lastEvent > st.Seq {
		c.want = c.lastEvent // the answer crossed an event
	}
	c.session.Spaces, c.notice = st.Spaces, st.Notice
	c.view = api.View{}
	if st.View != nil {
		c.view = *st.View
	}
	c.panes = make(map[state.ID]api.Pane, len(st.Panes))
	for _, p := range st.Panes {
		c.panes[p.ID] = p
	}
	for id := range c.screens {
		if _, ok := c.panes[id]; !ok {
			delete(c.screens, id)
		}
	}
	return nil
}

func (c *Client) takeEvent(m *proto.Message) {
	c.lastEvent = max(c.lastEvent, m.Seq)
	if m.Method == api.EventClipboard {
		var e api.Event // not part of the event log, so its number says nothing
		if m.Params != nil && json.Unmarshal(m.Params, &e) == nil && e.Text != "" {
			c.copied = e.Text
		}
		return
	}
	if m.Seq <= c.seq {
		return
	}
	var e api.Event
	if m.Params != nil && json.Unmarshal(m.Params, &e) != nil {
		return
	}
	switch m.Method {
	case state.EvClientJoined, state.EvClientLeft, state.EvPaneExited:
	case state.EvPaneUpdated:
		if e.Info != nil {
			c.panes[e.Info.ID] = *e.Info
		}
	case state.EvNotice:
		c.notice = e.Text
	case state.EvClientView, state.EvClientFocus:
		if e.Client != c.view.Client {
			return
		}
		if _, _, err := c.session.FindPane(e.Pane); err != nil {
			c.want = m.Seq
			return
		}
		c.view.Space, c.view.Tab, c.view.Pane = e.Space, e.Tab, e.Pane
	default:
		c.want = m.Seq
	}
}

func (c *Client) takeScreen(f *proto.Screen) {
	id := state.ID(f.Pane)
	s := c.screens[id]
	if s == nil {
		s = &screen{}
		c.screens[id] = s
	}
	if err := s.Apply(f); err == nil {
		s.resyncing = false
	} else if !s.resyncing {
		s.resyncing = true
		c.resync(id)
	}
}
