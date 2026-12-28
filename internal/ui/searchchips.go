package ui

import (
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The buttons below the search line of a searchList: its filters, of which one
// is in effect, then what else narrows the list.

// listChip is one of them.
type listChip struct {
	label string
	tip   string
	on    bool
	end   bool // at the right end of its row
	// clears says that backspace in the empty search does what a click does.
	clears bool
	press  func(m *Model)
}

func (s *searchList) chips() (out []listChip) {
	for i, name := range s.filters {
		on := i == s.only
		label, tip := "○ "+name, "Show only "+name
		if i == 0 {
			tip = "Show everything"
		}
		if on {
			label = "● " + name
		}
		out = append(out, listChip{label: label, tip: tip, on: on, press: func(m *Model) { s.filter(m, i) }})
	}
	if s.more != nil {
		out = append(out, s.more()...)
	}
	return out
}

// flow sets things of these widths one after the other in rows of width w, and
// returns how many rows they take.
func flow(widths []int, x, y, w, gap int) (out []Rect, rows int) {
	used := 0
	for _, width := range widths {
		width = min(width, max(w, 0))
		if rows == 0 || used+width > w {
			used, rows = 0, rows+1
		}
		out = append(out, Rect{x + used, y + rows - 1, width, 1})
		used += width + gap
	}
	return out, rows
}

// placeChips sets the chips below the search line of l and returns how many rows
// they take.
func (s *searchList) placeChips(m *Model, l *searchListLayout) int {
	l.chips = s.chips()
	var widths []int
	for _, c := range l.chips {
		widths = append(widths, m.method.StringWidth(c.label))
	}
	x, y, width := l.input.X, l.input.Y+l.input.Height, l.input.Width
	if s.caption != "" && len(s.filters) > 0 {
		l.caption, l.captionAt = s.caption, Rect{x, y, min(m.method.StringWidth(s.caption), width), 1}
		x, width = x+l.captionAt.Width+2, max(width-l.captionAt.Width-2, 0)
	}
	at, rows := flow(widths, x, y, width, 2)
	if n := len(at); n > 0 && l.chips[n-1].end {
		at[n-1].X = l.input.X + l.input.Width - at[n-1].Width
	}
	l.chipsAt = at
	return rows
}

func (l searchListLayout) drawChips(c *canvas) {
	if r := l.captionAt; l.caption != "" {
		c.line(r.X, r.Y, r.Width, span{l.caption, look.Current().Quiet})
	}
	for i, r := range l.chipsAt {
		style := look.Current().Quiet
		if l.chips[i].on {
			style = look.Current().Accent
		}
		c.line(r.X, r.Y, r.Width, span{l.chips[i].label, style})
	}
}

// clearChip takes away the last thing that narrows the list and reports whether
// there was one.
func (s *searchList) clearChip(m *Model) bool {
	chips := s.chips()
	for i := len(chips) - 1; i >= 0; i-- {
		if chips[i].clears {
			chips[i].press(m)
			return true
		}
	}
	if s.only != 0 {
		s.filter(m, 0)
		return true
	}
	return false
}

// filter shows what filter i lets through.
func (s *searchList) filter(m *Model, i int) {
	if n := len(s.filters); n > 0 {
		s.only = (i + n) % n
		if s.filtered != nil {
			s.filtered(m, s.only)
		}
		s.restart()
		m.relayout()
	}
}
