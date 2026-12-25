package git

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// selSource is the text the selection runs over.
type selSource struct {
	// stamp tells whether that text is still the one on the screen, was is how it began.
	stamp func() selStamp
	was   selStamp
	// clip is the columns in which row i of the text shows.
	clip func(i int) (from, to int)
	area func() ui.TextArea
}

// selStamp changes with the text: another view, commit or file, a diff read or laid anew, another width.
type selStamp struct {
	of                   any
	view                 view
	commit               *commit
	version, width, rows int
}

func (a *Area) stampOf(of any, version, width, rows int) selStamp {
	s := selStamp{of: of, view: a.current(), version: version, width: width, rows: rows}
	if h, ok := s.view.(*history); ok {
		s.commit = h.commit
	}
	return s
}

// drags reports a drag under way or let go.
func drags(g ui.Gesture) bool {
	return g.Kind == ui.DragStart || g.Kind == ui.DragMove || g.Kind == ui.DragEnd
}

// selecting reports a gesture of the left button that may select text.
func selecting(g ui.Gesture) bool {
	return drags(g) || g.Kind == ui.DragCancel || g.Kind == ui.DoubleClick
}

// selectIn hands g to the selection over the text of src, and reports whether it selected.
func (a *Area) selectIn(src selSource, scroll func(int), g ui.Gesture) bool {
	if !a.Selection.Gesture(ui.Text{Area: src.area, Scroll: scroll}, g, g.LX, g.LY) {
		return false
	}
	if g.Kind == ui.DragStart || g.Kind == ui.DoubleClick {
		src.was = src.stamp()
		a.over = src
	}
	return true
}

// dropStale drops a selection over text that is no longer shown, so that nothing else is copied.
func (a *Area) dropStale() {
	if a.over.stamp != nil && a.over.stamp() != a.over.was {
		a.ClearSelection()
	}
}

// ClearSelection implements ui.TextSelecter.
func (a *Area) ClearSelection() {
	a.over = selSource{}
	a.Selection.ClearSelection()
}

// SelectedText implements ui.TextSelecter.
func (a *Area) SelectedText() string {
	a.dropStale()
	return a.Selection.SelectedText()
}

// EdgeHeld implements ui.TextSelecter.
func (a *Area) EdgeHeld() bool {
	a.dropStale()
	return a.Selection.EdgeHeld()
}

// markSelection draws the selected text over what g holds.
func (a *Area) markSelection(g *page) {
	a.dropStale()
	if a.over.stamp == nil {
		return
	}
	text := a.over.area()
	for _, r := range a.Marked() {
		from, to := a.over.clip(text.Top + r.Y - text.Area.Y)
		from, to = max(from, r.X), min(to, r.X+r.Width)
		if from < to && r.Y < len(g.lines) {
			g.lines[r.Y] = look.Mark(g.lines[r.Y], from, to)
		}
	}
}

// selects takes the gestures that select text of the diff, and reports whether it did. Where lines can be picked, a
// drag that begins left of the text marks them instead, and a double click is two clicks.
func (p *pane) selects(g ui.Gesture, pick bool) bool {
	x, y := g.Origin()
	if !selecting(g) || !p.onDiff(x, y) || p.diff.OnBar(x-p.diffX) || pick && g.Kind == ui.DoubleClick {
		return false
	}
	right := p.diff.RightAt(x - p.diffX)
	gutter := x-p.diffX < p.diff.TextFrom(right)
	if gutter && (pick || g.Kind == ui.DoubleClick) {
		return false
	}
	row := func(i int) ui.TextRow {
		t, ok := p.diff.RowText(i, right)
		if !ok {
			return ui.TextRow{}
		}
		return ui.TextRow{X: p.diffX + t.X, Text: t.Text, Sep: "\n"}
	}
	src := selSource{
		stamp: func() selStamp { return p.a.stampOf(p, p.diff.Version(), p.diffW, 0) },
		clip: func(i int) (int, int) {
			t, _ := p.diff.RowText(i, right)
			return p.diffX + t.From, p.diffX + t.To
		},
		area: func() ui.TextArea {
			return ui.TextArea{
				Area: ui.Rect{X: p.diffX, Y: p.diffTop, Width: p.diffW, Height: p.diffRows},
				Top:  p.diff.Top(), Len: p.diff.Len(), Row: row, Width: ansi.StringWidth,
			}
		},
	}
	// A drag stays one that selects, even once its text is gone.
	return p.a.selectIn(src, p.diff.Scroll, g) || g.Kind != ui.DoubleClick
}

// selectsText takes the gestures that select the text of a commit, in its diff or in what it says and its files.
func (c *commit) selectsText(g ui.Gesture) bool {
	x, y := g.Origin()
	if !selecting(g) {
		return false
	}
	if c.onDiff(x, y) {
		return c.selects(g, false)
	}
	if x >= c.width || y < c.list.y {
		return false
	}
	if _, file := c.fileAt(x, y); file && g.Kind == ui.DoubleClick {
		return false // a double click opens the file
	}
	width := func() int {
		if c.list.bar().Shown() {
			return c.width - 1
		}
		return c.width
	}
	src := selSource{
		stamp: func() selStamp { return c.h.a.stampOf(c, 0, c.width, len(c.rows)) },
		clip:  func(int) (int, int) { return 0, width() },
		area: func() ui.TextArea {
			return ui.TextArea{
				Area: ui.Rect{X: 0, Y: c.list.y, Width: c.width, Height: c.list.rows},
				Top:  c.list.top, Len: len(c.rows), Row: c.textRow, Width: ansi.StringWidth,
			}
		},
	}
	return c.h.a.selectIn(src, c.list.by, g) || g.Kind != ui.DoubleClick
}

// textRow is the text of row i of the list. Of a file it is the name, behind its status.
func (c *commit) textRow(i int) ui.TextRow {
	r := c.rows[i]
	if r.file < 0 {
		return ui.TextRow{Text: ansi.Strip(r.text), Sep: r.sep}
	}
	return ui.TextRow{X: 2 + ansi.StringWidth(r.text) - ansi.StringWidth(r.name), Text: r.name, Sep: r.sep}
}
