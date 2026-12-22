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

// The buttons of the view.
const (
	buttonBack    = "back"
	buttonNext    = "next"
	buttonSplit   = "split"
	buttonActions = "actions"
)

// layout is where the parts of the last drawing are.
type layout struct {
	wide              bool
	top               int // the first line of the view
	listWidth         int // 0 while the list is not there
	listTop, listRows int
	diffX, diffW      int // diffW is 0 while the diff is not there
	diffTop, diffRows int
}

func (c *changes) draw(g *page, focused bool) {
	c.layout = layout{wide: g.width >= wideFrom, top: len(g.lines)}
	switch {
	case c.err != "":
		g.text(c.a.styles, tui.StyleHint, "Could not read the changes.")
		g.text(c.a.styles, tui.StyleHint, c.err)
	case !c.loaded:
		g.text(c.a.styles, tui.StyleHint, "Loading…")
	case len(c.entries) == 0:
		g.text(c.a.styles, tui.StyleHint, "Nothing to commit.")
	case c.layout.wide:
		c.drawBoth(g, focused)
	case c.opened:
		c.drawDiff(g, 0, g.width)
	default:
		c.drawList(g, g.width, focused)
	}
}

func (c *changes) drawBoth(g *page, focused bool) {
	width := min(max(g.width*2/5, minList), maxList)
	left := &page{width: width, height: g.height, lines: g.lines[:len(g.lines):len(g.lines)]}
	c.drawList(left, width, focused && !c.inDiff)
	right := &page{width: g.width - width - 1, height: g.height, lines: make([]string, len(g.lines))}
	c.drawDiff(right, width+1, right.width)
	bar := c.a.styles.Render(tui.StyleHint, "│")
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
	g.targets = append(g.targets, tui.OffsetTargets(right.targets, width+1, 0)...)
}

func (c *changes) drawList(g *page, width int, focused bool) {
	g.buttons(c.a.styles, look.Button{ID: buttonActions, Label: "Actions"})
	if c.status.Truncated {
		g.text(c.a.styles, tui.StyleWarn, "Only "+strconv.Itoa(len(c.status.Changes))+" of "+
			strconv.Itoa(c.status.Total)+" changes.")
	}
	l := &c.layout
	l.listWidth, l.listTop, l.listRows = width, len(g.lines), g.room()
	c.top = max(min(c.top, len(c.rows)-l.listRows), 0)
	for i := c.top; i < min(c.top+l.listRows, len(c.rows)); i++ {
		g.lines = append(g.lines, c.listLine(c.rows[i], width, focused))
	}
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
	mark := "  "
	if c.has && e.key == c.sel {
		mark = "> "
		if focused {
			return styles.Render(tui.StyleActiveRow, tui.Pad(mark+tui.Escape(letter)+" "+name, width))
		}
	}
	return mark + styles.Render(style, tui.Escape(letter)) + " " + name
}

// drawDiff draws the diff of the selected entry into g, which starts at column
// x of the area.
func (c *changes) drawDiff(g *page, x, width int) {
	c.diff.Arrange(width)
	var buttons []look.Button
	if !c.layout.wide {
		buttons = append(buttons, look.Button{ID: buttonBack, Label: "Back"})
	}
	if !c.diff.Empty() {
		buttons = append(buttons, look.Button{ID: buttonNext, Label: "Next change"})
		if c.diff.CanSplit() {
			label := "Side by side"
			if c.diff.Split() {
				label = "Below each other"
			}
			buttons = append(buttons, look.Button{ID: buttonSplit, Label: label})
		}
	}
	if len(buttons) > 0 {
		g.buttons(c.a.styles, buttons...)
	}
	title := c.sel.path
	if c.sel.staged {
		title += " (staged)"
	}
	g.lines = append(g.lines, c.a.styles.Render(tui.StyleTitle, c.a.styles.TruncateLeft(tui.Escape(title), width)))
	for _, note := range c.doc.notes {
		g.text(c.a.styles, tui.StyleWarn, note)
	}
	switch {
	case c.doc.message != "":
		g.text(c.a.styles, tui.StyleHint, c.doc.message)
	case c.doc.revision == "":
		g.text(c.a.styles, tui.StyleHint, "Loading…")
	}
	if c.diff.Empty() {
		return
	}
	l := &c.layout
	l.diffX, l.diffW, l.diffTop, l.diffRows = x, width, len(g.lines), g.room()
	g.lines = append(g.lines, c.diff.Draw(width, g.room())...)
}
