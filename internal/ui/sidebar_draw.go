// The rows follow herdr (src/client/shell/sidebar.rs, agent_sidebar.rs and
// src/ui/sidebar.rs), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

var (
	quietStyle = uv.Style{Fg: frameColor}
	headStyle  = uv.Style{Fg: frameColor, Attrs: uv.AttrBold}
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
		c.SetCell(p.edge.X, p.edge.Y+y, &uv.Cell{Content: "│", Width: 1, Style: quietStyle})
	}
	c.rule(p.split, quietStyle)
	if p.spacesHead.Height > 0 {
		c.line(p.spacesHead.X, p.spacesHead.Y, p.spacesHead.Width, span{" spaces", headStyle})
	}
	if p.add.Height > 0 {
		c.line(p.add.X, p.add.Y, p.add.Width, span{newSpaceLabel, quietStyle})
	}
	if p.menu.Height > 0 {
		label, style := m.side.menuLabel(), quietStyle
		if p.strip {
			label = "≡"
		}
		if m.side.newVersion() != "" {
			style = uv.Style{Fg: focusColor, Attrs: uv.AttrBold}
			if p.strip {
				label = "↑"
			}
		}
		c.line(p.menu.X, p.menu.Y, p.menu.Width, span{label, style})
	}
	if p.agentsHead.Height > 0 {
		c.line(p.agentsHead.X, p.agentsHead.Y, p.agentsHead.Width, span{" agents", headStyle})
		at := m.sortButton(p)
		c.line(at.X, at.Y, at.Width, span{m.sortLabel(), headStyle})
	}
	m.drawSpaces(c, p)
	m.drawAgents(c, p)
	if s := m.side.slot; s != nil {
		c.rule(Rect{p.spaces.X, s.row, p.spaces.Width, 1}, uv.Style{Fg: focusColor})
	}
	toggle := " «"
	if p.strip {
		toggle = " »"
	}
	c.line(p.toggle.X, p.toggle.Y, p.toggle.Width, span{toggle, quietStyle})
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
	look := agentLooks[status]
	return span{cmp.Or(look.dot, "·"), uv.Style{Fg: cmp.Or(look.color, frameColor)}}
}

// drawStripRow is all that shows of an entry while the sidebar is hidden.
func drawStripRow(c *canvas, r Rect, i int, status string, current bool) {
	style := quietStyle
	if current {
		style = uv.Style{Fg: focusColor, Attrs: uv.AttrBold}
	}
	c.line(r.X, r.Y, min(r.Width, 2), span{fmt.Sprintf("%-2d", i+1), style})
	c.line(r.X+2, r.Y, r.Width-2, dot(status))
}

// drawMark marks an entry as the current one and returns the style of its name.
func drawMark(c *canvas, r Rect, current bool) uv.Style {
	if !current {
		return uv.Style{}
	}
	for y := range r.Height {
		c.line(r.X, r.Y+y, 1, span{"▎", uv.Style{Fg: focusColor}})
	}
	return uv.Style{Attrs: uv.AttrBold}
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
		name := drawMark(c, r, current)
		if e.space.ID == m.side.dragged {
			name.Attrs |= uv.AttrReverse
		}
		if e.group != nil {
			branch := "  ├─ "
			if e.last {
				branch = "  └─ "
			}
			c.line(r.X+1, r.Y, r.Width-3, span{branch, quietStyle}, dot(e.status), span{text: " "}, span{clean(e.group.Name, false), name})
			return
		}
		room := r.Width - 3
		if e.space.Pinned {
			room = drawPin(c, r, len(e.space.Groups) > 0)
		}
		c.line(r.X+1, r.Y, room, dot(e.status), span{text: " "}, span{clean(e.space.Name, false), name})
		if len(e.space.Groups) > 0 {
			fold := "▾"
			if m.collapsed(e.space) {
				fold = "▸"
			}
			c.line(r.X+r.Width-1, r.Y, 1, span{fold, uv.Style{Fg: focusColor}})
		}
		if info, ok := m.client.Git(e.space.ID); ok && r.Height > 1 {
			m.drawGit(c, Rect{r.X + 3, r.Y + 1, r.Width - 5, 1}, info)
		}
	})
	if bar, at := list.bar(); list.scrolls() {
		bar.draw(c, at.X, at.Y, false)
	}
}

func (m *Model) drawGit(c *canvas, r Rect, info api.Git) {
	var counts []span
	room := r.Width
	for _, n := range []struct {
		sign  string
		n     int
		style uv.Style
	}{{" ↑", info.Ahead, uv.Style{Fg: ansi.Green}}, {" ↓", info.Behind, uv.Style{Fg: ansi.Red}}} {
		if n.n > 0 {
			s := span{n.sign + strconv.Itoa(n.n), n.style}
			counts = append(counts, s)
			room -= m.method.StringWidth(s.text)
		}
	}
	branch := m.method.Truncate(clean(info.Branch, false), max(room, 1), "…")
	c.line(r.X, r.Y, r.Width, append([]span{{branch, quietStyle}}, counts...)...)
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
		name := drawMark(c, r, current)
		name.Attrs |= uv.AttrBold
		c.line(r.X+1, r.Y, r.Width-1, append([]span{dot(e.info.AgentStatus), {text: " "}}, m.agentPlace(e, r.Width-3, name)...)...)
		if r.Height > 1 {
			c.line(r.X+3, r.Y+1, r.Width-3, span{clean(e.info.Agent, false), quietStyle})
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
	texts := []span{{clean(e.space.Host, false), quietStyle}, {clean(e.space.Name, false), name}}
	for _, g := range e.space.Groups {
		if g.ID == e.tab.Group {
			texts = append(texts, span{clean(g.Name, false), quietStyle})
		}
	}
	if _, err := strconv.Atoi(e.tab.Name); err != nil || len(e.space.Tabs) > 1 { // the default name is a number
		texts = append(texts, span{tabName(e.space, e.tab), quietStyle})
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
			out = append(out, span{between, quietStyle})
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
