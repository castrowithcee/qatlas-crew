package diffview

import (
	"maps"
	"slices"
)

// Where lines can be chosen there is a cursor on one row, and two columns before the text show it and the marks.
const selectColumns = 2

// Pick names a line: the number of its hunk and then that of the line in it.
type Pick = [2]int

// SetSelectable lets lines be chosen.
func (v *View) SetSelectable(on bool) { v.selectable = on }

// ClearMarks unmarks every line.
func (v *View) ClearMarks() { clear(v.marks) }

// Marks are the marked lines in order.
func (v *View) Marks() []Pick {
	return slices.SortedFunc(maps.Keys(v.marks), func(a, b Pick) int {
		if a[0] != b[0] {
			return a[0] - b[0]
		}
		return a[1] - b[1]
	})
}

// changed are the lines of a row that differ between the sides.
func (v *View) changed(r row) (out []Pick) {
	for _, j := range []int{r.old, r.now} {
		if j >= 0 && v.diff.Hunks[r.hunk].Lines[j].Sign != ' ' && !slices.Contains(out, Pick{r.hunk, j}) {
			out = append(out, Pick{r.hunk, j})
		}
	}
	return out
}

// HunkLines are the changed lines of the hunk the cursor is in.
func (v *View) HunkLines() (out []Pick) {
	if v.cursor >= len(v.rows) {
		return nil
	}
	hunk := v.rows[v.cursor].hunk
	for j, l := range v.diff.Hunks[hunk].Lines {
		if l.Sign != ' ' {
			out = append(out, Pick{hunk, j})
		}
	}
	return out
}

// CursorLines are the changed lines of the row the cursor is on, those of the whole hunk on its head.
func (v *View) CursorLines() []Pick {
	if v.cursor >= len(v.rows) {
		return nil
	}
	if r := v.rows[v.cursor]; r.old >= 0 || r.now >= 0 {
		return v.changed(r)
	}
	return v.HunkLines()
}

// MoveCursor moves the cursor by rows and keeps it on the screen. One that was scrolled away comes back first.
func (v *View) MoveCursor(by int) {
	if len(v.rows) == 0 {
		return
	}
	switch {
	case v.cursor < v.top || v.cursor >= v.top+max(v.height, 1):
		v.cursor = v.top
	default:
		v.cursor = max(min(v.cursor+by, len(v.rows)-1), 0)
	}
	v.top = max(min(v.top, v.cursor), v.cursor-max(v.height, 1)+1)
	v.clamp()
}

// MarkCursor marks the lines at the cursor, or unmarks them if all are marked.
func (v *View) MarkCursor() {
	lines := v.CursorLines()
	all := !slices.ContainsFunc(lines, func(p Pick) bool { return !v.marks[p] })
	for _, p := range lines {
		if all {
			delete(v.marks, p)
		} else {
			v.marks[p] = true
		}
	}
}

// Point puts the cursor on the row y of the last drawing. It reports that a row is there.
func (v *View) Point(y int) bool {
	i := v.top + y
	if y < 0 || i >= len(v.rows) {
		return false
	}
	v.cursor = i
	return true
}

// PickAt is the columns of the row y of the last drawing that ToggleAt takes as one at column x: the row, or a half
// of it where its two sides are two lines. It is false where no row is.
func (v *View) PickAt(x, y int) (from, width int, ok bool) {
	i := v.top + y
	if y < 0 || i >= len(v.rows) {
		return 0, 0, false
	}
	if r := v.rows[i]; v.split && r.old >= 0 && r.now >= 0 && r.old != r.now {
		if half := (v.width-1)/2 + 1; x < half {
			return 0, half, true
		} else {
			return half, v.width - half, true
		}
	}
	return 0, v.width, true
}

// ToggleAt marks or unmarks what is at x, y of the last drawing: a line, or on a head its whole hunk.
func (v *View) ToggleAt(x, y int) {
	if !v.Point(y) {
		return
	}
	r := v.rows[v.cursor]
	if v.split && r.old >= 0 && r.now >= 0 && r.old != r.now {
		j := r.old
		if x > (v.width-1)/2 {
			j = r.now
		}
		if p := (Pick{r.hunk, j}); v.marks[p] {
			delete(v.marks, p)
		} else {
			v.marks[p] = true
		}
		return
	}
	v.MarkCursor()
}

// MarkRange marks base and the lines of the rows from and to of the last drawing, and those between them.
func (v *View) MarkRange(base []Pick, from, to int) {
	clear(v.marks)
	for _, p := range base {
		v.marks[p] = true
	}
	for i := max(v.top+min(from, to), 0); i <= v.top+max(from, to) && i < len(v.rows); i++ {
		for _, p := range v.changed(v.rows[i]) {
			v.marks[p] = true
		}
		v.cursor = i
	}
}

// pointer is the column of the cursor before a row, and mark that of a line.
func (v *View) pointer(i int) string {
	switch {
	case !v.selectable:
		return ""
	case i == v.cursor:
		return ">"
	}
	return " "
}

func (v *View) mark(hunk, j int) string {
	switch {
	case !v.selectable:
		return ""
	case v.marks[Pick{hunk, j}]:
		return "*"
	}
	return " "
}
