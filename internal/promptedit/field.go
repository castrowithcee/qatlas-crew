package promptedit

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// The input field of Claude Code lies between two horizontal rules. Its first
// row starts with a mark, the others are indented by as much:
//
//	─── ↑ 3 more ───────
//	❯ first row
//	  second row
//	────────────────────
//	  ? for shortcuts
//
// The rules say how many rows are scrolled out.
const (
	promptMark = "❯"
	shellMark  = "!" // the text is a shell command
	indent     = 2
	// unused is how many columns of a rule the text never covers.
	unused = 4
)

var (
	ruleStart   = regexp.MustCompile(`^───`)
	hiddenAbove = regexp.MustCompile(`↑ (\d+) more`)
	hiddenBelow = regexp.MustCompile(`↓ (\d+) more`)
	question    = regexp.MustCompile(`(?i)\besc to cancel\b|\benter to (select|confirm)\b`)
	commandRow  = regexp.MustCompile(`^\s*(❯\s+)?/[\w:.-]+(\s|$)`)
	fileRow     = regexp.MustCompile(`^\s*(❯\s+)?[+*]\s+\S`)
	mention     = regexp.MustCompile(`(^|\s)@\S*`)
	folded      = regexp.MustCompile(`\[(?:\.\.\.)?(?:Pasted|Image|Truncated)[^\]]*\]|\[✦ Team setup guide[^\]]*\]`)
)

// row is one row of the field. Its text has no blanks at the end: whether
// there are any, the screen does not tell reliably.
type row struct {
	text string
	// Columns of the row, of its first word, its last word and its first
	// character.
	width, head, tail, first int
	hint                     bool // the agent has added text of its own
	// Set for Codex only, which wraps after some characters too: that it is one
	// of its rows, whether it ends in such a place, and the width of the first
	// part that can end the row before.
	codex, open bool
	fragment    int
	ended       bool // the line certainly ends here, see withoutSpare
}

// field is the part of the input field that the screen shows.
type field struct {
	mark         string // empty while the first row is scrolled out
	rows         []row
	above, below int // rows scrolled out
	columns      int // room for text in a row
	cursor       int // the row in view that has the cursor, -1 if that is not to be seen
	menu         bool
	column       int // of the cursor in the text
	// Set for Codex only: that the menu is certainly one, and how many rows of
	// the screen are above the field.
	listed bool
	space  int
	kind   Kind
}

func (f field) total() int { return f.above + len(f.rows) + f.below }

func (f field) equal(o field) bool {
	return f.mark == o.mark && f.above == o.above && f.below == o.below && slices.Equal(f.rows, o.rows)
}

func (f field) blank() bool {
	return f.above == 0 && f.below == 0 && !slices.ContainsFunc(f.rows, func(r row) bool { return r.text != "" })
}

// empty means that there is nothing to remove.
func (f field) empty() bool { return f.mark != "" && f.mark != shellMark && f.blank() }

// look is what the field shows, to recognize it later.
func (f field) look() string {
	var b strings.Builder
	b.WriteString(f.mark)
	for _, r := range f.rows {
		b.WriteString("\n" + r.text)
	}
	return b.String()
}

// parse finds the input field on a screen.
func parse(s vt.Screen, kind Kind) (field, error) {
	lines := make([]string, len(s.Lines))
	for y, cells := range s.Lines {
		lines[y] = lineText(cells)
	}
	top, bottom, err := frame(lines)
	if err != nil {
		return field{}, err
	}
	f := field{kind: kind}
	rule := max(lineWidth(s.Lines[top]), lineWidth(s.Lines[bottom]))
	inside := s.Lines[top+1 : bottom]
	if len(inside) == 0 {
		return field{}, ErrNoField
	}
	if kind == Codex {
		f.columns = rule - codexUnused
		inside = f.scrollMarks(inside, rule-1)
	} else {
		f.above, f.below = count(hiddenAbove, lines[top]), count(hiddenBelow, lines[bottom])
		f.columns = rule - unused
	}
	if !f.margins(inside) {
		return field{}, ErrNoField
	}
	for _, cells := range inside {
		r := readRow(cells[indent:])
		if kind == Codex {
			r.codex = true
			r.breakFacts(cells[indent:])
		}
		f.rows = append(f.rows, r)
		f.columns = max(f.columns, r.width)
	}
	for n := len(f.rows); n > 1 && f.rows[n-1].hint && f.rows[n-1].text == ""; n-- {
		f.rows = f.rows[:n-1]
	}
	f.cursor, f.column = cursorAt(s.Cursor, inside, top+1)
	if kind == Codex {
		// A question takes the place of the field and has no cursor in it.
		if f.cursor < 0 {
			return field{}, ErrNoField
		}
		f.space = top
		f.menu, f.listed = f.codexMenu(lines[:top])
	} else {
		f.menu = f.menuOpen(lines[:top], lines[bottom+1:])
	}
	return f, nil
}

// frame returns the lines of the last two rules, unless a question has taken
// the place of the field.
func frame(lines []string) (top, bottom int, err error) {
	top, bottom = -1, -1
	for y, line := range lines {
		if ruleStart.MatchString(line) {
			top, bottom = bottom, y
		}
	}
	switch {
	case slices.ContainsFunc(lines[bottom+1:], question.MatchString):
		return 0, 0, ErrQuestion
	case top < 0:
		return 0, 0, ErrNoField
	}
	return top, bottom, nil
}

// cursorAt returns the row with the cursor, given the first line of the rows,
// -1 if that is not clear, and its column in the text. Some versions of the
// agent use the cursor of the terminal, others hide that and draw one inverse.
func cursorAt(c vt.Cursor, rows [][]vt.Cell, first int) (row, column int) {
	if c.Visible && c.InView && c.Y >= first && c.Y < first+len(rows) {
		return c.Y - first, c.X - indent
	}
	found := 0
	for y, cells := range rows {
		for x, c := range cells {
			if c.Attr&vt.AttrInverse != 0 && c.Width != 0 {
				row, column = y, x-indent
				found++
			}
		}
	}
	if found != 1 {
		return -1, 0
	}
	return row, column
}

// margins checks the columns before the text and takes the mark from them.
func (f *field) margins(rows [][]vt.Cell) bool {
	for y, cells := range rows {
		if len(cells) <= indent || !isBlank(cells[1]) {
			return false
		}
		mark := promptMark
		if f.kind == Codex {
			mark = codexMark
		}
		// Codex shows the mark in the first row in view, also after scrolling.
		switch first := cells[0].Text; {
		case y == 0 && (f.above == 0 || f.kind == Codex):
			if first != mark && first != shellMark {
				return false
			}
			f.mark = first
		case !isBlank(cells[0]):
			return false
		}
	}
	return true
}

// menuOpen reports whether the agent offers commands or files to complete the
// text. The arrow keys then move in that list.
func (f *field) menuOpen(before, after []string) bool {
	if f.mark == promptMark && strings.HasPrefix(f.rows[0].text, "/") && !strings.Contains(f.rows[0].text, " ") {
		// Some layouts put the list above the field, where older output can look like it further up.
		if len(before) > 0 && commandRow.MatchString(before[len(before)-1]) ||
			slices.ContainsFunc(after, commandRow.MatchString) {
			return true
		}
	}
	return slices.ContainsFunc(f.rows, func(r row) bool { return mention.MatchString(r.text) }) &&
		slices.ContainsFunc(after, fileRow.MatchString)
}

func count(re *regexp.Regexp, line string) int {
	if m := re.FindStringSubmatch(line); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

func isBlank(c vt.Cell) bool { return c.Text == "" || c.Text == " " || c.Text == "\u00a0" }

func lineText(cells []vt.Cell) string {
	var b strings.Builder
	for _, c := range cells {
		switch {
		case c.Text != "":
			b.WriteString(c.Text)
		case c.Width != 0: // not the second half of a wide character
			b.WriteByte(' ')
		}
	}
	return strings.TrimRight(b.String(), " ")
}

func lineWidth(cells []vt.Cell) int {
	n := len(cells)
	for n > 0 && isBlank(cells[n-1]) {
		n--
	}
	return n
}

// isHint reports whether a cell belongs to a suggestion, which agents draw
// faint or gray.
func isHint(c vt.Cell) bool {
	const darkest, brightest = 0x50, 0xc0
	rgb := c.Fg.RGB
	return c.Attr&vt.AttrFaint != 0 || c.Fg.Kind == vt.ColorPalette && c.Fg.Index == 8 ||
		c.Fg.Kind == vt.ColorRGB && rgb.R == rgb.G && rgb.G == rgb.B && rgb.R >= darkest && rgb.R <= brightest
}

// textEnd returns the number of cells up to the end of the user's text, and
// whether a suggestion follows. The cursor stands on the first character of
// one, which then is not faint.
func textEnd(cells []vt.Cell) (end int, hint bool) {
	end = lineWidth(cells)
	for end > 0 && (isBlank(cells[end-1]) || isHint(cells[end-1])) {
		hint = hint || !isBlank(cells[end-1])
		end--
	}
	if hint && end > 0 && cells[end-1].Attr&vt.AttrInverse != 0 && lineWidth(cells[end:min(end+2, len(cells))]) > 0 {
		end--
		for end > 0 && isBlank(cells[end-1]) {
			end--
		}
	}
	return end, hint
}

func readRow(cells []vt.Cell) row {
	end, hint := textEnd(cells)
	r := row{text: lineText(cells[:end]), width: end, first: 1, hint: hint}
	if end < len(cells) && end > 0 && cells[end-1].Width == 2 {
		r.width++ // its second half is a blank cell
	}
	if len(cells) > 0 {
		r.first = max(int(cells[0].Width), 1)
	}
	for r.head < r.width && !isBlankAt(cells, r.head) {
		r.head++
	}
	for r.tail < r.width && !isBlankAt(cells, r.width-1-r.tail) {
		r.tail++
	}
	return r
}

// isBlankAt is isBlank, except for the second half of a wide character.
func isBlankAt(cells []vt.Cell, x int) bool { return isBlank(cells[x]) && cells[x].Width != 0 }
