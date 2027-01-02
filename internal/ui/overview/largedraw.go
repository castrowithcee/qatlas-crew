package overview

import (
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// largeMark is the width of the box before a row.
	largeMark    = 3
	largeLines   = 7
	largeBranch  = 10
	largeChars   = 10
	largeNarrow  = 8
	largeTokens  = 8
	largeChanges = 8
)

// largeColumn is a column of numbers. order is that of its title.
type largeColumn struct {
	title        string
	width, order int
}

// largeColumns are the columns of numbers, without tokens and changes where there is no room for them.
func largeColumns(v *largeView, width int) []largeColumn {
	wide := width >= allColumns && !look.Narrow
	lines := largeColumn{"Lines", largeLines, byLines}
	if v.fn {
		return []largeColumn{lines, {"Branches", largeBranch, bySize}}
	}
	if !wide {
		return []largeColumn{lines, {"Chars", largeNarrow, bySize}}
	}
	return []largeColumn{lines, {"Chars", largeChars, bySize}, {"Tokens", largeTokens, bySize},
		{"30 days", largeChanges, byChanges}}
}

// largePage draws the page of large files: the views and actions, the titles, the entries and their sum.
func (a *Area) largePage(p *place, width, height int, focused bool) string {
	v := p.large
	head, keys := look.Head(a.iconStyles(), width, a.largeActions(), func(room int) []string {
		return a.largeHead(p, v, room)
	})
	a.keys = append(a.keys, keys...)
	note := a.largeNote(v)
	list := v.shown()
	var out []string
	if note == "" {
		out = append(head, a.largeTitles(v, width, len(head), len(v.picked(list)), len(list)))
	} else {
		out = head
	}
	a.bodyY = len(out)
	foot := a.largeFoot(v, list, width)
	room := max(height-a.bodyY-len(foot), 0)
	if note != "" {
		out = append(out, note)
	} else {
		out = append(out, a.largeRows(v, list, width, room, focused)...)
	}
	rest := max(height-len(foot), 0)
	for len(out) < rest {
		out = append(out, "")
	}
	out = append(out[:min(len(out), rest)], foot...)
	return strings.Join(out[:max(min(len(out), height), 0)], "\n")
}

// largeHead is the way back, the name and the views, on as many lines as they take.
func (a *Area) largeHead(p *place, v *largeView, width int) []string {
	back := "‹ " + tui.Escape(look.RepoName(p.root, v.repo))
	parts := []struct{ id, text string }{
		{spotBack, a.styles.Render(tui.StyleActive, ansi.Truncate(back, max(width-2, 0), "…"))},
		{"", a.styles.Render(tui.StyleTitle, largeName)},
	}
	if d := v.data; d != nil && !d.Off {
		files, every := d.Files, d.AllFiles
		if v.fn {
			every = d.AllFunctions
		}
		for i, c := range []struct {
			name string
			n    int
		}{{"files", files}, {"functions", d.Functions}, {"all", every}} {
			mark, style := "○ ", tui.StyleHint
			if i == v.view {
				mark, style = "● ", tui.StyleActive
			}
			parts = append(parts, struct{ id, text string }{spotLargeView + strconv.Itoa(i),
				a.styles.Render(style, mark+c.name+" "+strconv.Itoa(c.n))})
		}
	}
	var lines []string
	line, x := "  ", 2
	for _, part := range parts {
		w := ansi.StringWidth(part.text)
		if x > 2 && x+2+w > width {
			lines, line, x = append(lines, line), "  ", 2
		}
		if x > 2 {
			line, x = line+"  ", x+2
		}
		if part.id != "" {
			a.spots = append(a.spots, spot{tui.Rect{X: x, Y: len(lines), Width: w, Height: 1}, part.id})
		}
		line, x = line+part.text, x+w
	}
	return append(lines, line)
}

const largeName = "Large files"

// largeNote is the line in place of the list, "" where there is one.
func (a *Area) largeNote(v *largeView) string {
	note := func(style tui.TextStyle, text string) string {
		return ansi.Truncate("  "+a.styles.Render(style, tui.Escape(text)), a.width, "…")
	}
	switch {
	case !a.client.Can(proto.CapLargeFiles):
		return note(tui.StyleWarn, "Large files need a newer version of qcrew.")
	case v.none:
		return note(tui.StyleHint, "Open a repository first.")
	case v.err != "":
		return note(tui.StyleWarn, "Could not measure: "+v.err)
	case v.data != nil && v.data.Off:
		return note(tui.StyleHint, "Switched off for this project.")
	case !v.usable():
		return note(tui.StyleHint, "Measuring…")
	case len(v.shown()) > 0:
		return ""
	case v.view == viewEvery:
		return note(tui.StyleHint, "Nothing was measured.")
	}
	sign := a.iconStyles().Icon(icons.Check)
	if sign != "" {
		sign += " "
	}
	return "  " + a.styles.Render(tui.StyleOK, ansi.Truncate(sign+"Nothing is over its limit.", max(a.width-2, 0), "…"))
}

// largeNameWidth is what the columns leave to the name.
func largeNameWidth(cols []largeColumn, width int) int {
	for _, c := range cols {
		width -= c.width + 1
	}
	return max(width-largeMark, 0)
}

func (a *Area) largeTitles(v *largeView, width, y, picked, n int) string {
	cols := largeColumns(v, width)
	box := "□"
	if n > 0 && picked == n {
		box = "■"
	}
	a.spots = append(a.spots, spot{tui.Rect{X: 1, Y: y, Width: 1, Height: 1}, spotLargeAll})
	title := func(text string, order, x, w int, right bool) string {
		style := tui.StyleHint
		// Tokens sort as the characters they are estimated from, which have the mark.
		if order == v.by && text != "Tokens" {
			style, text = tui.StyleActive, text+"▾"
		}
		text = fit(a.styles.Render(style, text), w, right)
		a.spots = append(a.spots, spot{tui.Rect{X: x, Y: y, Width: w, Height: 1}, spotLargeSort + strconv.Itoa(order)})
		return text
	}
	name := "File"
	if v.fn {
		name = "Function"
	}
	w := largeNameWidth(cols, width)
	line := " " + a.styles.Render(tui.StyleActive, box) + " " + title(name, byName, largeMark, w, false)
	x := largeMark + w
	for _, c := range cols {
		line += " " + title(c.title, c.order, x+1, c.width, true)
		x += c.width + 1
	}
	return ansi.Truncate(line, width, "…")
}

// largeRows is the part of the entries that shows, with the mark of the selection and the scrollbar.
func (a *Area) largeRows(v *largeView, list []api.OverviewLargeEntry, width, room int, focused bool) []string {
	// The selection stays on its entry when the list has changed.
	if i := slices.IndexFunc(list, func(e api.OverviewLargeEntry) bool { return largeID(e) == v.curID }); i >= 0 {
		v.cur = i
	}
	v.cur = max(min(v.cur, len(list)-1), 0)
	if a.at.reveal {
		a.at.reveal = false
		v.top = min(max(v.top, v.cur-room+1), v.cur)
	}
	v.top = max(min(v.top, len(list)-room), 0)
	if v.cur < len(list) {
		v.curID = largeID(list[v.cur])
	}
	a.bar = look.Scrollbar{Total: len(list), Height: room, Top: v.top}
	body := width
	if a.bar.Shown() {
		body--
	}
	for range list {
		a.items = append(a.items, target{})
	}
	cols := largeColumns(v, body)
	var out []string
	for i := v.top; i < min(v.top+room, len(list)); i++ {
		a.hits = append(a.hits, []hit{{0, body, i}})
		a.noteLimits(cols, list[i], body, a.bodyY+i-v.top)
		text := a.largeRow(v, cols, list[i], body)
		if i == v.cur {
			text = look.Fill(text, body, focused)
		}
		if a.bar.Shown() {
			text = pad(text, body) + a.bar.Cell(a.styles, i-v.top)
		}
		out = append(out, text)
	}
	return out
}

func (a *Area) largeRow(v *largeView, cols []largeColumn, e api.OverviewLargeEntry, width int) string {
	box := "□"
	if v.checked[largeID(e)] {
		box = "■"
	}
	name, dir := look.BaseName(e.Path), ""
	if i := strings.LastIndexByte(e.Path, '/'); i >= 0 {
		dir = e.Path[:i+1]
	}
	if e.Function != "" {
		name, dir = e.Function, e.Path
	}
	sign := a.iconStyles().Icon(look.FileIcon(e.Path))
	if len(e.Over) > 0 {
		if sign = a.iconStyles().Icon(icons.Warning); sign != "" {
			sign = a.styles.Render(tui.StyleWarn, sign)
		}
	}
	if sign != "" {
		sign += " "
	}
	text := sign + a.styles.Render(tui.StyleTitle, tui.Escape(name)) + "  " + a.styles.Render(tui.StyleHint, tui.Escape(dir))
	line := " " + a.styles.Render(tui.StyleActive, box) + " " + fit(text, largeNameWidth(cols, width), false)
	for _, c := range cols {
		line += " " + fit(a.largeValue(e, c), c.width, true)
	}
	return ansi.Truncate(line, width, "…")
}

// noteLimits keeps the tooltips of the numbers of the row drawn at line y, which have a limit each.
func (a *Area) noteLimits(cols []largeColumn, e api.OverviewLargeEntry, width, y int) {
	x := largeMark + largeNameWidth(cols, width)
	for _, c := range cols {
		limit, known := e.MaxLines, true
		switch c.title {
		case "Chars":
			limit = e.MaxChars
		case "Branches":
			limit = e.MaxComplexity
		case "Tokens", "30 days":
			known = false
		}
		if known && x+1+c.width <= width {
			text := "No limit"
			if limit > 0 {
				text = "Limit " + grouped(limit)
			}
			a.limits = append(a.limits, spot{tui.Rect{X: x + 1, Y: y, Width: c.width, Height: 1}, text})
		}
		x += c.width + 1
	}
}

// largeChangesMany is from how many changes in 30 days on the number stands out.
const largeChangesMany = 14

// largeValue is a number of an entry, in the color of a warning where it is over its limit.
func (a *Area) largeValue(e api.OverviewLargeEntry, c largeColumn) string {
	value, limit, style := e.Lines, e.MaxLines, tui.StyleText
	switch c.title {
	case "Chars":
		value, limit = e.Chars, e.MaxChars
	case "Branches":
		value, limit = e.Complexity, e.MaxComplexity
	case "Tokens":
		return a.styles.Render(tui.StyleHint, "~"+short(e.Tokens))
	case "30 days":
		if e.Changes > largeChangesMany {
			return a.styles.Element(tui.ElementOrange).Render(strconv.Itoa(e.Changes) + "×")
		}
		return a.styles.Render(tui.StyleHint, strconv.Itoa(e.Changes)+"×")
	}
	if limit > 0 && value > limit {
		style = tui.StyleWarn
	}
	return a.styles.Render(style, grouped(value))
}

// largeFoot sums up the checked entries, or else all that show, on as many lines as that takes.
func (a *Area) largeFoot(v *largeView, list []api.OverviewLargeEntry, width int) []string {
	if !v.usable() || len(list) == 0 {
		return []string{""}
	}
	kind := " files"
	if v.fn {
		kind = " functions"
	}
	what := strconv.Itoa(len(list)) + kind
	if picked := v.picked(list); picked != nil {
		what, list = strconv.Itoa(len(picked))+" selected", picked
	}
	lines, chars, tokens := 0, 0, 0
	for _, e := range list {
		lines, chars, tokens = lines+e.Lines, chars+e.Chars, tokens+e.Tokens
	}
	text := what + "  " + grouped(lines) + " lines"
	if !v.fn {
		text += "  " + short(chars) + " chars  ~" + short(tokens) + " tokens"
	}
	if v.data.Truncated {
		text += "  (not all are listed)"
	}
	var out []string
	for _, line := range strings.Split(ansi.Wordwrap(text, max(width-2, 1), ""), "\n") {
		out = append(out, ansi.Truncate("  "+a.styles.Render(tui.StyleHint, strings.TrimSpace(line)), width, "…"))
	}
	return out
}

// grouped is n with its thousands apart.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// menuOfRow opens the menu of the selected row at its line.
func (a *Area) menuOfRow() {
	v := a.at.large
	if y := v.cur - v.top; y >= 0 && y < len(a.hits) {
		a.host.OpenMenu(largeMark+2, a.bodyY+y, a.largeChoices(v.cur))
	}
}
