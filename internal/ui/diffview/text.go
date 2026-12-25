package diffview

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// RowText is the text of one side of a row as it is drawn, without numbers, sign and notes. X is the column its first
// character has, left of From if the text is moved to the side. It shows in the columns From to To.
type RowText struct {
	X, From, To int
	Text        string
}

// Len is the number of rows, and Top the first one that shows.
func (v *View) Len() int { return len(v.rows) }

// Top is the first row that shows.
func (v *View) Top() int { return v.top }

// Version changes whenever the rows are built anew, so that what was taken from them is known to be stale.
func (v *View) Version() int { return v.version }

// RightAt reports that column x of the last drawing belongs to the right one of the two sides.
func (v *View) RightAt(x int) bool {
	if !v.split {
		return false
	}
	from, _ := v.sideAt(true)
	return x >= from
}

// sideAt is the columns of a side of the last drawing, without the cursor. Below each other there is only the left one.
func (v *View) sideAt(right bool) (from, width int) {
	body := v.width
	if len(v.rows) > v.height {
		body--
	}
	if v.selectable {
		from = 1
	}
	if !v.split {
		return from, body - from
	}
	half := (body - from - 1) / 2
	if right {
		return from + half + 1, body - from - half - 1
	}
	return from, half
}

// TextFrom is the column the text of a side starts in, behind the mark, the numbers and the sign.
func (v *View) TextFrom(right bool) int {
	from, _ := v.sideAt(right)
	numbers := v.digits + 1
	if !v.split {
		numbers *= 2
	}
	if v.selectable {
		numbers++
	}
	return from + numbers + 2
}

// RowText is the text of row i on a side. It is false for the head of a hunk and for a side without a line.
func (v *View) RowText(i int, right bool) (RowText, bool) {
	r := v.rows[i]
	j := r.old
	if right && v.split {
		j = r.now
	}
	if j < 0 && !v.split {
		j = r.now
	}
	if j < 0 {
		return RowText{}, false
	}
	l := v.diff.Hunks[r.hunk].Lines[j]
	var text strings.Builder
	col := 0
	for _, c := range strings.TrimSuffix(l.Text, "\r") {
		s := shown(c, col)
		col += lipgloss.Width(s)
		text.WriteString(s)
	}
	from := v.TextFrom(right)
	start, width := v.sideAt(right)
	room := max(start+width-from-len(notes(l)), 0)
	return RowText{X: from - v.left, From: from, To: from + max(min(col-v.left, room), 0), Text: text.String()}, true
}

// notes are what is said behind the text of a line.
func notes(l Line) (out string) {
	if l.Shortened {
		out += shortenedMark
	}
	if l.NoBreak && l.Sign != ' ' {
		out += noBreakMark
	}
	return out
}
