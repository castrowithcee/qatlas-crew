package ui

import (
	"strings"

	"github.com/rivo/uniseg"

	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// TextRow is a row of text the mouse can select: what shows from column X on, without numbers, signs and frames. Sep
// is what stands between it and the row above in the text, a line break, or for a wrapped row what the wrap dropped.
type TextRow struct {
	X         int
	Text, Sep string
}

// TextArea is where rows of text show and which of them, in the coordinates of the gestures.
type TextArea struct {
	Area     Rect
	Top, Len int // the first row that shows and all of them
	Row      func(i int) TextRow
	Width    func(string) int
}

// Text is what a Selection runs over. Area is asked anew at every step, since a scroll changes it. Scroll moves the
// rows, downwards if by is positive, and is nil for text that stays.
type Text struct {
	Area   func() TextArea
	Scroll func(by int)
}

// TextSelecter is an area or a window whose text the mouse selects. A Selection is one.
type TextSelecter interface {
	// SelectedText is what is selected and no longer being dragged, "" for nothing.
	SelectedText() string
	ClearSelection()
	// EdgeHeld reports a drag held at the top or bottom row with more text beyond it.
	EdgeHeld() bool
	// Autoscroll takes in one more row of a drag held at an edge.
	Autoscroll()
}

// textPos is a character, a grapheme cluster, of a row. at may be the number of them, for the end of the row.
type textPos struct{ row, at int }

// Selection is the text selected with the mouse in rows, which it addresses by their number, not by where they show.
// The zero value selects nothing.
type Selection struct {
	of           Text
	anchor, head textPos
	x, y         int // the pointer, which may be outside the area
	dragging, on bool
	text         string
}

// Gesture takes a gesture of the left button and reports whether it was one that selects. x, y is the pointer in the
// coordinates of the area of t. A double click selects the word there.
func (s *Selection) Gesture(t Text, g Gesture, x, y int) bool {
	fromX, fromY := g.StartX+x-g.X, g.StartY+y-g.Y
	switch {
	case g.Kind == DoubleClick && g.Button == Left:
		return s.word(t, x, y)
	case g.Kind == DragStart && g.Button == Left:
		a := t.Area()
		if !a.Area.contains(fromX, fromY) || a.Len == 0 {
			return false
		}
		*s = Selection{of: t, anchor: a.pos(fromX, fromY), dragging: true}
		s.head = s.anchor
		s.extend(x, y)
	case (g.Kind == DragMove || g.Kind == DragEnd) && s.dragging:
		s.extend(x, y)
		s.dragging = g.Kind == DragMove
	case g.Kind == DragCancel && s.dragging:
		s.ClearSelection()
	default:
		return false
	}
	return true
}

// Renumber moves the ends of the selection to where their rows are now, after rows came in above them.
func (s *Selection) Renumber(to func(row int) int) {
	if s.dragging || s.on {
		s.anchor.row, s.head.row = to(s.anchor.row), to(s.head.row)
	}
}

// SelectedText implements TextSelecter.
func (s *Selection) SelectedText() string {
	if s.dragging {
		return ""
	}
	return s.text
}

// ClearSelection implements TextSelecter.
func (s *Selection) ClearSelection() { *s = Selection{} }

// EdgeHeld implements TextSelecter.
func (s *Selection) EdgeHeld() bool { return s.dragging && s.edge() != 0 }

// Autoscroll implements TextSelecter.
func (s *Selection) Autoscroll() {
	if by := s.edge(); s.dragging && by != 0 {
		s.of.Scroll(by)
		s.take(s.of.Area())
	}
}

// edge is the direction there is still text in while the pointer is at an edge.
func (s *Selection) edge() int {
	if !s.dragging || s.of.Scroll == nil {
		return 0
	}
	a := s.of.Area()
	switch {
	case s.y <= a.Area.Y && a.Top > 0:
		return -1
	case s.y >= a.Area.Y+a.Area.Height-1 && a.Top+a.Area.Height < a.Len:
		return 1
	}
	return 0
}

// extend takes the selection to the pointer. Beyond an edge it scrolls there at once, faster the further out.
func (s *Selection) extend(x, y int) {
	s.x, s.y = x, y
	a := s.of.Area()
	beyond := 0
	switch {
	case y < a.Area.Y:
		beyond = y - a.Area.Y
	case y >= a.Area.Y+a.Area.Height:
		beyond = y - (a.Area.Y + a.Area.Height) + 1
	}
	if beyond != 0 && s.of.Scroll != nil {
		s.of.Scroll(sign(beyond) * min(max(3*abs(beyond), 3), 15))
		a = s.of.Area()
	}
	s.take(a)
}

// take moves the head to the pointer in a and takes the text.
func (s *Selection) take(a TextArea) {
	head := a.pos(s.x, s.y)
	if !s.on && head == s.anchor {
		return
	}
	s.head, s.on = head, true
	s.text = s.collect(a)
}

// pos is the character under x, y: left of a row its start, right of it its end, above and below the area the start
// and end of what shows.
func (a TextArea) pos(x, y int) textPos {
	last := min(a.Top+a.Area.Height, a.Len) - 1
	switch {
	case last < 0:
		return textPos{}
	case y < a.Area.Y:
		return textPos{row: a.Top}
	case y >= a.Area.Y+a.Area.Height || a.Top+y-a.Area.Y > last:
		return textPos{row: last, at: len(clusters(a.Row(last).Text))}
	}
	i := a.Top + y - a.Area.Y
	row := a.Row(i)
	col, at := row.X, 0
	for _, c := range clusters(row.Text) {
		if col += a.Width(c); x < col {
			break
		}
		at++
	}
	return textPos{i, at}
}

func (s *Selection) ends() (from, to textPos) {
	from, to = s.anchor, s.head
	if to.row < from.row || to.row == from.row && to.at < from.at {
		from, to = to, from
	}
	return from, to
}

// span is the selected clusters [a, b) of row i, which has n.
func (s *Selection) span(i, n int) (a, b int) {
	from, to := s.ends()
	if !s.on || i < from.row || i > to.row {
		return 0, 0
	}
	b = n
	if i == from.row {
		a = min(from.at, n)
	}
	if i == to.row {
		b = min(to.at+1, n)
	}
	return a, max(a, b)
}

func (s *Selection) collect(a TextArea) string {
	from, to := s.ends()
	var out strings.Builder
	started := false // a row with neither text nor Sep is none, and no line break follows it
	for i := from.row; i <= to.row && i < a.Len; i++ {
		row := a.Row(i)
		if started {
			out.WriteString(row.Sep)
		}
		started = started || row.Sep != "" || row.Text != ""
		c := clusters(row.Text)
		lo, hi := s.span(i, len(c))
		out.WriteString(strings.Join(c[lo:hi], ""))
	}
	return out.String()
}

// word selects the word at x, y.
func (s *Selection) word(t Text, x, y int) bool {
	a := t.Area()
	if !a.Area.contains(x, y) || a.Top+y-a.Area.Y >= a.Len {
		return false
	}
	i := a.Top + y - a.Area.Y
	row := a.Row(i)
	from, to, ok := line.Word(row.Text, x-row.X, a.Width)
	if !ok {
		return false
	}
	*s = Selection{of: t, anchor: a.pos(row.X+from, y), head: a.pos(row.X+to-1, y), x: x, y: y, on: true}
	s.text = s.collect(a)
	return true
}

// Marked is the cells of the selected text that show, in the coordinates of the area.
func (s *Selection) Marked() (out []Rect) {
	if !s.on {
		return nil
	}
	a := s.of.Area()
	for i := a.Top; i < min(a.Top+a.Area.Height, a.Len); i++ {
		row := a.Row(i)
		c := clusters(row.Text)
		lo, hi := s.span(i, len(c))
		if lo < hi {
			left := a.Width(strings.Join(c[:lo], ""))
			width := a.Width(strings.Join(c[:hi], "")) - left
			out = append(out, Rect{row.X + left, a.Area.Y + i - a.Top, width, 1})
		}
	}
	return out
}

func clusters(text string) (out []string) {
	for state := -1; text != ""; {
		var c string
		c, text, _, state = uniseg.FirstGraphemeClusterInString(text, state)
		out = append(out, c)
	}
	return out
}

// WrapSeps is what a wrap of text into pieces dropped before each of them, a line break before the first.
func WrapSeps(text string, pieces []string) []string {
	out, at := make([]string, len(pieces)), 0
	for i, p := range pieces {
		n := strings.Index(text[at:], p)
		switch {
		case i == 0:
			out[i] = "\n"
		case n < 0:
			out[i] = " "
		default:
			out[i] = text[at : at+n]
		}
		if n >= 0 {
			at += n + len(p)
		}
	}
	return out
}
