package files

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The text of the hits is selected with the mouse as that of other areas is, by the numbers of the rows.

// hitsText is the rows of the hits as a selection runs over them.
func (a *Area) hitsText(f *finder) ui.Text {
	return ui.Text{
		Area: func() ui.TextArea {
			rows := f.rows()
			return ui.TextArea{
				Area: ui.Rect{Y: f.listY, Width: f.listWidth, Height: f.height}, Top: f.first(), Len: len(rows),
				Row: func(i int) ui.TextRow { return a.hitRow(rows[i], f.listWidth) }, Width: ansi.StringWidth,
			}
		},
		Scroll: func(by int) { f.scrollTo(f.first() + by) },
	}
}

// hitRow is what of a row is text: what shows behind the icon or the number of the line.
func (a *Area) hitRow(r findRow, width int) ui.TextRow {
	line, x := a.findRowLine(r, width)
	text := strings.TrimRight(ansi.Strip(ansi.TruncateLeft(line, x, "")), " ")
	return ui.TextRow{X: x, Text: text, Sep: "\n"}
}

// markHits draws the selected text over the rows of the hits.
func (f *finder) markHits(g *page) {
	for _, r := range f.sel.Marked() {
		if to := min(r.X+r.Width, f.listWidth); r.X < to && r.Y < len(g.lines) {
			g.lines[r.Y] = look.Mark(g.lines[r.Y], r.X, to)
		}
	}
}

// takeHits takes an answer and keeps the selection on its rows, as new ones may come above them.
func (a *Area) takeHits(r *findRun, res api.FileSearch) {
	old := slices.Clone(r.rows)
	r.take(res)
	f := a.at.finder
	if f == nil || f.run != r {
		return
	}
	f.sel.Renumber(func(i int) int {
		if i < len(old) {
			if j := f.rowOf(old[i].id()); j >= 0 {
				return j
			}
		}
		return i
	})
}

// SelectedText implements ui.TextSelecter, over the hits while they show.
func (a *Area) SelectedText() string {
	if f := a.at.finder; f != nil {
		return f.sel.SelectedText()
	}
	return a.base.SelectedText()
}

// ClearSelection implements ui.TextSelecter.
func (a *Area) ClearSelection() {
	if f := a.at.finder; f != nil {
		f.sel.ClearSelection()
	}
	a.base.ClearSelection()
}

// EdgeHeld implements ui.TextSelecter.
func (a *Area) EdgeHeld() bool {
	if f := a.at.finder; f != nil {
		return f.sel.EdgeHeld()
	}
	return a.base.EdgeHeld()
}

// Autoscroll implements ui.TextSelecter.
func (a *Area) Autoscroll() {
	if f := a.at.finder; f != nil {
		f.sel.Autoscroll()
		return
	}
	a.base.Autoscroll()
}
