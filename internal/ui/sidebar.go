// The sidebar follows herdr (src/client/shell/sidebar.rs, agent_sidebar.rs,
// scroll.rs and src/ui/sidebar.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"cmp"
	"image/color"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	sideDefault = config.DefaultSidebarWidth
	sideLeast   = config.DefaultSidebarMinWidth
	sideMost    = config.DefaultSidebarMaxWidth
	sideStrip   = 5 // while hidden

	// narrowWidth is the widest terminal without a sidebar, also in the wide
	// view of a client with a lower limit for the narrow one.
	narrowWidth = 64

	splitDefault = 0.5
	splitLeast   = 0.1
	splitMost    = 0.9

	newSpaceLabel = "New space"
	menuLabel     = "Menu"
	newMenuLabel  = "Menu ↑" // while there is a newer version
	hideLabel     = "« Hide sidebar"
	showLabel     = "» Sidebar" // in the tab row while nothing of the sidebar shows

	stripToggle = 3 // the rows of the button that brings the sidebar back
	// stackedLeast is the least height that holds both lists; a lower sidebar
	// has tabs.
	stackedLeast = 9
)

// agentLook is how a status shows. The zero value stands for an unknown one.
type agentLook struct {
	rank        int
	dot, symbol string // symbol is the one of status_indicators: symbols
	color       func(look.Theme) color.Color
}

var agentLooks = map[string]agentLook{
	api.AgentIdle:    {1, "○", "○", func(t look.Theme) color.Color { return t.Idle }},
	api.AgentWorking: {2, "●", "◐", func(t look.Theme) color.Color { return t.Working }},
	api.AgentDone:    {3, "●", "✓", func(t look.Theme) color.Color { return t.Done }},
	api.AgentBlocked: {4, "●", "×", func(t look.Theme) color.Color { return t.Blocked }},
}

// indicators is the status_indicators in effect. Like the colors of look it holds for the whole client.
var indicators = config.IndicatorDots

// AgentDot is the symbol and colour of an agent status, as the sidebar shows it.
func AgentDot(status string) (string, color.Color) {
	of := agentLooks[status]
	switch {
	case of.color == nil:
		return "·", look.Current().Frame.Fg
	case indicators == config.IndicatorSymbols:
		return of.symbol, of.color(look.Current())
	}
	return of.dot, of.color(look.Current())
}

// sideState is the sidebar of a running client.
type sideState struct {
	*Sidebar
	firstSpace, firstAgent int      // the first entries that show
	seenSpace, seenAgent   sideSeen // what was last scrolled into view

	dragged state.ID              // the space being moved
	slot    *dropSlot             // where it would go
	tabs    map[state.ID]state.ID // the tab last looked at in a space or group
	status  map[state.ID]string   // of agents, by pane
	changed map[state.ID]int      // when it last changed, as a count
	changes int
}

type sideSeen struct {
	id   state.ID
	room int
}

// dropSlot is a gap between spaces: before one, or at the end.
type dropSlot struct {
	before state.ID // the key of the space, "" for the end
	row    int
}

// sideWidth is the width of the sidebar in a terminal.
func sideWidth(width int, s *Sidebar) int {
	switch {
	case width <= max(narrowWidth, s.narrowLimit()):
		return 0
	case s.Hidden && s.gone():
		return 0
	case s.Hidden:
		return sideStrip
	}
	return min(s.width(), width-1)
}

// sideList is a list of which only some entries show, from first on.
type sideList struct {
	body    Rect
	heights []int
	first   int
	lines   []int // the entries with a line above them
}

func newSideList(body Rect, heights []int, first int) sideList {
	l := sideList{body: body, heights: heights, first: first}
	l.first = min(max(first, 0), l.last())
	return l
}

func (l sideList) height(i int) int { return min(l.heights[i], l.body.Height) }

// end returns the first entry below those that show.
func (l sideList) end() int {
	i := l.first
	for used := 0; i < len(l.heights) && l.body.Height > 0 && used+l.height(i) <= l.body.Height; i++ {
		used += l.height(i)
	}
	return i
}

// last is the first entry when the list is scrolled to its end.
func (l sideList) last() int {
	i := len(l.heights)
	for used := 0; i > 0 && l.body.Height > 0 && used+l.height(i-1) <= l.body.Height; i-- {
		used += l.height(i - 1)
	}
	return max(min(i, len(l.heights)-1), 0)
}

func (l *sideList) reveal(i int) {
	l.first = min(l.first, i)
	for i >= l.end() && l.first < l.last() {
		l.first++
	}
}

// scrolls reports that the list does not fit. It then has a scrollbar in its
// last column.
func (l sideList) scrolls() bool { return l.last() > 0 && l.body.Height > 0 }

func (l sideList) bar() (scrollbar, Rect) {
	rows, last := l.end()-l.first, l.last()
	r := Rect{l.body.X + l.body.Width - 1, l.body.Y, 1, l.body.Height}
	return makeScrollbar(last+rows, rows, last-l.first, r.Height), r
}

// each calls fn for the entries that show.
func (l sideList) each(fn func(i int, r Rect)) {
	r := l.body
	if l.scrolls() {
		r.Width--
	}
	for i := l.first; i < l.end(); i++ {
		r.Height = l.height(i)
		if l.cuts(i) {
			fn(i, Rect{r.X, r.Y + 1, r.Width, r.Height - 1})
		} else {
			fn(i, r)
		}
		r.Y += r.Height
	}
}

// sideEntry is a space, one of its worktree groups below it, the heading of a
// machine or of the pinned spaces, or the line of a machine without spaces.
type sideEntry struct {
	view   *machineView
	space  *state.Space // nil for a heading and an empty machine
	group  *state.Group // nil for the space itself
	last   bool         // of the groups that show
	status string
	pin    bool // below "Pinned", or its heading
	empty  bool // the line of a machine without spaces
	count  int  // the spaces a collapsed heading hides
}

func (e sideEntry) id() state.ID {
	switch {
	case e.group != nil:
		return e.group.ID
	case e.space != nil:
		return e.space.ID
	}
	return ""
}

// key is the id among those of all machines.
func (e sideEntry) key() state.ID { return scopedID(e.view.ID, e.id()) }

func (e sideEntry) groupID() state.ID {
	if e.group != nil {
		return e.group.ID
	}
	return ""
}

func (e sideEntry) pinned() bool { return e.space != nil && e.space.Pinned }

// tall reports that the entry has a second row.
func (e sideEntry) tall() bool {
	return e.space != nil && e.group == nil && (e.pin || hasGit(e.view.c, e.space.ID))
}

// flat reports that the sidebar shows no worktree groups. The narrow view has
// no sidebar and lists all of them.
func (m *Model) flat() bool { return m.side.Hidden && !m.narrow() }

func (m *Model) collapsed(sp *state.Space) bool { return m.collapsedOn(m.machine.now.ID, sp) }

func (m *Model) collapsedOn(machine string, sp *state.Space) bool {
	return !m.narrow() && slices.Contains(m.side.Collapsed, scopedID(machine, sp.ID))
}

// spaceRows lists the spaces of all machines with their groups. With other
// machines the pinned ones of all of them come first, then each machine below
// its heading.
func (m *Model) spaceRows() []sideEntry {
	if !m.grouped() {
		return m.spaceEntries()
	}
	views := m.views()
	var out []sideEntry
	if pinned := m.pinnedSpaces(views); len(pinned) > 0 {
		out = m.section(sideEntry{view: views[0], pin: true}, pinned)
	}
	for _, v := range views {
		out = append(out, m.section(sideEntry{view: v}, unpinned(v))...)
	}
	return out
}

// section is a heading and, unless it is collapsed, the spaces below it.
func (m *Model) section(head sideEntry, spaces []placedSpace) []sideEntry {
	if m.folded(head.foldKey()) {
		head.count = len(spaces)
		for _, p := range spaces {
			head.status = api.MoreUrgent(head.status, p.view.c.AgentStatus(p.space.ID))
		}
		return []sideEntry{head}
	}
	out := []sideEntry{head}
	for _, p := range spaces {
		out = append(out, m.entriesOf(p, head.pin)...)
	}
	if len(spaces) == 0 && head.view.State == machines.Connected {
		out = append(out, sideEntry{view: head.view, empty: true})
	}
	return out
}

// spaceEntries is spaceRows without the headings, but with the spaces of
// collapsed sections.
func (m *Model) spaceEntries() []sideEntry {
	var out []sideEntry
	for _, p := range m.listed() {
		out = append(out, m.entriesOf(p, p.space.Pinned && m.grouped())...)
	}
	return out
}

// entriesOf is a space and its groups. Of a collapsed space only the group the
// client looks at shows.
func (m *Model) entriesOf(p placedSpace, pin bool) []sideEntry {
	v, sp := p.view, p.space
	if m.flat() || len(sp.Groups) == 0 {
		return []sideEntry{{view: v, space: sp, pin: pin, status: v.c.AgentStatus(sp.ID)}}
	}
	_, tab := v.c.Tab()
	folded := m.collapsedOn(v.ID, sp)
	own := sideEntry{view: v, space: sp, pin: pin, status: groupStatus(v.c, sp, "")}
	if folded {
		own.status = v.c.AgentStatus(sp.ID)
	}
	out := []sideEntry{own}
	for _, g := range sp.Groups {
		if !folded || tab != nil && tab.Group == g.ID {
			out = append(out, sideEntry{view: v, space: sp, group: g, pin: pin, status: groupStatus(v.c, sp, g.ID)})
		}
	}
	out[len(out)-1].last = true
	return out
}

func groupStatus(c *client.Client, sp *state.Space, group state.ID) (status string) {
	for _, t := range sp.Tabs {
		if t.Group == group && t.Kind != state.KindMirror {
			status = api.MoreUrgent(status, c.AgentStatus(t.ID))
		}
	}
	return status
}

// currentEntry is the space or group the client looks at.
func (m *Model) currentEntry() state.ID {
	return m.entryOf(m.client.Tab())
}

// entryOf is the space or group a tab is in, "" without one.
func (m *Model) entryOf(sp *state.Space, tab *state.Tab) state.ID {
	switch {
	case tab == nil:
		return ""
	case tab.Group != "" && !m.flat():
		return tab.Group
	}
	return sp.ID
}

func (m *Model) spaceList(p sideParts) ([]sideEntry, sideList) {
	entries := m.spaceRows()
	heights := make([]int, len(entries))
	for i, e := range entries {
		heights[i] = 1
		switch {
		case p.strip && e.empty:
			heights[i] = 0
		case !p.strip && e.tall():
			heights[i] = 2
		}
	}
	return entries, newCutList(p.spaces, heights, m.side.firstSpace, spaceCuts(entries)...)
}

type agentEntry struct {
	view  *machineView
	space *state.Space
	tab   *state.Tab
	info  api.Pane
}

func (e agentEntry) key() state.ID { return scopedID(e.view.ID, e.info.ID) }

// agentEntries lists the agents of all machines by space, or the most urgent
// first and of those the one that changed last. Those of pinned spaces come
// first.
func (m *Model) agentEntries() []agentEntry {
	var out []agentEntry
	for _, p := range m.listed() {
		for _, t := range p.space.Tabs {
			if info := p.view.c.Pane(t.Pane.ID); info.Agent != "" {
				out = append(out, agentEntry{p.view, p.space, t, info})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b agentEntry) int {
		if !m.side.Urgent {
			return pinnedFirst(a.space, b.space)
		}
		return cmp.Or(pinnedFirst(a.space, b.space), agentLooks[b.info.AgentStatus].rank-agentLooks[a.info.AgentStatus].rank,
			m.side.changed[b.key()]-m.side.changed[a.key()])
	})
	return out
}

func (m *Model) agentList(p sideParts) ([]agentEntry, sideList) {
	entries := m.agentEntries()
	heights := make([]int, len(entries))
	for i := range heights {
		heights[i] = 2
		if p.strip {
			heights[i] = 1
		}
	}
	return entries, newCutList(p.agents, heights, m.side.firstAgent, agentCuts(entries)...)
}

func hasGit(c *client.Client, space state.ID) bool {
	_, repo := c.Git(space)
	_, folder := c.Folder(space)
	return repo || folder
}

// noteAgents remembers the order in which agents changed. The server does not
// tell, so it starts with this client. It takes in the pinned spaces as well.
func (m *Model) noteAgents() {
	m.notePinned()
	m.dropSizes()
	before := m.side.status
	m.side.status = map[state.ID]string{}
	for _, v := range m.views() {
		for _, sp := range v.c.Spaces() {
			for _, t := range sp.Tabs {
				m.noteAgent(before, scopedID(v.ID, t.Pane.ID), v.c.Pane(t.Pane.ID).AgentStatus)
			}
		}
	}
	for id := range m.side.changed {
		if _, ok := m.side.status[id]; !ok {
			delete(m.side.changed, id)
		}
	}
	if _, tab := m.client.Tab(); tab != nil {
		m.side.tabs[m.currentEntry()] = tab.ID
	}
}

func (m *Model) noteAgent(before map[state.ID]string, key state.ID, now string) {
	m.side.status[key] = now
	if old, ok := before[key]; ok && old != now {
		m.side.changes++
		m.side.changed[key] = m.side.changes
	}
}

// followSide scrolls to the current space and agent when they or the room for
// them have changed.
func (m *Model) followSide(l layout) {
	if l.side.Width == 0 {
		return
	}
	p := m.side.parts(l.side)
	follow := func(list sideList, i int, id state.ID, seen *sideSeen) int {
		if now := (sideSeen{id, list.body.Height}); i >= 0 && now != *seen {
			*seen = now
			list.reveal(i)
		}
		return list.first
	}
	spaces, list := m.spaceList(p)
	current := m.markedEntry()
	i := slices.IndexFunc(spaces, func(e sideEntry) bool { return m.marks(e, current) })
	m.side.firstSpace = follow(list, i, current, &m.side.seenSpace)

	agents, list := m.agentList(p)
	focused := m.foldID(m.client.Focused())
	i = slices.IndexFunc(agents, func(e agentEntry) bool { return e.key() == focused })
	m.side.firstAgent = follow(list, i, focused, &m.side.seenAgent)
}
