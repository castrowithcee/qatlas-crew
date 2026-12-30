// The rows follow herdr (src/client/shell/sidebar.rs, agent_sidebar.rs and
// src/ui/sidebar.rs), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"cmp"
	"image/color"
	"strconv"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The styles of what git says about a space.
func branchStyle() uv.Style  { return uv.Style{Fg: look.Current().Accent.Fg} }
func changedStyle() uv.Style { return uv.Style{Fg: look.Current().Working} }
func aheadStyle() uv.Style   { return uv.Style{Fg: look.Current().Idle} }
func behindStyle() uv.Style  { return uv.Style{Fg: look.Current().Blocked} }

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
	m.drawSideHeads(c, p)
	m.drawSpaces(c, p)
	m.drawAgents(c, p)
	if s := m.side.slot; s != nil {
		c.rule(Rect{p.spaces.X, s.row, p.spaces.Width, 1}, look.Current().Focus)
	}
	m.drawSideButtons(c, p)
	m.markIcons(c, l.side, look.IconNames()...)
}

// drawSideHeads draws the tabs or the headings of the lists and the sort button.
func (m *Model) drawSideHeads(c *canvas, p sideParts) {
	spacesTab, agentsTab := m.sideTabs(p)
	spaces, agents := m.tabLabels(p.tabs.Width)
	m.drawSideTab(c, spacesTab, spaces, !m.side.Agents)
	m.drawSideTab(c, agentsTab, agents, m.side.Agents)
	if p.spacesHead.Height > 0 {
		c.line(p.spacesHead.X, p.spacesHead.Y, p.spacesHead.Width, span{" Spaces", look.Current().Head})
	}
	if p.agentsHead.Height > 0 {
		c.line(p.agentsHead.X, p.agentsHead.Y, p.agentsHead.Width, span{" Agents", look.Current().Head})
	}
	if at := m.sortButton(p); at.Height > 0 {
		c.line(at.X, at.Y, at.Width, span{m.sortLabel(), look.Current().Quiet})
	}
}

// drawSideTab fills r with a button that has its label in the middle.
func (m *Model) drawSideTab(c *canvas, r Rect, label string, active bool) {
	if r.Width <= 0 || r.Height == 0 {
		return
	}
	style := look.Current().Button
	if active {
		style = look.Current().ButtonAccent
	}
	c.line(r.X, r.Y, r.Width, span{m.centered(label, r.Width), style})
}

func (m *Model) centered(text string, width int) string {
	before := max(width-m.method.StringWidth(text), 0) / 2
	return m.pad(strings.Repeat(" ", before)+text, width)
}

func (m *Model) drawSideButtons(c *canvas, p sideParts) {
	if !m.mouseSettings().Capture {
		p.bar, p.menu = Rect{}, Rect{}
	}
	newer := m.side.newVersion() != ""
	switch {
	case p.strip && p.menu.Height > 0:
		label, style := cmp.Or(m.iconStyles().Icon(look.IconMenu), "≡"), look.Current().Button
		if newer {
			label, style.Attrs = "↑", style.Attrs|uv.AttrBold
		}
		c.line(p.menu.X, p.menu.Y, p.menu.Width, span{m.centered(label, p.menu.Width), style})
	case p.bar.Height > 0:
		for y := range p.bar.Height { // one fill over the whole width
			c.line(p.bar.X, p.bar.Y+y, p.bar.Width, span{m.pad("", p.bar.Width), look.Current().Button})
		}
		lines, _ := m.side.toolbar(p.bar.Width)
		drawStyled(c, p.bar, strings.Join(lines, "\n"))
		if newer && p.menu.Height > 0 {
			c.tint(p.menu.X+p.menu.Width-2, p.menu.Y, 1, look.Current().Idle)
		}
	}
	label := collapseLabel
	if p.strip {
		label = "»"
	}
	for y := range p.toggle.Height {
		text := ""
		if y == p.toggle.Height/2 {
			text = label
		}
		c.line(p.toggle.X, p.toggle.Y+y, p.toggle.Width, span{m.centered(text, p.toggle.Width), look.Current().Button})
	}
}

// tint puts the w cells from x, y in bold and in fg. Reversed ones keep their color, which would be that of a block.
func (c *canvas) tint(x, y, w int, fg color.Color) {
	for i := range w {
		cell := c.CellAt(x+i, y)
		if cell == nil {
			continue
		}
		tinted := *cell
		if tinted.Style.Attrs&uv.AttrReverse == 0 {
			tinted.Style.Fg = fg
		}
		tinted.Style.Attrs |= uv.AttrBold
		c.SetCell(x+i, y, &tinted)
	}
}

func (m *Model) sortLabel() string {
	by := "by space ▾"
	if m.side.Urgent {
		by = "by urgency ▾"
	}
	return strings.TrimSpace(m.iconStyles().Icon(look.ActionIcon("Sort")) + " " + by)
}

// sortButton is at the right of its row, a column away from the edge.
func (m *Model) sortButton(p sideParts) Rect {
	r := p.sort
	if r.Height == 0 {
		return Rect{}
	}
	w := min(m.method.StringWidth(m.sortLabel()), r.Width)
	return Rect{r.X + max(r.Width-w-1, 0), r.Y, w, 1}
}

// shade puts what is drawn in r on the fill of the selected entry.
func (c *canvas) shade(r Rect) {
	t := look.Current()
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			cell := c.CellAt(x, y)
			if cell == nil || cell.Width == 0 {
				continue // the second half of a wide one
			}
			shaded := *cell
			shaded.Style = t.OnSelected(shaded.Style)
			c.SetCell(x, y, &shaded)
		}
	}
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

func dot(status string) span {
	symbol, color := AgentDot(status)
	return span{symbol, uv.Style{Fg: color}}
}

// drawStripRow is all that shows of an entry while the sidebar is hidden: the
// status and the first letter of its space.
func (m *Model) drawStripRow(c *canvas, r Rect, status, space string, current bool) {
	name := clean(space, false)
	first := m.method.Truncate(name, 1, "")
	if first == "" {
		first = m.method.Truncate(name, 2, "")
	}
	c.line(r.X, r.Y, r.Width, dot(status), span{text: " " + first})
	if current {
		c.shade(r)
	}
}

// entryName is the style of the name of an entry.
func entryName(current bool) uv.Style {
	if current {
		return uv.Style{Attrs: uv.AttrBold}
	}
	return uv.Style{}
}

func (m *Model) drawSpaces(c *canvas, p sideParts) {
	entries, list := m.spaceList(p)
	origins := m.mirrorOrigins(entries)
	list.each(func(i int, r Rect) {
		e := entries[i]
		drawCut(c, list, i, r)
		if e.empty {
			if !p.strip {
				c.line(r.X+1, r.Y, r.Width-1, span{"  No spaces", look.Current().Quiet})
			}
			return
		}
		if e.space == nil {
			m.drawHostRow(c, r, e, p.strip)
			return
		}
		current, marked := e.key() == m.foldID(m.currentEntry()), e.key() == m.markedEntry()
		if p.strip {
			m.drawStripRow(c, r, e.status, e.space.Name, marked)
			return
		}
		m.drawSpace(c, r, e, current)
		switch {
		case marked:
			c.shade(r)
		case origins[e.key()]:
			for y := range r.Height {
				c.line(r.X, r.Y+y, 1, span{"▎", look.Current().Accent})
			}
		}
	})
	if bar, at := list.bar(); list.scrolls() {
		bar.draw(c, at.X, at.Y, false)
	}
}

// drawSpace draws the row of a space or of one of its worktree groups.
func (m *Model) drawSpace(c *canvas, r Rect, e sideEntry, current bool) {
	name := entryName(current)
	if scopedID(e.view.ID, e.space.ID) == m.side.dragged {
		name.Attrs |= uv.AttrReverse
	}
	if e.group != nil {
		branch := "  ├─ "
		if e.last {
			branch = "  └─ "
		}
		c.line(r.X+1, r.Y, r.Width-2, span{branch, look.Current().Quiet}, dot(e.status), span{text: " "},
			m.draftSign(e.view.c, e.group.ID), span{clean(e.group.Name, false), name})
		return
	}
	room := r.Width - 2
	if e.space.Pinned {
		room = drawPin(c, r, len(e.space.Groups) > 0)
	}
	c.line(r.X+1, r.Y, room, dot(e.status), span{text: " "}, m.draftSign(e.view.c, e.space.ID),
		span{clean(e.space.Name, false), name})
	if len(e.space.Groups) > 0 && !m.narrow() { // the switcher cannot fold
		fold := "▾"
		if m.collapsedOn(e.view.ID, e.space) {
			fold = "▸"
		}
		c.line(r.X+r.Width-1, r.Y, 1, span{fold, look.Current().Focus})
	}
	if r.Height > 1 {
		at := Rect{r.X + 3, r.Y + 1, r.Width - 3, 1}
		var tail []span
		if e.pin {
			limit := at.Width
			if hasGit(e.view.c, e.space.ID) {
				limit /= 2 // the branch keeps the rest
			}
			tail = m.pinTail(e, limit)
		}
		m.drawGit(c, at, e.view.c, e.space.ID, tail...)
	}
}

// drawGit shows the branch of a space, or the number of repositories in its
// folder, the changed files and the commits to push and pull. The numbers keep
// their room; the branch is cut. tail follows, after a separator if anything
// stands before it.
func (m *Model) drawGit(c *canvas, r Rect, from *client.Client, space state.ID, tail ...span) {
	var head string
	var counts []span
	room := r.Width
	count := func(sign string, n int, style uv.Style) {
		if n > 0 {
			s := span{" " + sign + strconv.Itoa(n), style}
			counts = append(counts, s)
			room -= m.method.StringWidth(s.text)
		}
	}
	if info, ok := from.Git(space); ok {
		head = clean(info.Branch, false)
		count("", info.Files, changedStyle())
		count("↑", info.Ahead, aheadStyle())
		count("↓", info.Behind, behindStyle())
	} else if sum, ok := from.Folder(space); ok {
		head = strconv.Itoa(sum.Repos) + " repos"
		count("", sum.Files, changedStyle())
	}
	if head != "" && len(tail) > 0 {
		counts = append(counts, span{" · ", look.Current().Quiet})
		room -= 3
	}
	for _, s := range tail {
		room -= m.method.StringWidth(s.text)
	}
	head = m.method.Truncate(head, max(room, 1), "…")
	c.line(r.X, r.Y, r.Width, append(append([]span{{head, branchStyle()}}, counts...), tail...)...)
}

// pinTail names the machine of a space below "Pinned", and how it stands while
// it is not reached.
func (m *Model) pinTail(e sideEntry, limit int) []span {
	tail := []span{{m.method.Truncate(machineName(e.view.Machine), max(limit, 1), "…"), look.Current().Quiet}}
	if e.view.State != machines.Connected {
		mark, style := hostWords(e.view.Machine)
		tail = append(tail, span{" " + mark, style})
	}
	return tail
}

func (m *Model) drawAgents(c *canvas, p sideParts) {
	entries, list := m.agentList(p)
	list.each(func(i int, r Rect) {
		e := entries[i]
		current := e.key() == m.foldID(m.client.Focused())
		drawCut(c, list, i, r)
		if p.strip {
			m.drawStripRow(c, r, e.info.AgentStatus, e.space.Name, current)
			return
		}
		m.drawAgent(c, r, e, current)
	})
	if bar, at := list.bar(); list.scrolls() {
		bar.draw(c, at.X, at.Y, false)
	}
}

// drawAgent draws the rows of an agent: its place, then its program and
// machine, or the host of its space if there is only one machine.
func (m *Model) drawAgent(c *canvas, r Rect, e agentEntry, current bool) {
	name := uv.Style{Attrs: uv.AttrBold}
	sign := m.draftSign(e.view.c, e.info.ID)
	place := m.agentPlace(e, r.Width-3-m.method.StringWidth(sign.text), name)
	c.line(r.X+1, r.Y, r.Width-1, append([]span{dot(e.info.AgentStatus), {text: " "}, sign}, place...)...)
	if r.Height > 1 {
		second := clean(e.info.Agent, false)
		if r := e.info.Reported; r != nil && r.DisplayAgent != "" {
			second = clean(r.DisplayAgent, false)
		}
		host := clean(e.space.Host, false)
		if m.grouped() {
			host = machineName(e.view.Machine)
		}
		if host != "" {
			second += " · " + host
		}
		c.line(r.X+3, r.Y+1, r.Width-3, span{second, look.Current().Quiet})
	}
	if current {
		c.shade(r)
	}
}

// agentPlace says where an agent is: its space, worktree and tab.
func (m *Model) agentPlace(e agentEntry, room int, name uv.Style) []span {
	const between = " · "
	texts := []span{{clean(e.space.Name, false), name}}
	for _, g := range e.space.Groups {
		if g.ID == e.tab.Group {
			texts = append(texts, span{clean(g.Name, false), look.Current().Quiet})
		}
	}
	texts = append(texts, span{TabName(e.view.c, e.space, e.tab), look.Current().Quiet})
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
