package git

import (
	"strconv"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// wideFrom is the width from which the list and the diff fit beside each other.
	wideFrom = 70
	minList  = 24
	maxList  = 44
)

// layout is where the parts of the last drawing are.
type layout struct {
	wide              bool
	top               int // the first line of the view
	listWidth         int // 0 while the list is not there
	listTop, listRows int
}

func (c *changes) draw(g *page, focused bool) {
	c.layout = layout{wide: c.a.besideList(g.width) && !c.a.alone, top: len(g.lines)}
	c.diffW = 0
	if c.writing != nil {
		c.drawMessage(g, c.writing, focused)
		return
	}
	c.drawNote(g)
	c.drawFind(g, focused)
	c.layout.top = len(g.lines)
	switch {
	case c.err != "":
		g.text(c.a.styles, tui.StyleHint, "Could not read the changes.")
		g.text(c.a.styles, tui.StyleHint, c.err)
	case c.a.alone:
		c.drawFile(g, 0, g.width)
	case !c.loaded:
		g.text(c.a.styles, tui.StyleHint, "Loading…")
	case len(c.status.Changes) == 0:
		g.text(c.a.styles, tui.StyleHint, "Nothing to commit.")
	case len(c.entries) == 0:
		g.text(c.a.styles, tui.StyleHint, "No path matches.")
	case c.layout.wide:
		c.drawBoth(g, focused)
	case c.opened:
		c.drawFile(g, 0, g.width)
	default:
		c.drawList(g, g.width, focused)
	}
}

func (c *changes) drawBoth(g *page, focused bool) {
	c.a.beside(g, func(left *page) { c.drawList(left, left.width, focused && !c.inDiff) },
		func(right *page, x int) { c.drawFile(right, x, right.width) })
}

// beside draws a list and, right of it, what belongs to its selection, which
// starts at column x.
func (a *Area) beside(g *page, list func(left *page), detail func(right *page, x int)) {
	width := listWidth(g.width)
	left := &page{width: width, height: g.height, lines: g.lines[:len(g.lines):len(g.lines)]}
	list(left)
	right := &page{width: g.width - width - 1, height: g.height, lines: make([]string, len(g.lines))}
	detail(right, width+1)
	bar := a.styles.Render(tui.StyleHint, "│")
	from := len(g.lines)
	for y := from; y < g.height; y++ {
		var l, r string
		if y < len(left.lines) {
			l = left.lines[y]
		}
		if y < len(right.lines) {
			r = right.lines[y]
		}
		g.lines = append(g.lines, tui.Pad(l, width)+bar+r)
	}
	g.targets = append(g.targets, left.targets...)
	g.bars = append(g.bars, left.bars...)
	g.targets = append(g.targets, tui.OffsetTargets(right.targets, width+1, 0)...)
}

func (c *changes) drawFile(g *page, x, width int) {
	if c.a.alone {
		c.drawDiff(g, x, width, "") // the head has it
		return
	}
	title := c.sel.path
	if c.sel.staged {
		title += " (staged)"
	}
	c.drawDiff(g, x, width, title)
}

func (c *changes) drawList(g *page, width int, focused bool) {
	if c.status.Truncated {
		g.text(c.a.styles, tui.StyleWarn, "Only "+strconv.Itoa(len(c.status.Changes))+" of "+
			strconv.Itoa(c.status.Total)+" changes.")
	}
	l := &c.layout
	l.listWidth, l.listTop, l.listRows = width, len(g.lines), g.room()
	s := &scroll{y: l.listTop, lines: l.listRows, rows: l.listRows, total: len(c.rows), height: 1, top: c.top}
	s.clamp()
	c.top = s.top
	g.entries(c.a.styles, s, func() {
		for i := c.top; i < min(c.top+l.listRows, len(c.rows)); i++ {
			g.lines = append(g.lines, c.listLine(c.rows[i], g.width, focused))
		}
	}, func() { c.top = s.top })
}

func (c *changes) listLine(r listRow, width int, focused bool) string {
	styles := c.a.styles
	if r.entry < 0 {
		return styles.Render(tui.StyleTitle, styles.Truncate(groupNames[r.group], width))
	}
	e := c.entries[r.entry]
	letter, style := e.change.Tree, tui.StyleWarn
	switch r.group {
	case groupConflict:
		letter, style = "!", tui.StyleFail
	case groupStaged:
		letter, style = e.change.Index, tui.StyleOK
	case groupUntracked:
		letter, style = "?", tui.StyleHint
	}
	name := e.path
	if e.change.From != "" && r.group == groupStaged {
		name = e.change.From + " -> " + name
	}
	name = styles.TruncateLeft(tui.Escape(name), max(width-4, 0))
	if c.has && e.key == c.sel {
		return look.Row("  "+tui.Escape(letter)+" "+name, width, focused)
	}
	return "  " + styles.Render(style, tui.Escape(letter)) + " " + name
}
