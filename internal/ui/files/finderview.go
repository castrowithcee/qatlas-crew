package files

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The targets of the search, besides the buttons.
const (
	findPrefix  = "find:"
	findQuery   = findPrefix + "query"
	findStart   = findPrefix + "start"
	findHere    = findPrefix + "here"
	findMachine = findPrefix + "machine"
	findNames   = findPrefix + "names"
	findText    = findPrefix + "text"
	findRegexp  = findPrefix + "regexp"
	findRowItem = findPrefix + "row:"

	startLabel = "Start in "
	regexpTip  = "Search with a regular expression"
)

// segment is a switch below the field, with no item for a line between them.
type segment struct {
	text, item string
	on         bool // it has the keyboard
}

func (a *Area) viewFind(g *page, p *place, focused bool) (cursor *tea.Cursor) {
	f := p.finder
	a.headed(g, a.headButtons(), func(room int) (string, []tui.Target) {
		back, targets := a.back("Files", room)
		return back + a.styles.Render(tui.StyleTitle, a.styles.Truncate("Find", max(room-lipgloss.Width(back), 0))), targets
	})
	height := look.SearchRows(g.height)
	hint := "Find name"
	if f.content {
		hint = "Find text"
	}
	typing := focused && f.focus == onQuery
	rows, x, y := look.SearchBox(a.iconStyles(), &f.query, hint, g.width, height, typing)
	if typing {
		cursor = tea.NewCursor(x, len(g.lines)+y)
	}
	a.searchBox = tui.Rect{Y: len(g.lines), Width: g.width, Height: height}
	g.targets = append(g.targets, tui.Target{Item: findQuery, Rect: a.searchBox})
	g.lines = append(g.lines, rows...)
	a.findSwitches(g, f, focused)
	if !f.machine {
		if c := a.findStartLine(g, f, focused); c != nil {
			cursor = c
		}
	}
	a.findNotes(g, f)
	a.findState(g, f)
	a.findRows(g, f, focused)
	return cursor
}

func radio(on bool, label string) string {
	if on {
		return "● " + label
	}
	return "○ " + label
}

// findSwitches draws the switches, which go on in the next line where one has no room.
func (a *Area) findSwitches(g *page, f *finder, focused bool) {
	box := "□ Regex"
	if f.regexp {
		box = "■ Regex"
	}
	at := func(want findFocus) bool { return focused && f.focus == want }
	all := []segment{
		{radio(!f.machine, "In this folder"), findHere, at(onScope) && !f.machine},
		{radio(f.machine, "Whole machine"), findMachine, at(onScope) && f.machine},
		{"│", "", false},
		{radio(!f.content, "Names"), findNames, at(onKind) && !f.content},
		{radio(f.content, "Text in files"), findText, at(onKind) && f.content},
		{"│", "", false},
		{box, findRegexp, at(onRegexp)},
	}
	a.drawSwitches(g, all)
}

// drawSwitches puts the switches into as many lines as they need.
func (a *Area) drawSwitches(g *page, all []segment) {
	var line strings.Builder
	used, selected := 0, look.Current().Selected
	flush := func() {
		g.lines = append(g.lines, line.String())
		line.Reset()
		used = 0
	}
	for _, s := range all {
		w := lipgloss.Width(s.text)
		if used > 0 && used+2+w > g.width {
			flush()
		}
		if used == 0 && s.item == "" {
			continue // a line does not start with a separator
		}
		if used > 0 {
			line.WriteString("  ")
			used += 2
		}
		text := a.styles.Truncate(s.text, g.width)
		if s.item == "" {
			text = a.styles.Render(tui.StyleHint, text)
		} else {
			if s.on {
				text = selected.Styled(text)
			}
			g.targets = append(g.targets, tui.Target{Item: s.item, Rect: tui.Rect{X: used, Y: len(g.lines), Width: w, Height: 1}})
		}
		line.WriteString(text)
		used += w
	}
	if used > 0 {
		flush()
	}
}

// findStartLine draws the folder the search starts in.
func (a *Area) findStartLine(g *page, f *finder, focused bool) *tea.Cursor {
	focused = focused && f.focus == onStart
	x := lipgloss.Width(startLabel)
	text, column := look.Field(&f.start, max(g.width-x, 1), focused, a.styles, tui.StyleText)
	y := len(g.lines)
	g.targets = append(g.targets, tui.Target{Item: findStart, Rect: tui.Rect{Y: y, Width: g.width, Height: 1}})
	g.lines = append(g.lines, a.styles.Render(tui.StyleHint, startLabel)+text)
	if focused {
		return tea.NewCursor(x+column, y)
	}
	return nil
}

func (g *page) message(a *Area, level look.Level, text string) {
	g.lines = append(g.lines, level.Lines(a.iconStyles(), text, g.width)...)
}

// findNotes are what keeps the search from running, and hints about it.
func (a *Area) findNotes(g *page, f *finder) {
	query := f.query.String()
	switch {
	case f.run != nil && f.run.invalid:
		g.message(a, look.LevelWarning, "This is not a valid regular expression")
	case f.bad != "":
		g.message(a, look.LevelWarning, f.bad)
	case f.run != nil && f.run.failed == noSuchFolder && !f.machine:
		g.message(a, look.LevelWarning, f.applied+" is no folder")
	case f.run != nil && f.run.failed != "":
		g.message(a, look.LevelWarning, "Could not search: "+f.run.failed)
	case !f.content && !f.regexp && !strings.Contains(query, "*"):
		g.message(a, look.LevelHint, "* stands for any characters, such as *Abrechnung*25*.pdf")
	}
	if f.content && f.machine && f.waits() {
		g.message(a, look.LevelHint, "This can take long. Enter starts it.")
	}
}

// thousands writes n with a comma before every three digits.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// findState says how far the search is and what it left out.
func (a *Area) findState(g *page, f *finder) {
	r := f.run
	if r == nil || r.invalid || r.failed != "" {
		return
	}
	head := "Searching…"
	switch {
	case r.halted:
		head = "Stopped"
	case r.done:
		head = "Done"
	}
	count := thousands(r.total) + " found"
	if r.done && r.end == api.SearchMatches {
		count = ""
	}
	g.lines = append(g.lines, a.styles.Render(tui.StyleTitle, head)+"  "+count)
	switch {
	case r.end == api.SearchMatches:
		g.message(a, look.LevelWarning, "Stopped at "+thousands(r.limit)+" results. Type more to find less.")
	case r.end != "":
		g.message(a, look.LevelWarning, "Stopped after "+thousands(r.limit)+" entries, more may exist.")
	}
	for _, note := range r.leftOut() {
		g.text(a.styles, tui.StyleHint, note)
	}
}

// leftOut names what the search did not look into.
func (r *findRun) leftOut() (out []string) {
	if len(r.network) > 0 {
		out = append(out, "Network drives left out: "+strings.Join(r.network, ", "))
	}
	if n := len(r.skipped); n > 0 {
		names := strings.Join(r.skipped[:min(n, 3)], ", ")
		if n > 3 {
			names += ", …"
		}
		out = append(out, "Folders left out: "+names)
	}
	if r.unreadable > 0 {
		out = append(out, thousands(r.unreadable)+" not readable")
	}
	if r.large > 0 {
		out = append(out, thousands(r.large)+" files too large to search")
	}
	return out
}

// findRows draws the hits from the row the user is at, with a bar if not all have room.
func (a *Area) findRows(g *page, f *finder, focused bool) {
	rows := f.rows()
	f.height, f.listY, f.listWidth = g.room(), len(g.lines), g.width
	if len(rows) == 0 {
		if r := f.run; r != nil && r.done && r.failed == "" && !r.halted {
			g.text(a.styles, tui.StyleHint, "No match.")
		}
		return
	}
	first, marked := f.first(), f.markedRow()
	bar := look.Scrollbar{Total: len(rows), Height: f.height, Top: first}
	width := g.width
	if bar.Shown() {
		width--
		f.listWidth = width
		a.bars = append(a.bars, ui.Bar{X: width, Y: len(g.lines), Scrollbar: bar, Move: func(top int) { f.scrollTo(top) }})
	}
	for y := range min(f.height, len(rows)-first) {
		i := first + y
		line, _ := a.findRowLine(rows[i], width)
		if i == marked && (focused && f.focus == onHits || f.cursor != "") {
			line = look.Fill(tui.Pad(line, width), width, focused && f.focus == onHits)
		}
		if bar.Shown() {
			line = tui.Pad(line, width) + bar.Cell(a.styles, y)
		}
		g.targets = append(g.targets, tui.Target{Item: findRowItem + strconv.Itoa(i),
			Rect: tui.Rect{Y: len(g.lines), Width: width, Height: 1}})
		g.lines = append(g.lines, line)
	}
	f.markHits(g)
}

// findRowLine draws a row and tells the column its text begins in.
func (a *Area) findRowLine(r findRow, width int) (line string, text int) {
	if r.line >= 0 {
		hit := r.group.lines[r.line]
		number := strconv.FormatInt(hit.Line, 10)
		number = strings.Repeat(" ", max(8-len(number), 1)) + number + "  "
		line = a.styles.Render(tui.StyleHint, number) + markedText(a.styles, hit.Text, hit.Marks)
		return a.styles.Truncate(line, width), lipgloss.Width(number)
	}
	name := r.group.path[strings.LastIndexByte(r.group.path, '/')+1:]
	icon := look.FileIcon(name)
	if r.group.kind == api.FileKindDir {
		icon = look.IconFolder
	}
	glyph := a.iconStyles().Icon(icon)
	if glyph != "" {
		glyph += " "
	}
	line = glyph + tui.Escape(name) + "  " + a.styles.Render(tui.StyleHint, tui.Escape(a.foundPath(r.group, true)))
	return a.styles.Truncate(line, width), lipgloss.Width(glyph)
}

// markedText is the untrusted text of a line, without its indent and with what matches marked.
func markedText(styles tui.Styles, text string, marks [][2]int) string {
	text = strings.ReplaceAll(text, "\t", " ") // one byte for one, the marks stay
	at := len(text) - len(strings.TrimLeft(text, " "))
	var b strings.Builder
	lit := look.Current().Selected
	for _, m := range marks {
		from, to := max(m[0], at), min(m[1], len(text))
		if from >= to {
			continue
		}
		b.WriteString(tui.Escape(text[at:from]))
		b.WriteString(lit.Styled(tui.Escape(text[from:to])))
		at = to
	}
	b.WriteString(tui.Escape(text[at:]))
	return strings.TrimRight(b.String(), " ")
}
