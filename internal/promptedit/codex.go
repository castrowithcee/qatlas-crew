package promptedit

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// The input field of Codex lies between two rules like that of Claude Code.
// Its first row in view starts with a mark, and it does not say how many rows
// are scrolled out: a faint arrow in the last column of the first or the last
// row only says that there are some.
//
//	────────────────────────
//	› first row in view    ↑
//	  second row           ↓
//	────────────────────────
//
// Its cursor is that of the terminal and stays in view. A window that has one
// row shows only one of the arrows.
const (
	codexMark   = "›"
	arrowUp     = "↑"
	arrowDown   = "↓"
	codexUnused = 3 // columns of a rule that the text never covers
	keyEscape   = "\x1b"
	// ignored is how long a key without effect may mean a list that takes it.
	ignored = 300 * time.Millisecond
	// listRoom is how many rows above the field are enough for Codex to draw
	// any of its lists. With fewer it may leave one out.
	listRoom = 16
)

var (
	// The lists that complete a "$name" or "@file" end in such a line, the list
	// of commands has none. They lie above the field.
	codexList    = regexp.MustCompile(`^\s*enter(/tab)? insert · esc close`)
	codexCommand = regexp.MustCompile(`^\s*(›\s+)?/[\w:-]+\s{2,}\S`)
)

// scrollMarks takes the arrows out of the rows, which must be copied for that,
// and notes them in f. column is where they stand.
func (f *field) scrollMarks(rows [][]vt.Cell, column int) [][]vt.Cell {
	rows = slices.Clone(rows)
	for _, mark := range []struct {
		row    int
		arrow  string
		hidden *int
	}{{0, arrowUp, &f.above}, {0, arrowDown, &f.below}, {len(rows) - 1, arrowDown, &f.below}} {
		cells := rows[mark.row]
		if column < len(cells) && cells[column].Text == mark.arrow && isHint(cells[column]) {
			cells = slices.Clone(cells)
			cells[column] = vt.Cell{Width: 1}
			rows[mark.row], *mark.hidden = cells, 1
		}
	}
	return rows
}

// codexMenu reports whether a list is open, and whether it is certainly one:
// the list of commands is known by its rows only, which older output can
// resemble.
func (f *field) codexMenu(before []string) (menu, certain bool) {
	if len(before) == 0 {
		return false, false
	}
	if codexList.MatchString(before[len(before)-1]) {
		return true, true
	}
	first := f.rows[0].text
	return f.mark == codexMark && f.above == 0 && strings.HasPrefix(first, "/") && !strings.Contains(first, " ") &&
		slices.ContainsFunc(before[max(len(before)-3, 0):], codexCommand.MatchString), false
}

// breaksAfter reports whether Codex may continue a row in the next one right
// after the character at i, without a blank.
func breaksAfter(chars []string, i int) bool {
	switch chars[i] {
	case "?", "!", "}", "|", "—":
		return true
	case "-", "/":
		// Not at the start of a word, and not in front of a number.
		return i > 0 && chars[i-1] != " " && chars[i-1] != "-" &&
			(i+1 >= len(chars) || chars[i+1] == "" || !unicode.IsDigit([]rune(chars[i+1])[0]))
	}
	return false
}

// breakFacts sets what only the wrapping of Codex needs.
func (r *row) breakFacts(cells []vt.Cell) {
	chars := characters(cells[:min(r.width, len(cells))])
	r.fragment = fragmentWidth(chars)
	if n := len(chars); n > 0 {
		last := chars[n-1]
		r.open = wideChar(last) || last == "—" || (last == "-" || last == "/") && breaksAfter(chars, n-1)
	}
}

// characters returns the characters of the cells, blanks as " ".
func characters(cells []vt.Cell) (chars []string) {
	for _, c := range cells {
		switch {
		case c.Width == 0:
		case isBlank(c):
			chars = append(chars, " ")
		default:
			chars = append(chars, c.Text)
		}
	}
	return chars
}

// fragmentWidth is the width of the first part of a row that may end another.
func fragmentWidth(chars []string) int {
	x := 0
	for i, c := range chars {
		switch {
		case c == " " || i > 0 && wideChar(c):
			return x
		case wideChar(c):
			return 2
		}
		x++
		if breaksAfter(chars, i) {
			break
		}
	}
	return x
}

func wideChar(c string) bool { return ansi.StringWidth(c) == 2 }

// codexBetween is between for Codex, which also wraps after some characters
// and between wide ones.
func codexBetween(r, next row, columns int) joint {
	switch {
	case r.ended || r.width == 0 || next.head == 0 || r.width+1+next.fragment <= columns:
		return lineBreak
	case r.width+next.fragment <= columns:
		return space // without a blank there was room
	case r.open || r.tail+next.head > columns && r.width+next.first > columns:
		return nothing
	}
	return space
}

// Codex shows an empty row below a line that exactly fills its last row, for
// the cursor at its end. withoutSpare returns the rows without these and how
// many it left out. Each could also be a line break of the user, should Codex
// ever leave out its own.
func withoutSpare(rows []row, columns int) (kept []row, spare int) {
	for i := 0; i < len(rows); i++ {
		r := rows[i]
		if r.codex && r.width >= columns && i+1 < len(rows) && rows[i+1].text == "" {
			r.ended = true
			i++
			spare++
		}
		kept = append(kept, r)
	}
	return kept, spare
}

// spareRows is how many empty rows Codex shows below r if the line ends after
// so many blanks more.
func spareRows(r row, blanks, columns int) int {
	if !r.codex || columns == 0 {
		return 0
	}
	return (r.width + blanks) / columns
}

// codexReader moves the cursor of Codex through a field that is higher than
// its window and collects the rows.
type codexReader struct {
	p     Pane
	f     field // as last seen
	rows  []row // those seen so far
	top   int   // index in rows of the first row in view
	moved int   // rows the cursor stands below where it was
}

// readCodex is readAll for Codex. Because Codex does not say how many rows are
// scrolled out, the cursor goes one row at a time, and only as long as there is
// an arrow: one row more could bring up an older prompt from the history.
func readCodex(p Pane, f field) (all field, moved bool, err error) {
	if len(f.rows) < 2 {
		return field{}, false, ErrSmall
	}
	if f.cursor < 0 {
		return field{}, false, ErrUnsettled
	}
	c := &codexReader{p: p, f: f, rows: slices.Clone(f.rows)}
	err = c.collect(f.below > 0)
	// Also after a failure: the cursor belongs where the user left it.
	if rerr := c.restore(); err == nil {
		err = rerr
	}
	if err != nil {
		return field{}, true, err
	}
	all = c.f
	all.above, all.below, all.rows, all.mark = 0, 0, c.rows, f.mark
	for _, r := range all.rows {
		all.columns = max(all.columns, r.width)
	}
	return all, true, nil
}

func (c *codexReader) collect(below bool) error {
	up := func() bool { return c.f.above > 0 }
	if up() {
		for c.f.cursor > 0 {
			if err := c.step(-1); err != nil {
				return err
			}
		}
		for up() {
			if err := c.step(-1); err != nil {
				return err
			}
		}
	}
	if !below {
		return nil
	}
	for c.f.cursor < len(c.f.rows)-1 {
		if err := c.step(1); err != nil {
			return err
		}
	}
	for c.f.below > 0 {
		if err := c.step(1); err != nil {
			return err
		}
	}
	return nil
}

func (c *codexReader) restore() error {
	for c.moved != 0 {
		dir := 1
		if c.moved > 0 {
			dir = -1
		}
		if err := c.step(dir); err != nil {
			// The rest at once, the number of rows is known.
			key, n := keyUp, c.moved
			if dir > 0 {
				key, n = keyDown, -c.moved
			}
			if n > 0 {
				if kerr := c.p.Keys(strings.Repeat(key, n)); kerr != nil {
					return kerr
				}
			}
			c.moved = 0
			return err
		}
	}
	return nil
}

// step moves the cursor by one row, 1 down or -1 up, and takes what comes into
// view.
func (c *codexReader) step(dir int) error {
	old, n := c.f, len(c.f.rows)
	edge, key := 0, keyUp
	if dir > 0 {
		edge, key = n-1, keyDown
	}
	scrolls := old.cursor == edge
	if err := c.p.Keys(key); err != nil {
		return err
	}
	c.moved += dir
	now, err := c.await(key, func(g field) bool {
		if len(g.rows) != n {
			return false
		}
		if !scrolls {
			return g.cursor == old.cursor+dir && g.equal(old)
		}
		return g.cursor == edge && !g.equal(old) && shifted(old.rows, g.rows, dir)
	})
	if err != nil {
		if err == ErrBusy {
			c.moved -= dir // the list has taken the key
		}
		if err == ErrUnsettled && scrolls && alike(old.rows) {
			return ErrAmbiguous
		}
		return err
	}
	c.f = now
	if !scrolls {
		return nil
	}
	return c.collectRow(dir)
}

// collectRow takes the row that has scrolled into view.
func (c *codexReader) collectRow(dir int) error {
	now, n := c.f, len(c.f.rows)
	if c.top += dir; c.top < 0 {
		c.rows, c.top = append([]row{now.rows[0]}, c.rows...), 0
	} else if c.top+n > len(c.rows) {
		c.rows = append(c.rows, now.rows[n-1])
	}
	if !slices.Equal(c.rows[c.top:c.top+n], now.rows) {
		return ErrUnsettled
	}
	return nil
}

// await returns the first field that done accepts after key.
func (c *codexReader) await(key string, done func(field) bool) (field, error) {
	l := listCloser{p: c.p, key: key, hidden: c.f.space < listRoom && !alike(c.f.rows) && c.f.inName()}
	for start := time.Now(); time.Since(start) < reactTime; {
		s, err := c.p.Screen()
		if err != nil {
			return field{}, err
		}
		f, problem := parse(s, Codex)
		if problem == nil && !f.menu && done(f) {
			return f, nil
		}
		if err := l.act(f, time.Since(start)); err != nil {
			return field{}, err
		}
		if err := c.p.Wait(quiet); err != nil {
			return field{}, err
		}
	}
	if l.held {
		return field{}, ErrBusy
	}
	return field{}, ErrUnsettled
}

// listCloser closes the list that opens when the cursor comes to a "$name" or
// "@file" and takes the arrow keys. Codex does not draw it if there is no room.
// Then only the key without effect tells of it: the list is closed and the key
// sent again, unless rows are so alike that the effect cannot be seen.
//
// Escape without a list would interrupt an agent at work, and an agent that is
// only slow looks the same. So unless the list is certainly there, escape is
// sent to an agent at rest only.
type listCloser struct {
	p             Pane
	key           string // the one that may have been taken
	hidden        bool   // there may be a list that is not to be seen
	closed, again bool
	held          bool // a list may be there, but the agent is not at rest
}

// act sends what is due, given the field in view and how long the key has had
// no effect.
func (l *listCloser) act(f field, waited time.Duration) error {
	switch {
	case !l.closed && (f.menu || l.hidden && waited >= ignored):
		if !f.listed && !l.p.Idle() {
			l.held = true
			return nil
		}
		l.closed, l.again = true, !f.menu
		return l.p.Keys(keyEscape)
	case l.again && waited >= 2*ignored:
		l.again = false
		return l.p.Keys(l.key)
	}
	return nil
}

// inName reports whether the cursor is in or right after a "$name" or "@file".
func (f field) inName() bool {
	x := 0
	for _, word := range strings.Split(f.rows[f.cursor].text, " ") {
		end := x + ansi.StringWidth(word)
		if f.column >= x && f.column <= end {
			return strings.HasPrefix(word, "$") || strings.HasPrefix(word, "@")
		}
		x = end + 1
	}
	return false
}

// shifted reports whether now is old scrolled by one row towards dir.
func shifted(old, now []row, dir int) bool {
	if dir < 0 {
		old, now = now, old
	}
	return slices.Equal(old[1:], now[:len(now)-1])
}

func alike(rows []row) bool {
	return !slices.ContainsFunc(rows, func(r row) bool { return r != rows[0] })
}
