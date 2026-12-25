package ui

import (
	"slices"
	"strings"
)

// selectable is the text of the window that the mouse selects, the lines below the list or those of the list.
func (s *searchList) selectable(m *Model) Text {
	below := func() TextArea {
		l := s.layout(m)
		shown := max(min(len(l.below), l.content.Y+l.content.Height-l.belowAt), 0)
		at := Rect{l.content.X, l.belowAt, l.content.Width, shown}
		return TextArea{Area: at, Len: len(l.below), Width: m.method.StringWidth, Row: func(i int) TextRow {
			return TextRow{X: at.X, Text: l.below[i], Sep: l.belowSeps[i]}
		}}
	}
	if s.onBelow {
		return Text{Area: below}
	}
	return Text{Scroll: func(by int) { s.scroll(m, by) }, Area: func() TextArea {
		l := s.layout(m)
		at := Rect{l.body.X, l.body.Y, max(l.body.Width-1, 0), l.body.Height}
		return TextArea{Area: at, Top: s.first, Len: len(l.rows), Width: m.method.StringWidth, Row: func(i int) TextRow {
			return listText(m, l.rows[i], at.X, s.onRight)
		}}
	}}
}

// listText is the text of a row, or of the column of it that is asked for, without the blanks around it.
func listText(m *Model, row listRow, x int, right bool) TextRow {
	var joined strings.Builder
	for _, sp := range row.spans {
		joined.WriteString(sp.text)
	}
	all := joined.String()
	if row.split > 0 {
		left := m.method.Truncate(all, row.split, "")
		if all = strings.TrimPrefix(all, left); right {
			x += m.method.StringWidth(left)
		} else {
			all = left
		}
	}
	text := strings.TrimLeft(all, " ")
	out := TextRow{X: x + m.method.StringWidth(all[:len(all)-len(text)]), Text: strings.TrimRight(text, " "), Sep: "\n"}
	if text != "" && strings.Trim(text, "─ ") == "" {
		return TextRow{X: x} // the line below a heading
	}
	if row.more {
		out.Sep = " "
	}
	return out
}

// selects takes the gestures that select text. A double click keeps its meaning where a click on a row does something.
func (s *searchList) selects(m *Model, g Gesture) bool {
	if g.Kind == DoubleClick && (s.pickOnly || slices.ContainsFunc(s.buttons, func(b listButton) bool { return b.main })) {
		return false
	}
	if g.Kind == DoubleClick || g.Kind == DragStart {
		l := s.layout(m)
		s.onBelow = len(s.below) > 0 && startRow(g) >= l.belowAt
		x, _ := g.Origin()
		i := s.first + startRow(g) - l.body.Y
		s.onRight = i >= s.first && i < len(l.rows) && l.rows[i].split > 0 && x+g.X-g.LX-l.body.X >= l.rows[i].split
	}
	return s.Gesture(s.selectable(m), g, g.X, g.Y)
}
