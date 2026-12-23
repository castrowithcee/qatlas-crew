// The rows follow herdr (src/client/shell/sidebar.rs, agent_sidebar.rs and
// src/ui/sidebar.rs), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"fmt"
	"strconv"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// span is a piece of a line in one style.
type span struct {
	text  string
	style uv.Style
}

// line writes spans one after the other, all of them in at most w columns.
func (c *canvas) line(x, y, w int, spans ...span) {
	for _, s := range spans {
		if w <= 0 {
			return
		}
		used := c.text(x, y, w, s.text, s.style)
		x, w = x+used, w-used
	}
}

func (c *canvas) rule(r Rect, style uv.Style) {
	c.line(r.X, r.Y, r.Width*r.Height, span{strings.Repeat("─", r.Width), style})
}

func (m *Model) drawSide(c *canvas, l layout) {
	if l.side.Width == 0 {
		return
	}
	p := m.side.parts(l.side)
	for y := range p.edge.Height {
		c.SetCell(p.edge.X, p.edge.Y+y, &uv.Cell{Content: "│", Width: 1, Style: look.Current().Frame})
	}
	c.rule(p.split, look.Current().Frame)
	if p.spacesHead.Height > 0 {
		c.line(p.spacesHead.X, p.spacesHead.Y, p.spacesHead.Width, span{" spaces", look.Current().Head})
	}
	if p.add.Height > 0 {
		c.line(p.add.X, p.add.Y, p.add.Width, span{newSpaceLabel, look.Current().Button})
	}
	if p.menu.Height > 0 {
		label, style := m.side.menuLabel(), look.Current().Button
		if p.strip {
			label = "≡"
		}
		if m.side.newVersion() != "" {
			style.Attrs |= uv.AttrBold
			if p.strip {
				label = "↑"
			}
		}
		c.line(p.menu.X, p.menu.Y, p.menu.Width, span{label, style})
	}
	if p.agentsHead.Height > 0 {
		c.line(p.agentsHead.X, p.agentsHead.Y, p.agentsHead.Width, span{" agents", look.Current().Head})
		at := m.sortButton(p)
		c.line(at.X, at.Y, at.Width, span{m.sortLabel(), look.Current().Head})
	}
	m.drawSpaces(c, p)
	m.drawAgents(c, p)
	if s := m.side.slot; s != nil {
		c.rule(Rect{p.spaces.X, s.row, p.spaces.Width, 1}, look.Current().Focus)
	}
	toggle := " « "
	if p.strip {
		toggle = " »"
	}
	c.line(p.toggle.X, p.toggle.Y, p.toggle.Width, span{toggle, look.Current().Button})
}

func (m *Model) sortLabel() string {
	if m.side.Urgent {
		return "priority"
	}
	return "grouped"
}

func (m *Model) sortButton(p sideParts) Rect {
	r := p.agentsHead
	w := min(len(m.sortLabel()), r.Width)
	return Rect{r.X + r.Width - w, r.Y, w, r.Height}
}

func dot(status string) span {
	symbol, color := AgentDot(status)
	return span{symbol, uv.Style{Fg: color}}
}

// drawStripRow is all that shows of an entry while the sidebar is hidden.
func drawStripRow(c *canvas, r Rect, i int, status string, current bool) {
	spans := []span{{fmt.Sprintf("%-2d", i+1), look.Current().Quiet}, dot(status)}
	if current {
		for y := range r.Height {
			c.line(r.X, r.Y+y, r.Width, span{strings.Repeat(" ", r.Width), look.Current().Selected})
		}
		spans = onSelected(spans)
	}
	c.line(r.X, r.Y, min(r.Width, 2), spans[0])
	c.line(r.X+2, r.Y, r.Width-2, spans[1])
}

// onSelected is spans on a selected entry.
func onSelected(spans []span) []span {
	out := make([]span, len(spans))
	for i, s := range spans {
		out[i] = span{s.text, look.Current().OnSelected(s.style)}
	}
	return out
}

// selected fills r as the selected entry and returns spans as they stand on it.
func (m *Model) selected(c *canvas, r Rect, spans []span) []span {
	for y := range r.Height {
		c.line(r.X, r.Y+y, r.Width, span{strings.Repeat(" ", r.Width), look.Current().Selected})
	}
	return onSelected(spans)
}

// marked fills r if it is the current entry and returns what puts spans on it.
func (m *Model) marked(c *canvas, r Rect, current bool) func(...span) []span {
	if !current {
		return func(spans ...span) []span { return spans }
	}
	m.selected(c, r, nil)
	return func(spans ...span) []span { return onSelected(spans) }
}

func (m *Model) drawSpaces(c *canvas, p sideParts) {
	entries, list := m.spaceList(p)
	list.each(func(i int, r Rect) {
		e := entries[i]
		current := e.id() == m.currentEntry()
		drawCut(c, list, i, r)
		if p.strip {
			drawStripRow(c, r, i, e.status, current)
			return
		}
		on := m.marked(c, r, current)
		var name uv.Style
		if current {
			name.Attrs = uv.AttrBold
		}
		if e.space.ID == m.side.dragged {
			name.Attrs |= uv.AttrReverse
		}
		if e.group != nil {
			branch := "  ├─ "
			if e.last {
				branch = "  └─ "
			}
			c.line(r.X+1, r.Y, r.Width-3,
				on(span{branch, look.Current().Quiet}, dot(e.status), span{text: " "}, span{clean(e.group.Name, false), name})...)
			return
		}
		room := r.Width - 3
		if e.space.Pinned {
			room = drawPin(c, r, len(e.space.Groups) > 0, on)
		}
		c.line(r.X+1, r.Y, room, on(dot(e.status), span{text: " "}, span{clean(e.space.Name, false), name})...)
		if len(e.space.Groups) > 0 {
			fold := "▾"
			if m.collapsed(e.space) {
				fold = "▸"
			}
			c.line(r.X+r.Width-1, r.Y, 1, on(span{fold, look.Current().Focus})...)
		}
		if info, ok := m.client.Git(e.space.ID); ok && r.Height > 1 {
			m.drawGit(c, Rect{r.X + 3, r.Y + 1, r.Width - 5, 1}, info, on)
		}
	})
	if bar, at := list.bar(); list.scrolls() {
		bar.draw(c, at.X, at.Y, false)
	}
}

func (m *Model) drawGit(c *canvas, r Rect, info api.Git, on func(...span) []span) {
	var counts []span
	room := r.Width
	for _, n := range []struct {
		sign  string
		n     int
		style uv.Style
	}{{" ↑", info.Ahead, uv.Style{Fg: look.Current().Idle}}, {" ↓", info.Behind, uv.Style{Fg: look.Current().Blocked}}} {
		if n.n > 0 {
			s := span{n.sign + strconv.Itoa(n.n), n.style}
			counts = append(counts, s)
			room -= m.method.StringWidth(s.text)
		}
	}
	branch := m.method.Truncate(clean(info.Branch, false), max(room, 1), "…")
	c.line(r.X, r.Y, r.Width, on(append([]span{{branch, look.Current().Quiet}}, counts...)...)...)
}

func (m *Model) drawAgents(c *canvas, p sideParts) {
	entries, list := m.agentList(p)
	list.each(func(i int, r Rect) {
		e := entries[i]
		current := e.info.ID == m.client.Focused()
		drawCut(c, list, i, r)
		if p.strip {
			drawStripRow(c, r, i, e.info.AgentStatus, current)
			return
		}
		on := m.marked(c, r, current)
		name := uv.Style{Attrs: uv.AttrBold}
		c.line(r.X+1, r.Y, r.Width-1, on(append([]span{dot(e.info.AgentStatus), {text: " "}}, m.agentPlace(e, r.Width-3, name)...)...)...)
		if r.Height > 1 {
			c.line(r.X+3, r.Y+1, r.Width-3, on(span{clean(e.info.Agent, false), look.Current().Quiet})...)
		}
	})
	if bar, at := list.bar(); list.scrolls() {
		bar.draw(c, at.X, at.Y, false)
	}
}

// agentPlace says where an agent is: its machine, space, worktree and tab, as
// far as they tell something.
func (m *Model) agentPlace(e agentEntry, room int, name uv.Style) []span {
	const between = " · "
	texts := []span{{clean(e.space.Host, false), look.Current().Quiet}, {clean(e.space.Name, false), name}}
	for _, g := range e.space.Groups {
		if g.ID == e.tab.Group {
			texts = append(texts, span{clean(g.Name, false), look.Current().Quiet})
		}
	}
	if _, err := strconv.Atoi(e.tab.Name); err != nil || len(e.space.Tabs) > 1 { // the default name is a number
		texts = append(texts, span{TabName(e.space, e.tab), look.Current().Quiet})
	}
	var parts []span
	var widths []int
	for _, s := range texts {
		if s.text != "" {
			parts, widths = append(parts, s), append(widths, m.method.StringWidth(s.text))
		}
	}
	var out []span
	for i, w := range shares(widths, room-len(between)*(len(parts)-1)) {
		if i > 0 {
			out = append(out, span{between, look.Current().Quiet})
		}
		out = append(out, span{m.method.Truncate(parts[i].text, w, "…"), parts[i].style})
	}
	return out
}

// shares divides room among texts of the given widths. What a short one does
// not need goes to the others.
func shares(widths []int, room int) []int {
	out := make([]int, len(widths))
	for grew := true; grew; {
		grew = false
		for i, w := range widths {
			if out[i] < w && room > 0 {
				out[i]++
				room--
				grew = true
			}
		}
	}
	return out
}
