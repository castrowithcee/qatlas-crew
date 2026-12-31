// The switcher follows herdr (src/client/shell/mobile.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// switchHead is the tabs of the spaces and agents and the line below them.
const switchHead = 2

// switcher lists the spaces or agents, the tabs and the menu over the whole
// screen of the narrow view, above the button that closes it.
type switcher struct {
	first  int
	agents bool // the tab that showed
}

// switchItem is a line of the switcher, or the rows of an entry. Without run it
// is a heading or a line.
type switchItem struct {
	id     string
	spans  []span
	on     bool // the one that is current
	run    func(*Model)
	menu   func(m *Model, x, y int) // for a long press, nil if there is none
	fold   func(*Model)             // for a tap, which leaves the switcher open, nil if it has none
	height int                      // 1 if 0
	draw   func(c *canvas, r Rect)  // in place of spans, nil for one line of them
	rule   bool                     // a line goes on behind the text
}

func (m *Model) openSwitcher() { m.show(&switcher{}) }

func heading(text string) switchItem {
	return switchItem{spans: []span{{" " + text, look.Current().Head}}, rule: true}
}

// action is a line that does run.
func action(id, label string, run func(*Model)) switchItem {
	return switchItem{id: id, spans: []span{{"  " + label, uv.Style{}}}, run: run}
}

// switchItems lists the lines of the switcher.
func (m *Model) switchItems() []switchItem {
	var out []switchItem
	if m.side.Agents {
		out = m.agentItems()
	} else {
		out = m.spaceItems()
	}
	if sp, _ := m.client.Tab(); sp != nil {
		out = append(out, heading("tabs in "+clean(sp.Name, false)))
		out = append(out, m.tabEntries()...)
		out = append(out, action("newtab", "+ new tab", inSpace(actNewTab)),
			action("newagent", "+ new agent", inSpace(actNewAgent)))
	}
	out = append(out, heading("menu"))
	return append(out, m.menuItems()...)
}

// inSpace does an action about the space that shows, to which it goes back from the Files window.
func inSpace(action string) func(*Model) {
	return func(m *Model) {
		m.closeFiles()
		m.do(action)
	}
}

func (m *Model) spaceItems() []switchItem {
	var out []switchItem
	rows := m.spaceRows()
	cuts := spaceCuts(rows)
	for i, e := range rows {
		if slices.Contains(cuts, i) {
			out = append(out, cutItem())
		}
		switch {
		case e.empty:
			out = append(out, switchItem{spans: []span{{"  No spaces", look.Current().Quiet}}})
			continue
		case e.space == nil:
			out = append(out, m.hostItem(e))
			continue
		}
		out = append(out, m.spaceItem(e))
	}
	return out
}

// hostItem is the heading of a machine or of the pinned spaces.
func (m *Model) hostItem(e sideEntry) switchItem {
	key := e.foldKey()
	it := switchItem{
		id:   "pinned",
		draw: func(c *canvas, r Rect) { m.drawHost(c, r, e) },
		run:  func(m *Model) { m.fold(key) },
		fold: func(m *Model) { m.fold(key) },
	}
	if e.pin {
		return it
	}
	id := e.view.ID
	it.id = "host:" + id
	it.menu = func(m *Model, x, y int) { m.hostMenu(id, x, y) }
	if e.view.State == machines.LoginNeeded {
		it.run, it.fold = func(m *Model) { m.openHost(id) }, nil
	}
	return it
}

func (m *Model) agentItems() []switchItem {
	agents := m.agentEntries()
	if len(agents) == 0 {
		return []switchItem{{spans: []span{{"  no agents", look.Current().Quiet}}}}
	}
	var out []switchItem
	cuts := agentCuts(agents)
	for i, e := range agents {
		if slices.Contains(cuts, i) {
			out = append(out, cutItem())
		}
		machine, id, key := e.view.ID, e.info.ID, e.key()
		out = append(out, switchItem{
			id:     "agent:" + string(key),
			height: 2,
			draw:   func(c *canvas, r Rect) { m.drawAgent(c, r, e, key == m.foldID(m.client.Focused())) },
			run: func(m *Model) {
				m.openAgent(machine, id)
			},
			menu: func(m *Model, x, y int) {
				m.onMachine(machine, destination{pane: id}, func(m *Model) { m.agentMenu(id, x, y) })
			},
		})
	}
	return out
}

func (m *Model) spaceItem(e sideEntry) switchItem {
	machine, id, key := e.view.ID, e.id(), e.key()
	height := 1
	if e.tall() {
		height = 2
	}
	return switchItem{
		id:     "space:" + string(key),
		height: height,
		draw: func(c *canvas, r Rect) {
			current := key == m.markedEntry()
			m.drawSpace(c, r, e, current)
			if current {
				c.shade(r)
			}
		},
		run: func(m *Model) {
			m.openSpace(machine, id)
		},
		menu: func(m *Model, x, y int) {
			m.onMachine(machine, destination{space: id}, func(m *Model) { m.spaceMenu(id, x, y) })
		},
	}
}

func (m *Model) tabEntries() []switchItem {
	sp, current := m.client.Tab()
	if sp == nil {
		return nil
	}
	var out []switchItem
	for _, t := range sp.Tabs {
		id := t.ID
		out = append(out, switchItem{
			id:    "tab:" + string(id),
			spans: []span{{"  ", uv.Style{}}, dot(m.client.AgentStatus(id)), {" " + m.tabIcon(t) + m.tabLabel(sp, t), uv.Style{}}},
			on:    t == current,
			run: func(m *Model) {
				if _, t := m.tab(id); t != nil {
					m.selectTab(id)
				}
			},
			menu: func(m *Model, x, y int) { m.tabMenu(id, x, y) },
		})
	}
	return out
}

// menuItems are the areas, the actions that are always there and the submenus.
func (m *Model) menuItems() []switchItem {
	var out []switchItem
	for _, t := range m.areaTools() {
		out = append(out, action(t.ID, t.Label, func(m *Model) { m.openArea(state.Kind(t.target.action)) }))
	}
	files := action("do:"+actAllFiles, allFilesTitle, (*Model).openFiles)
	files.on = m.inFiles()
	out = append(out, files)
	if entries := m.promptEntries(m.client.Focused()); len(entries) > 0 && !m.inFiles() {
		out = append(out, action("prompt", entries[0].label, entries[0].run))
	}
	out = append(out, action("actions", "Actions", (*Model).showActions))
	out = append(out, action("do:settings", "Settings", func(m *Model) { m.do("settings") }),
		action("newspace", "+ new space", func(m *Model) { m.do(actNewSpace) }))
	for _, menu := range narrowMenus {
		if !slices.ContainsFunc(menu.actions, func(a narrowAction) bool { return a != narrowLine && m.offersNamed(a.action) }) {
			continue // all of it is about what the Files window hides
		}
		out = append(out, action("menu:"+menu.name, menu.name+"…", func(m *Model) { m.openSubmenu(menu) }))
	}
	if len(m.keymap().Commands) > 0 {
		out = append(out, action("menu:Commands", "Commands…", (*Model).openCommands))
	}
	for _, a := range narrowDirect {
		if a.action == actSession && m.side.Sessions == nil || !m.offersNamed(a.action) {
			continue
		}
		if a.action == "update" {
			out = append(out, m.updateItems()...)
			continue
		}
		out = append(out, action("do:"+a.action, a.label, func(m *Model) { m.do(a.action) }))
	}
	return out
}

// updateItems are the lines about versions, if this client knows of them.
func (m *Model) updateItems() []switchItem {
	label := m.side.updateLabel()
	if label == "" {
		return nil
	}
	update := func(m *Model) { m.do("update") }
	if m.side.newVersion() != "" {
		return []switchItem{action("do:update", "Update ↑", update)}
	}
	return []switchItem{action("do:update", label, update), action("news", whatsNew, (*Model).showOwnNews)}
}

// switchParts splits the screen into the tabs, the list and the button.
func (m *Model) switchParts() (tabs, body, button Rect) {
	button = buttonRect(Rect{0, 0, m.width, m.height})
	head := min(switchHead, button.Y)
	tabs = Rect{0, 0, m.width, min(head, 1)}
	body = Rect{0, head, m.width, button.Y - head}
	return tabs, body, button
}

func (s *switcher) list(m *Model) ([]switchItem, sideList) {
	if s.agents != m.side.Agents {
		s.agents, s.first = m.side.Agents, 0
	}
	items := m.switchItems()
	heights := make([]int, len(items))
	for i := range heights {
		heights[i] = max(items[i].height, 1)
	}
	_, body, _ := m.switchParts()
	l := newSideList(body, heights, s.first)
	s.first = l.first
	return items, l
}

// gone closes the switcher when the terminal gets wide.
func (s *switcher) gone(m *Model) bool { return !m.narrow() }

func (s *switcher) paste(*Model, string) {}

func (s *switcher) key(m *Model, k tea.Key) {
	switch k.Code {
	case tea.KeyEscape:
		m.closePopup()
	case tea.KeyUp, tea.KeyKpUp:
		s.scroll(m, -1)
	case tea.KeyDown, tea.KeyKpDown:
		s.scroll(m, 1)
	}
}

func (s *switcher) scroll(m *Model, by int) {
	s.first = max(s.first+by, 0) // list holds it back at the end
	m.relayout()
}

func (s *switcher) place(m *Model, add func(Surface, target)) {
	tabs, _, button := m.switchParts()
	add(Surface{ID: "switcher", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onPopup})
	add(Surface{ID: "switch", Rect: button}, target{kind: onOutside})
	spaces, agents := m.sideTabs(sideParts{tabs: tabs})
	if tabs.Height > 0 {
		add(Surface{ID: "spacestab", Rect: spaces}, target{kind: onSpacesTab})
		add(Surface{ID: "agentstab", Rect: agents}, target{kind: onAgentsTab})
	}
	items, l := s.list(m)
	l.each(func(i int, r Rect) {
		if items[i].run != nil {
			add(Surface{ID: "sw:" + items[i].id, Rect: r}, target{kind: onSwitchItem, row: i})
		}
	})
}

func (s *switcher) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		_, l := s.list(m)
		s.first = l.wheeled(g.Steps)
		m.relayout()
	case t.kind == onOutside && clicked(g):
		m.closePopup()
	case t.kind == onSwitchItem && (clicked(g) || asksForMenu(g)):
		s.choose(m, t, g)
	}
}

// choose closes the switcher and does what the line of t is for. Folding leaves
// it open.
func (s *switcher) choose(m *Model, t target, g Gesture) {
	items, _ := s.list(m)
	if t.row >= len(items) {
		return
	}
	it := items[t.row]
	if asksForMenu(g) && it.menu == nil {
		return
	}
	if it.fold != nil && !asksForMenu(g) {
		it.fold(m)
		return
	}
	m.closePopup()
	m.client.Ordered(func() {
		if asksForMenu(g) {
			it.menu(m, g.X, g.Y)
			return
		}
		it.run(m)
	})
}

func (s *switcher) draw(m *Model, c *canvas) *tea.Cursor {
	c.ClearArea(uv.Rect(0, 0, m.width, m.height))
	tabs, body, button := m.switchParts()
	m.drawSideHeads(c, sideParts{tabs: tabs})
	m.markIcons(c, tabs, look.IconNames()...)
	if body.Y > tabs.Height {
		c.rule(Rect{0, tabs.Height, m.width, 1}, look.Current().Quiet)
	}
	items, l := s.list(m)
	l.each(func(i int, r Rect) { m.drawSwitchItem(c, r, items[i]) })
	m.drawButton(c, button, closeLabel)
	return nil
}

func (m *Model) drawSwitchItem(c *canvas, r Rect, it switchItem) {
	if it.draw != nil {
		it.draw(c, r)
		return
	}
	spans := it.spans
	if it.rule {
		rest := max(r.Width-m.method.StringWidth(spans[0].text)-1, 0)
		spans = append(slices.Clone(spans), span{" " + strings.Repeat("─", rest), look.Current().Quiet})
	}
	if it.on {
		spans = m.selected(c, r, spans)
	}
	c.line(r.X, r.Y, r.Width, spans...)
	m.markIcons(c, r, look.IconNames()...)
}
