// The switcher follows herdr (src/client/shell/mobile.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	switchHead  = 2 // the title and a line below it
	closeSwitch = " × close "
)

// switcher lists the agents, spaces, tabs and the menu over the whole screen
// of the narrow view.
type switcher struct{ first int }

// switchItem is a line of the switcher. Without run it is a heading.
type switchItem struct {
	id    string
	spans []span
	on    bool // the one that is current
	run   func(*Model)
	menu  func(m *Model, x, y int) // for a long press, nil if there is none
}

func (m *Model) openSwitcher() { m.show(&switcher{}) }

func heading(text string) switchItem {
	return switchItem{spans: []span{{" " + text, look.Current().Head}}}
}

// action is a line that does run.
func action(id, label string, run func(*Model)) switchItem {
	return switchItem{id: id, spans: []span{{"  " + label, uv.Style{}}}, run: run}
}

// switchItems lists the lines of the switcher.
func (m *Model) switchItems() []switchItem {
	out := m.agentItems()
	out = append(out, heading("spaces"))
	entries := m.spaceEntries()
	cut := cutAt(len(entries), func(i int) bool { return entries[i].space.Pinned })
	for i, e := range entries {
		if i > 0 && i == cut {
			out = append(out, cutItem())
		}
		out = append(out, m.spaceItem(e))
	}
	out = append(out, action("newspace", "+ new space", func(m *Model) { m.do(actNewSpace) }), heading("tabs"))
	out = append(out, m.tabEntries()...)
	out = append(out, action("newtab", "+ new tab", func(m *Model) { m.do(actNewTab) }), heading("menu"))
	return append(out, m.menuItems()...)
}

func (m *Model) agentItems() []switchItem {
	agents := m.agentEntries()
	if len(agents) == 0 {
		return nil
	}
	out := []switchItem{heading("agents")}
	cut := cutAt(len(agents), func(i int) bool { return agents[i].space.Pinned })
	for i, e := range agents {
		if i > 0 && i == cut {
			out = append(out, cutItem())
		}
		id := e.info.ID
		place := e.space.Name
		if len(e.space.Tabs) > 1 {
			place += " · " + TabName(e.space, e.tab)
		}
		spans := []span{{"  ", uv.Style{}}, dot(e.info.AgentStatus),
			{" " + clean(place, false), uv.Style{}}, {"  " + clean(e.info.Agent, false), look.Current().Quiet}}
		out = append(out, switchItem{
			id:    "agent:" + string(id),
			spans: spans,
			on:    id == m.client.Focused(),
			run: func(m *Model) {
				m.toTerminal()
				m.focusPane(id)
			},
			menu: func(m *Model, x, y int) { m.agentMenu(id, x, y) },
		})
	}
	return out
}

func (m *Model) spaceItem(e sideEntry) switchItem {
	id := e.id()
	indent, name := "  ", e.space.Name
	if e.group != nil {
		indent, name = "  ├─ ", e.group.Name
		if e.last {
			indent = "  └─ "
		}
	}
	spans := []span{{indent, look.Current().Quiet}, dot(e.status), {" " + clean(name, false), uv.Style{}}}
	if e.group == nil && e.space.Pinned {
		spans = append(spans, span{" " + pinSign, look.Current().Quiet})
	}
	return switchItem{
		id:    "space:" + string(id),
		spans: spans,
		on:    id == m.currentEntry(),
		run: func(m *Model) {
			m.toTerminal()
			m.openEntry(id)
		},
		menu: func(m *Model, x, y int) { m.spaceMenu(id, x, y) },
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
			spans: []span{{"  ", uv.Style{}}, dot(m.client.AgentStatus(id)), {" " + m.tabLabel(sp, t), uv.Style{}}},
			on:    t == current,
			run: func(m *Model) {
				m.toTerminal()
				if _, t := m.tab(id); t != nil {
					m.selectTab(id)
				}
			},
			menu: func(m *Model, x, y int) { m.tabMenu(id, x, y) },
		})
	}
	return out
}

// menuItems are the areas, the submenus and the actions that are always there.
func (m *Model) menuItems() []switchItem {
	var out []switchItem
	if entries := m.promptEntries(m.client.Focused()); len(entries) > 0 {
		out = append(out, action("prompt", entries[0].label, entries[0].run))
	}
	for _, i := range m.available() {
		out = append(out, action("area:"+strconv.Itoa(i), clean(m.areas.list[i-1].Title(), false), func(m *Model) { m.openArea(i) }))
	}
	for _, menu := range narrowMenus {
		out = append(out, action("menu:"+menu.name, menu.name+"…", func(m *Model) { m.openSubmenu(menu) }))
	}
	if len(m.keymap().Commands) > 0 {
		out = append(out, action("menu:Commands", "Commands…", (*Model).openCommands))
	}
	for _, a := range narrowDirect {
		if a.action == "update" {
			if a.label = m.side.updateLabel(); a.label == "" {
				continue
			}
		}
		out = append(out, action("do:"+a.action, a.label, func(m *Model) { m.do(a.action) }))
	}
	return out
}

func (s *switcher) list(m *Model) ([]switchItem, sideList) {
	items := m.switchItems()
	heights := make([]int, len(items))
	for i := range heights {
		heights[i] = 1
	}
	body := Rect{0, switchHead, m.width, max(m.height-switchHead, 0)}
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

func closeArea(width int) Rect {
	w := min(len([]rune(closeSwitch)), width)
	return Rect{width - w, 0, w, 1}
}

func (s *switcher) place(m *Model, add func(Surface, target)) {
	add(Surface{ID: "switcher", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onPopup})
	add(Surface{ID: "switchclose", Rect: closeArea(m.width)}, target{kind: onOutside})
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
		s.scroll(m, g.Steps)
	case t.kind == onOutside && clicked(g):
		m.closePopup()
	case t.kind == onSwitchItem && (clicked(g) || asksForMenu(g)):
		s.choose(m, t.row, g)
	}
}

// choose closes the switcher and does what line i is for.
func (s *switcher) choose(m *Model, i int, g Gesture) {
	items, _ := s.list(m)
	if i >= len(items) {
		return
	}
	it := items[i]
	if asksForMenu(g) && it.menu == nil {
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
	c.line(0, 0, m.width, span{" switch", uv.Style{Attrs: uv.AttrBold}})
	at := closeArea(m.width)
	c.line(at.X, at.Y, at.Width, span{closeSwitch, look.Current().Button})
	c.rule(Rect{0, 1, m.width, 1}, look.Current().Quiet)
	items, l := s.list(m)
	l.each(func(i int, r Rect) {
		spans := items[i].spans
		if items[i].run == nil {
			rest := max(r.Width-m.method.StringWidth(spans[0].text)-1, 0)
			spans = append(slices.Clone(spans), span{" " + strings.Repeat("─", rest), look.Current().Quiet})
		}
		if items[i].on {
			spans = m.selected(c, r, spans)
		}
		c.line(r.X, r.Y, r.Width, spans...)
	})
	if bar, at := l.bar(); l.scrolls() {
		bar.draw(c, at.X, at.Y, false)
	}
	return nil
}
