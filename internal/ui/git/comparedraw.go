package git

import (
	"path"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

func (c *compare) headLine(g *page, p *place, room int) string {
	a, line := c.a, ""
	add := func(text string) {
		if line != "" {
			line += strings.Repeat(" ", look.HeadGap)
		}
		line += text
	}
	if back := c.way(g.width); back != "" && p.job == nil {
		g.targets = append(g.targets, look.TitleTarget(buttonBack,
			tui.Rect{Y: len(g.lines), Width: width("‹ " + back), Height: 1}))
		add(a.styles.Render(tui.StyleActive, "‹ "+back))
	}
	switch {
	case a.alone && a.one.name != "":
		add(a.styles.Render(tui.StyleHint, tui.Escape(a.one.name)))
	case !a.alone && len(p.repos) > 1:
		add(a.styles.Render(tui.StyleTitle, tui.Escape(look.RepoName(p.root, p.repo))))
	}
	sum := ""
	if c.loaded {
		sum = "  " + a.styles.Render(tui.StyleOK, "+"+strconv.Itoa(c.res.Added)) + " " +
			a.styles.Render(tui.StyleFail, "−"+strconv.Itoa(c.res.Removed))
	}
	// Each name gets half of what the sum and the arrow leave.
	each := max((room-width(line)-width(sum)-look.HeadGap-3)/2, 4)
	name := func(s side) string {
		return a.styles.Render(tui.StyleTitle, a.styles.Truncate(tui.Escape(s.label), each))
	}
	add(name(c.spec.old) + a.styles.Render(tui.StyleHint, " → ") + name(c.spec.new) + sum)
	return a.styles.Truncate(line, max(room, 0))
}

// says is the line that names how the two states are compared.
func (c *compare) says() string {
	switch {
	case c.res.Missing == api.CompareNoBase:
		return "No common base: everything that differs between both."
	case c.res.Missing == api.CompareShallow:
		return "Shallow clone, the common base is missing: everything that differs."
	case c.res.SinceBase:
		return "What " + tui.Escape(c.spec.new.label) + " changed since both split at " + short(c.res.From) + "."
	case c.spec.branches:
		return "Everything that differs between both branches."
	}
	return "Everything that differs between the two."
}

func (c *compare) draw(g *page, focused bool) {
	c.wide, c.top = g.width >= wideFrom, len(g.lines)
	c.width, c.diffW = 0, 0
	if c.err != "" {
		g.text(c.a.styles, tui.StyleWarn, "Could not compare: "+c.err)
		return
	}
	if !c.loaded {
		g.text(c.a.styles, tui.StyleHint, "Loading…")
		return
	}
	note := tui.StyleHint
	if c.res.Missing != "" {
		note = tui.StyleWarn
	}
	for _, line := range lines(c.says(), g.width) {
		g.lines = append(g.lines, c.a.styles.Render(note, line))
	}
	switch {
	case len(c.res.Files) == 0:
		g.text(c.a.styles, tui.StyleHint, "No differences.")
	case c.wide:
		c.a.beside(g, func(left *page) { c.drawList(left, focused && !c.inDiff) },
			func(right *page, x int) { c.drawFile(right, x, right.width) })
	case c.a.alone:
		c.drawAbove(g, focused)
	case c.opened:
		c.drawFile(g, 0, g.width)
	default:
		c.drawList(g, focused)
	}
}

// drawAbove draws the list, in at most half of the lines, and the diff below it.
func (c *compare) drawAbove(g *page, focused bool) {
	height := g.height
	g.height = len(g.lines) + min(len(c.res.Files), g.room()/2)
	c.drawList(g, focused && !c.inDiff)
	if g.height = height; g.room() > 0 {
		g.lines = append(g.lines, c.a.styles.Render(tui.StyleHint, strings.Repeat("─", g.width)))
	}
	c.drawFile(g, 0, g.width)
}

func (c *compare) drawFile(g *page, x, width int) {
	if c.sel < len(c.res.Files) {
		c.drawDiff(g, x, width, c.res.Files[c.sel].Path)
	}
}

func (c *compare) drawList(g *page, focused bool) {
	c.width = g.width
	if c.res.Truncated {
		g.text(c.a.styles, tui.StyleWarn, "Only "+strconv.Itoa(len(c.res.Files))+" of "+
			strconv.Itoa(c.res.Total)+" files.")
	}
	c.list.lay(g, len(c.res.Files), 1)
	g.entries(c.a.styles, &c.list, func() {
		for i := c.list.top; i < len(c.res.Files) && g.room() > 0; i++ {
			g.lines = append(g.lines, c.fileLine(c.res.Files[i], g.width, i == c.sel, focused))
		}
	}, func() {})
}

// fileLine is the kind, the name and the folder of a file, with its lines at the right.
func (c *compare) fileLine(f api.GitCompareFile, cells int, selected, focused bool) string {
	s := c.a.styles
	added, removed := "", ""
	switch {
	case f.Binary:
		added = "binary"
	default:
		if f.Added > 0 {
			added = "+" + strconv.Itoa(f.Added)
		}
		if f.Removed > 0 {
			removed = "−" + strconv.Itoa(f.Removed)
		}
	}
	sum := strings.TrimSpace(added + " " + removed)
	room := max(cells-5-width(sum), 4)
	name, dir := path.Base(f.Path), path.Dir(f.Path)
	if f.From != "" {
		name = path.Base(f.From) + " -> " + name
	}
	if dir == "." {
		dir = ""
	}
	name = s.TruncateLeft(tui.Escape(name), room)
	dir = tui.Escape(dir)
	if left := room - width(name) - 2; dir != "" && left > 1 {
		dir = "  " + s.TruncateLeft(dir, left)
	} else {
		dir = ""
	}
	gap := strings.Repeat(" ", max(cells-4-width(name)-width(dir)-width(sum), 1))
	letter := tui.Escape(f.Index)
	if selected {
		return look.Row("  "+letter+" "+name+dir+gap+sum, cells, focused)
	}
	style := tui.StyleWarn
	switch f.Index {
	case "A":
		style = tui.StyleOK
	case "D":
		style = tui.StyleFail
	}
	colored := s.Render(tui.StyleHint, added)
	if !f.Binary {
		colored = s.Render(tui.StyleOK, added)
	}
	if added != "" && removed != "" {
		colored += " "
	}
	colored += s.Render(tui.StyleFail, removed)
	return "  " + s.Render(style, letter) + " " + name + s.Render(tui.StyleHint, dir) + gap + colored
}
