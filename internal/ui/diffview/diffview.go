// Package diffview draws the diff of one file, below each other or side by
// side, and moves in it. Drawing costs the lines on the screen, not those of
// the diff. All texts are untrusted.
package diffview

import (
	"github.com/castrowithcee/qatlas-kit/highlight/code"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// splitFrom is the width from which the two sides fit beside each other.
	splitFrom = 100
	// sidestep is how many columns one step to the side moves.
	sidestep = 8
)

// Line is one line of a hunk. Sign is ' ', '-' or '+'.
type Line struct {
	Sign      byte
	Text      string
	NoBreak   bool // the file ends here without a line break
	Shortened bool // Text is only the start of the line
}

// Hunk is a part of a file with what changed there.
type Hunk struct {
	OldStart, OldLines, NewStart, NewLines int
	Section                                string
	Lines                                  []Line
}

// Diff is the changes of one file. Name chooses the syntax colors.
type Diff struct {
	Name  string
	Hunks []Hunk
}

// row is a line on the screen: the head of a hunk if old and now are -1, else
// the lines of the two sides. Below each other only old is used.
type row struct {
	hunk, old, now int
}

// numbers are the line numbers of both sides, 0 for none, and the line that
// stands in place of this one or that this one stands for, -1 for none.
type numbers struct{ old, now, partner int }

// View shows a diff. The zero value is not usable.
type View struct {
	styles  tui.Styles
	fills   *look.Diff // nil where lines cannot be filled
	paints  map[paintKey]*uv.Style
	syntax  *code.Highlighter
	diff    Diff
	unified bool // the user wants the lines below each other even where there is room

	rows   []row
	at     [][]numbers
	colors map[chunk][][]tui.TextSpan
	// changes are the changed parts of the lines drawn so far.
	changes map[Pick][]span
	split   bool
	digits  int
	widest  int // bytes of the longest line, which bounds the move to the side
	version int

	top, left     int
	width, height int // of the last drawing

	selectable bool
	cursor     int // row
	marks      map[Pick]bool

	// Lines formatted, colored and compared, to check that only the visible
	// ones are.
	drawn, colored, compared int
}

// New returns a view without a diff.
func New(styles tui.Styles, syntax *code.Highlighter) *View {
	v := &View{syntax: syntax, colors: map[chunk][][]tui.TextSpan{}, changes: map[Pick][]span{}, marks: map[Pick]bool{}, digits: 2}
	v.SetStyles(styles)
	return v
}

// SetStyles changes the look, after the theme changed.
func (v *View) SetStyles(styles tui.Styles) {
	v.styles, v.fills, v.paints = styles, look.DiffColors(styles), map[paintKey]*uv.Style{}
}

// Set shows another diff, at the line that was at the top if it is still there.
func (v *View) Set(d Diff) {
	a := v.anchor()
	v.diff = d
	clear(v.colors)
	clear(v.changes)
	clear(v.marks)
	v.count()
	v.lay()
	v.restore(a)
	v.cursor = max(min(v.cursor, len(v.rows)-1), 0)
}

// Reset shows nothing, from the top.
func (v *View) Reset() {
	v.version++
	v.diff, v.rows, v.at, v.top, v.left, v.cursor = Diff{}, nil, nil, 0, 0, 0
	clear(v.colors)
	clear(v.changes)
	clear(v.marks)
}

// Empty reports that there is nothing to show.
func (v *View) Empty() bool { return len(v.rows) == 0 }

// count numbers the lines of every hunk and measures them.
func (v *View) count() {
	v.at = make([][]numbers, len(v.diff.Hunks))
	most := 0
	v.widest = 0
	for i, h := range v.diff.Hunks {
		old, now := h.OldStart, h.NewStart
		v.at[i] = make([]numbers, len(h.Lines))
		for j, l := range h.Lines {
			v.at[i][j].partner = -1
			v.widest = max(v.widest, len(l.Text))
			if l.Sign != '+' {
				v.at[i][j].old = old
				old++
			}
			if l.Sign != '-' {
				v.at[i][j].now = now
				now++
			}
		}
		most = max(most, old, now)
		for j := 0; j < len(h.Lines); {
			if h.Lines[j].Sign == ' ' {
				j++
				continue
			}
			came, end := change(h.Lines, j)
			for n := range min(came-j, end-came) {
				v.at[i][j+n].partner, v.at[i][came+n].partner = came+n, j+n
			}
			j = end
		}
	}
	v.digits = max(digits(most), 2)
}

func digits(n int) (d int) {
	for d = 1; n >= 10; n /= 10 {
		d++
	}
	return d
}

// lay builds the rows.
func (v *View) lay() {
	v.version++
	v.rows = v.rows[:0]
	for i, h := range v.diff.Hunks {
		v.rows = append(v.rows, row{i, -1, -1})
		if !v.split {
			for j := range h.Lines {
				v.rows = append(v.rows, row{i, j, -1})
			}
			continue
		}
		v.pair(i, h.Lines)
	}
}

// change is the change that starts at line i: the lines that went end at came,
// those that came in their place at end.
func change(lines []Line, i int) (came, end int) {
	for came = i; came < len(lines) && lines[came].Sign == '-'; {
		came++
	}
	for end = came; end < len(lines) && lines[end].Sign == '+'; {
		end++
	}
	return came, end
}

// pair puts what went beside what came in its place.
func (v *View) pair(hunk int, lines []Line) {
	for i := 0; i < len(lines); {
		if lines[i].Sign == ' ' {
			v.rows = append(v.rows, row{hunk, i, i})
			i++
			continue
		}
		gone := i
		came, end := change(lines, i)
		i = end
		for n := range max(came-gone, i-came) {
			r := row{hunk, -1, -1}
			if gone+n < came {
				r.old = gone + n
			}
			if came+n < i {
				r.now = came + n
			}
			v.rows = append(v.rows, r)
		}
	}
}

// anchor is what the top row shows.
type anchor struct {
	index, top int
	line       Line
}

func (v *View) line(r row) (Line, bool) {
	j := r.old
	if j < 0 {
		j = r.now
	}
	if j < 0 {
		return Line{Text: v.diff.Hunks[r.hunk].Section}, false
	}
	return v.diff.Hunks[r.hunk].Lines[j], true
}

func (v *View) anchor() (a anchor) {
	a.top = v.top
	if v.top > 0 && v.top < len(v.rows) {
		a.line, _ = v.line(v.rows[v.top])
		a.index = v.top
	}
	return a
}

// restore scrolls to the row nearest to the old place that shows the same line.
func (v *View) restore(a anchor) {
	v.top = a.top
	if a.index > 0 && a.line.Sign != 0 {
		for d := 0; d < len(v.rows); d++ {
			if v.shows(a.index-d, a.line) {
				v.top = a.index - d
				break
			}
			if v.shows(a.index+d, a.line) {
				v.top = a.index + d
				break
			}
		}
	}
	v.clamp()
}

func (v *View) shows(i int, want Line) bool {
	if i < 0 || i >= len(v.rows) {
		return false
	}
	l, ok := v.line(v.rows[i])
	return ok && l.Sign == want.Sign && l.Text == want.Text
}

func (v *View) clamp() {
	v.top = max(min(v.top, len(v.rows)-max(v.height, 1)), 0)
}

// CanSplit reports that there is room for both sides.
func (v *View) CanSplit() bool { return v.width >= splitFrom }

// Split reports that the sides stand beside each other.
func (v *View) Split() bool { return v.split }

// Toggle changes between the two forms, where both fit.
func (v *View) Toggle() {
	if v.CanSplit() {
		v.unified = !v.unified
		v.Arrange(v.width)
	}
}

// Arrange chooses the form for the width the view is drawn in next.
func (v *View) Arrange(width int) {
	v.width = width
	if split := width >= splitFrom && !v.unified; split != v.split {
		a := v.anchor()
		v.split = split
		v.lay()
		v.restore(a)
	}
}

// Scroll moves by rows, and Sideways by steps of columns.
func (v *View) Scroll(rows int) { v.top += rows; v.clamp() }

// Sideways moves the text to the left or right.
func (v *View) Sideways(steps int) {
	v.left = max(min(v.left+steps*sidestep, v.widest), 0)
}

// Page moves by screens.
func (v *View) Page(n int) { v.Scroll(n * max(v.height-1, 1)) }

// First goes to the start.
func (v *View) First() { v.top, v.left = 0, 0 }

// Last goes to the end.
func (v *View) Last() { v.top = len(v.rows); v.clamp() }

// NextHunk scrolls to the next head of a hunk, or to the one before if by is
// negative.
func (v *View) NextHunk(by int) {
	if by > 0 {
		for i := v.top + 1; i < len(v.rows); i++ {
			if v.rows[i].old < 0 && v.rows[i].now < 0 {
				v.top, v.cursor = i, i
				break
			}
		}
	} else {
		for i := min(v.top, len(v.rows)) - 1; i >= 0; i-- {
			if v.rows[i].old < 0 && v.rows[i].now < 0 {
				v.top, v.cursor = i, i
				break
			}
		}
	}
	v.clamp()
}
