package client

import (
	"cmp"
	"encoding/json"
	"maps"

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

// Stack returns the active stack, empty if there is none.
func (c *Client) Stack() state.ID {
	if _, t := c.Tab(); t != nil {
		return t.Stack
	}
	return ""
}

// ActiveTab returns the active tab of a stack of the space in view, whether or
// not it is in sight. It is empty for any other stack.
func (c *Client) ActiveTab(stack state.ID) state.ID {
	for _, id := range append([]state.ID{c.view.Tab}, c.view.Active...) {
		if _, t, err := c.session.FindTab(id); err == nil && t.Stack == stack {
			return id
		}
	}
	return ""
}

// Shown lists the tabs the client has in sight, by the order of their stacks. The
// screens of other tabs are out of date.
func (c *Client) Shown() []state.ID {
	if len(c.view.Shown) == 0 && c.view.Tab != "" { // from a server without stacks
		return []state.ID{c.view.Tab}
	}
	return c.view.Shown
}

// Framing is how the pane of every tab is framed.
func (c *Client) Framing() state.Framing { return c.framing }

// Focused returns the focused pane, empty if there is none, as in a tab without a
// terminal. That of a mirror is in another space, see Home.
func (c *Client) Focused() state.ID { return c.view.Pane }

// Terminal returns the focused pane, or in a tab without a terminal the one used
// last in the space, empty if it has none.
func (c *Client) Terminal() state.ID { return cmp.Or(c.view.Pane, c.view.Terminal) }

// Pane returns what the server knows about a pane. Its texts come from
// programs and are untrusted.
func (c *Client) Pane(id state.ID) api.Pane { return c.panes[id] }

// AgentStatus returns the most urgent status of the agents in a space or tab,
// empty without any. A mirror has that of its pane, which counts only for the space of that.
func (c *Client) AgentStatus(id state.ID) string {
	if _, t, err := c.session.FindTab(id); err == nil && t.Kind == state.KindMirror {
		return c.panes[t.Of].AgentStatus
	}
	if pane := c.splits[id]; pane != "" {
		return c.panes[pane].AgentStatus
	}
	return c.agents[id]
}

// Git returns how the repository of a space stands. ok is false without one.
// The names are untrusted.
func (c *Client) Git(space state.ID) (info api.Git, ok bool) {
	info, ok = c.git[space]
	return info, ok
}

// Folder returns the sums of a space whose directory is in no repository but
// holds some. ok is false for any other.
func (c *Client) Folder(space state.ID) (sum api.GitFolder, ok bool) {
	sum, ok = c.folders[space]
	return sum, ok
}

// PaneGit returns how the directory of the focused pane stands. ok is false
// until the server has told. Its Pane says whom it is about, which may lag
// behind Focused. The names are untrusted.
func (c *Client) PaneGit() (at api.PaneGit, ok bool) {
	if c.paneGit == nil {
		return api.PaneGit{}, false
	}
	return *c.paneGit, true
}

// ListDirs asks for the folders in a folder of the server's machine, empty for
// the home folder. A later Sync calls done with the answer.
func (c *Client) ListDirs(path string, done func(api.Dirs, error)) {
	c.Call(api.MethodDirList, api.DirList{Path: path}, func(res json.RawMessage, err error) {
		var dirs api.Dirs
		if err == nil {
			err = json.Unmarshal(res, &dirs)
		}
		done(dirs, err)
	})
}

func (c *Client) setAgents(id state.ID, status string) {
	if status == "" {
		delete(c.agents, id)
	} else if id != "" {
		c.agents[id] = status
	}
}

func (c *Client) setGit(space state.ID, info *api.Git, folder *api.GitFolder) {
	delete(c.git, space)
	delete(c.folders, space)
	if info != nil {
		c.git[space] = *info
	}
	if folder != nil {
		c.folders[space] = *folder
	}
}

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

// WindowTitle returns the title a script set for the window of the terminal,
// empty without one. It is untrusted.
func (c *Client) WindowTitle() string { return c.windowTitle }

// Copied returns the text a program put on the clipboard since the last call,
// and its pane. Of several only the last counts.
func (c *Client) Copied() (text string, pane state.ID, ok bool) {
	text, pane = c.copied, c.copiedBy
	c.copied, c.copiedBy = "", ""
	return text, pane, text != ""
}

// Rang reports whether a program rang the bell since the last call.
func (c *Client) Rang() bool {
	rang := c.rang
	c.rang = false
	return rang
}

// Cleared returns the panes that were cleared since the last call.
func (c *Client) Cleared() []state.ID {
	ids := c.cleared
	c.cleared = nil
	return ids
}

// LeftBehind reports whether a closed pane has left processes behind since the
// last call, which nobody was asked about.
func (c *Client) LeftBehind() bool {
	behind := c.behind
	c.behind = false
	return behind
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
	c.session.Spaces, c.notice, c.windowTitle, c.framing = st.Spaces, st.Notice, st.WindowTitle, st.Framing
	c.noteSplits()
	c.view = api.View{}
	if st.View != nil {
		c.view = c.place(*st.View)
	}
	// A server without stacks gives the tab in view the size of the space.
	c.session.Recent, c.session.NextID = []state.ID{c.view.Pane}, 0
	c.session.AddStacks()
	c.agents, c.git = map[state.ID]string{}, map[state.ID]api.Git{}
	maps.Copy(c.agents, st.AgentStatus)
	maps.Copy(c.git, st.Git)
	c.folders, c.paneGit = map[state.ID]api.GitFolder{}, st.PaneGit
	maps.Copy(c.folders, st.Folders)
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

// takeAside takes an event that is not part of the event log, so its number
// says nothing.
func (c *Client) takeAside(m *proto.Message) {
	var e api.Event
	if m.Params == nil || json.Unmarshal(m.Params, &e) != nil {
		return
	}
	switch {
	case m.Method == api.EventPaneGit:
		c.paneGit = e.PaneGit
	case m.Method == api.EventLargeFiles:
		c.hearLarge(e)
	case m.Method == api.EventLargeTold:
		c.hearTold(e)
	case m.Method == api.EventCommandEnded:
		c.ended = append(c.ended, e)
	case m.Method == api.EventNotification:
		if e.Notification != nil {
			c.notices = append(c.notices, *e.Notification)
		}
	case e.Text != "":
		c.copied, c.copiedBy = e.Text, e.Pane
	}
}

func (c *Client) takeEvent(m *proto.Message) {
	c.lastEvent = max(c.lastEvent, m.Seq)
	switch m.Method {
	case api.EventClipboard, api.EventCommandEnded, api.EventPaneGit, api.EventLargeFiles, api.EventLargeTold, api.EventNotification:
		c.takeAside(m)
		return
	case api.EventBell:
		c.rang = true
		return
	case api.EventHandover:
		c.handover = true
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
	case state.EvClientJoined, state.EvClientLeft, state.EvPaneExited, state.EvSpaceMetadata:
	case state.EvLeftovers:
		c.behind = true
	case state.EvPaneCleared:
		c.cleared = append(c.cleared, e.Pane)
	case state.EvPaneUpdated:
		if e.Info != nil {
			c.panes[e.Info.ID] = *e.Info
		}
		c.setAgents(e.Space, e.SpaceAgents)
		c.setAgents(e.Tab, e.TabAgents)
	case state.EvSpaceGit:
		c.setGit(e.Space, e.Git, e.Folder)
	case state.EvNotice:
		c.notice = e.Text
	case state.EvClientView, state.EvClientFocus:
		c.moveView(e, m.Seq)
	default:
		c.want = m.Seq
	}
}

// moveView follows the client's own view. What it does not know yet comes with
// the next state.
func (c *Client) moveView(e api.Event, seq uint64) {
	if e.Client != c.view.Client {
		return
	}
	v := api.View{Client: e.Client, Space: e.Space, Stack: e.Stack, Tab: e.Tab, Pane: e.Pane}
	if e.View != nil {
		v = *e.View
	}
	if !c.knows(v) {
		c.want = seq
		return
	}
	c.view = c.place(v)
}

// knows reports whether everything in a view is where the last state says.
func (c *Client) knows(v api.View) bool {
	if v.Pane != "" {
		if _, _, err := c.session.FindPane(v.Pane); err != nil {
			return false
		}
	}
	sp, _, err := c.session.FindTab(v.Tab)
	if err != nil {
		return false
	}
	stacks := sp.Stacks()
	for i, id := range v.Active {
		if _, t, err := c.session.FindTab(id); err != nil || i >= len(stacks) || t.Stack != stacks[i].ID {
			return false
		}
	}
	return len(v.Active) == 0 || len(v.Active) == len(stacks)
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
