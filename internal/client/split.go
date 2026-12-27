package client

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// An older server can have several panes in a tab. While its state is read, each of
// them gets a tab here, see state.SplitFrom. What it is asked about those tabs is
// about their panes instead, and the view is at the tab of the pane with the focus.

// noteSplits finds the tabs that are only a part of one of the server.
func (c *Client) noteSplits() {
	c.splits = map[state.ID]state.ID{}
	for _, sp := range c.session.Spaces {
		for _, t := range sp.Tabs {
			if whole, made := state.SplitFrom(t.ID); made {
				c.splits[t.ID] = t.Pane.ID
				if _, first, err := c.session.FindTab(whole); err == nil {
					c.splits[whole] = first.Pane.ID
				}
			}
		}
	}
}

// paneMethods are those for the pane of a tab in place of the tab.
var paneMethods = map[string]string{
	api.MethodTabSelect: api.MethodPaneFocus, api.MethodTabClose: api.MethodPaneClose, api.MethodCloseCheck: api.MethodCloseCheck,
}

// forServer is a request as the server understands it.
func (c *Client) forServer(method string, params any) (string, any) {
	if at, ok := params.(api.Target); ok && paneMethods[method] != "" && c.splits[at.ID] != "" {
		return paneMethods[method], api.Target{ID: c.splits[at.ID]}
	}
	return method, params
}

// place is a view of the server with the tab of its pane. The other tabs of the view
// keep the first part.
func (c *Client) place(v api.View) api.View {
	_, t, err := c.session.FindPane(v.Pane)
	if err != nil || c.splits[t.ID] == "" {
		return v
	}
	for _, list := range [][]state.ID{v.Shown, v.Active} {
		for i := range list {
			if list[i] == v.Tab {
				list[i] = t.ID
			}
		}
	}
	v.Tab = t.ID
	return v
}
