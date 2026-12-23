// The sidebar follows herdr (src/client/shell/sidebar.rs, agent_sidebar.rs,
// scroll.rs and src/ui/sidebar.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"cmp"
	"image/color"
	"math"
	"slices"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	sideDefault = 26
	sideLeast   = 18
	sideMost    = 36
	sideStrip   = 4 // while hidden

	// narrowWidth is the widest terminal without a sidebar, also in the wide
	// view of a client with a lower limit for the narrow one.
	narrowWidth = 64

	splitDefault = 0.5
	splitLeast   = 0.1
	splitMost    = 0.9

	newSpaceLabel = " + New "
	menuLabel     = " Menu "
	newMenuLabel  = " Menu ↑ " // while there is a newer version
)

// agentLook is how a status shows. The zero value stands for an unknown one.
type agentLook struct {
	rank  int
	dot   string
	color func(look.Theme) color.Color
}

var agentLooks = map[string]agentLook{
	api.AgentIdle:    {1, "○", func(t look.Theme) color.Color { return t.Idle }},
	api.AgentWorking: {2, "●", func(t look.Theme) color.Color { return t.Working }},
	api.AgentDone:    {3, "●", func(t look.Theme) color.Color { return t.Done }},
	api.AgentBlocked: {4, "●", func(t look.Theme) color.Color { return t.Blocked }},
}

// AgentDot is the symbol and colour of an agent status, as the sidebar shows it.
func AgentDot(status string) (string, color.Color) {
	of := agentLooks[status]
	if of.color == nil {
		return "·", look.Current().Frame.Fg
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
	before state.ID
	row    int
}

// sideWidth is the width of the sidebar in a terminal.
func sideWidth(width int, s *Sidebar) int {
	switch {
	case width <= max(narrowWidth, s.narrowLimit()):
		return 0
	case s.Hidden:
		return sideStrip
	}
	return s.width()
}

// sideParts is where the parts of the sidebar are. Its last column is the edge.
type sideParts struct {
	spacesHead, spaces, add Rect
	split                   Rect // the line between spaces and agents
	agentsHead, agents      Rect
	toggle, edge            Rect
	menu                    Rect // opens the global menu
	strip, splits           bool // splits: the line between them can move
}

func (s *Sidebar) parts(r Rect) sideParts {
	w := r.Width - 1
	at := func(y, height int) Rect { return Rect{r.X, r.Y + y, w, max(min(height, r.Height-y), 0)} }
	p := sideParts{edge: Rect{r.X + w, r.Y, 1, r.Height}, strip: s.Hidden}
	if s.Hidden {
		p.menu = at(r.Height-1, 1)
		p.toggle = p.menu
		p.menu.Width, p.toggle.X, p.toggle.Width = 1, p.toggle.X+1, max(w-1, 0)
		p.spaces = at(0, r.Height-1)
		if r.Height >= 7 {
			top := (r.Height + 1) / 2
			p.spaces, p.split, p.agents = at(0, top), at(top, 1), at(top+1, r.Height-top-2)
		}
		return p
	}
	top := (r.Height + 1) / 2
	if p.splits = r.Height >= 6; p.splits {
		top = int(math.Round(float64(r.Height) * s.split()))
		top = min(max(top, 3), r.Height-3)
	}
	p.spacesHead, p.spaces = at(0, 1), at(2, top-3)
	if top > 1 {
		p.add = at(top-1, 1)
		p.menu = p.add
		p.add.Width = min(len(newSpaceLabel), w)
		p.menu.Width = min(utf8.RuneCountInString(s.menuLabel()), w-p.add.Width)
		p.menu.X += w - p.menu.Width
	}
	p.split, p.agentsHead, p.agents = at(top, 1), at(top+1, 1), at(top+3, r.Height-top-3)
	p.toggle = at(r.Height-1, 1)
	p.toggle.X, p.toggle.Width = p.toggle.X+w-3, 3
	return p
}

func (s *Sidebar) menuLabel() string {
	if s.newVersion() != "" {
		return newMenuLabel
	}
	return menuLabel
}

// sideList is a list of which only some entries show, from first on.
type sideList struct {
	body    Rect
	heights []int
	first   int
	cut     int // the entry with a line above it, 0 without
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

// sideEntry is a space, or one of its worktree groups below it.
type sideEntry struct {
	space  *state.Space
	group  *state.Group // nil for the space itself
	last   bool         // of the groups that show
	status string
}

func (e sideEntry) id() state.ID {
	if e.group != nil {
		return e.group.ID
	}
	return e.space.ID
}

func (e sideEntry) groupID() state.ID {
	if e.group != nil {
		return e.group.ID
	}
	return ""
}

// flat reports that the sidebar shows no worktree groups. The narrow view has
// no sidebar and lists all of them.
func (m *Model) flat() bool { return m.side.Hidden && !m.narrow() }

func (m *Model) collapsed(sp *state.Space) bool {
	return !m.narrow() && slices.Contains(m.side.Collapsed, sp.ID)
}

// spaceEntries lists the spaces with their groups. Of a collapsed space only
// the group the client looks at shows.
func (m *Model) spaceEntries() []sideEntry {
	_, tab := m.client.Tab()
	var out []sideEntry
	for _, sp := range m.client.Spaces() {
		if m.flat() || len(sp.Groups) == 0 {
			out = append(out, sideEntry{space: sp, status: m.client.AgentStatus(sp.ID)})
			continue
		}
		own := sideEntry{space: sp, status: m.groupStatus(sp, "")}
		if m.collapsed(sp) {
			own.status = m.client.AgentStatus(sp.ID)
		}
		out = append(out, own)
		for _, g := range sp.Groups {
			if !m.collapsed(sp) || tab != nil && tab.Group == g.ID {
				out = append(out, sideEntry{space: sp, group: g, status: m.groupStatus(sp, g.ID)})
			}
		}
		out[len(out)-1].last = true
	}
	return out
}

func (m *Model) groupStatus(sp *state.Space, group state.ID) (status string) {
	for _, t := range sp.Tabs {
		if t.Group == group {
			status = api.MoreUrgent(status, m.client.AgentStatus(t.ID))
		}
	}
	return status
}

// currentEntry is the space or group the client looks at.
func (m *Model) currentEntry() state.ID {
	sp, tab := m.client.Tab()
	switch {
	case tab == nil:
		return ""
	case tab.Group != "" && !m.flat():
		return tab.Group
	}
	return sp.ID
}

func (m *Model) spaceList(p sideParts) ([]sideEntry, sideList) {
	entries := m.spaceEntries()
	heights := make([]int, len(entries))
	for i, e := range entries {
		heights[i] = 1
		if _, ok := m.client.Git(e.space.ID); ok && e.group == nil && !p.strip {
			heights[i] = 2
		}
	}
	cut := cutAt(len(entries), func(i int) bool { return entries[i].space.Pinned })
	return entries, newCutList(p.spaces, heights, m.side.firstSpace, cut)
}

type agentEntry struct {
	space *state.Space
	tab   *state.Tab
	info  api.Pane
}

// agentEntries lists the agents by space, or the most urgent first and of
// those the one that changed last. Those of pinned spaces come first.
func (m *Model) agentEntries() []agentEntry {
	var out []agentEntry
	for _, sp := range m.client.Spaces() {
		for _, t := range sp.Tabs {
			for _, id := range t.PaneIDs() {
				if info := m.client.Pane(id); info.Agent != "" {
					out = append(out, agentEntry{sp, t, info})
				}
			}
		}
	}
	if m.side.Urgent {
		slices.SortStableFunc(out, func(a, b agentEntry) int {
			return cmp.Or(pinnedFirst(a.space, b.space), agentLooks[b.info.AgentStatus].rank-agentLooks[a.info.AgentStatus].rank,
				m.side.changed[b.info.ID]-m.side.changed[a.info.ID])
		})
	}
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
	cut := cutAt(len(entries), func(i int) bool { return entries[i].space.Pinned })
	return entries, newCutList(p.agents, heights, m.side.firstAgent, cut)
}

// noteAgents remembers the order in which agents changed. The server does not
// tell, so it starts with this client.
func (m *Model) noteAgents() {
	before := m.side.status
	m.side.status = map[state.ID]string{}
	for _, sp := range m.client.Spaces() {
		for _, t := range sp.Tabs {
			for _, id := range t.PaneIDs() {
				now := m.client.Pane(id).AgentStatus
				m.side.status[id] = now
				if old, ok := before[id]; ok && old != now {
					m.side.changes++
					m.side.changed[id] = m.side.changes
				}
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
	current := m.currentEntry()
	i := slices.IndexFunc(spaces, func(e sideEntry) bool { return e.id() == current })
	m.side.firstSpace = follow(list, i, current, &m.side.seenSpace)

	agents, list := m.agentList(p)
	i = slices.IndexFunc(agents, func(e agentEntry) bool { return e.info.ID == m.client.Focused() })
	m.side.firstAgent = follow(list, i, m.client.Focused(), &m.side.seenAgent)
}
