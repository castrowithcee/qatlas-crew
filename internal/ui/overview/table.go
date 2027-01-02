package overview

import (
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// allColumns is the least width that holds more than name, branch, changes and remote.
	allColumns = 66
	// withRemote is the least width of a narrower table that keeps the remote beside the branch.
	withRemote = 52
	colChanges = 8
	colRemote  = 7
	colLines   = 6
	colLast    = 4
	colGap     = 2
	mostBranch = 28
	mostLangs  = 20
)

// columns are the widths of the table, zero for what a narrow one leaves out.
type columns struct{ name, branch, remote, langs, lines, last int }

func columnsOf(width int) columns {
	rest := width - 2 - colChanges - colRemote - 2*colGap // 2 for the mark
	if width < allColumns {
		if look.Narrow {
			return columns{name: max(rest, 0), remote: colRemote}
		}
		remote := colRemote
		if width < withRemote {
			remote, rest = 0, rest+colRemote+colGap
		}
		rest = max(rest-colGap, 0)
		branch := rest / 2
		return columns{name: rest - branch, branch: branch, remote: remote}
	}
	rest -= colLines + colLast + 4*colGap
	langs := min(mostLangs, max(rest/4, len("Languages")))
	branch := min(mostBranch, (rest-langs)*2/5)
	return columns{name: rest - langs - branch, branch: branch, remote: colRemote, langs: langs, lines: colLines, last: colLast}
}

// fit is text, which is drawn already, cut or filled to width cells, on the right with right.
func fit(text string, width int, right bool) string {
	text = ansi.Truncate(text, width, "…")
	room := strings.Repeat(" ", max(width-ansi.StringWidth(text), 0))
	if right {
		return room + text
	}
	return text + room
}

// beside is name with sign behind it in width cells, the name being cut and the sign staying.
func beside(name, sign string, width int) string {
	return ansi.Truncate(name, max(width-ansi.StringWidth(sign)-2, 0), "…") + "  " + sign
}

// tableCells are what the columns of a row hold.
type tableCells struct{ name, branch, changes, remote, langs, lines, last string }

// join puts the columns that are there side by side.
func (c columns) join(t tableCells) string {
	parts := []string{fit(t.name, c.name, false)}
	if c.branch > 0 {
		parts = append(parts, fit(t.branch, c.branch, false))
	}
	parts = append(parts, fit(t.changes, colChanges, false))
	if c.remote > 0 {
		parts = append(parts, fit(t.remote, c.remote, false))
	}
	if c.langs > 0 {
		parts = append(parts, fit(t.langs, c.langs, false), fit(t.lines, c.lines, true), fit(t.last, c.last, true))
	}
	return strings.Join(parts, strings.Repeat(" ", colGap))
}

// titles is the line of column titles at line y, some of which sort.
func (a *Area) titles(p *place, width, y int) string {
	c := columnsOf(width)
	title := func(order, x, w int) string {
		a.spots = append(a.spots, spot{tui.Rect{X: x, Y: y, Width: w, Height: 1}, spotBy + strconv.Itoa(order)})
		if order == p.order {
			return a.styles.Render(tui.StyleActive, sortNames[order]+"▾")
		}
		return a.styles.Render(tui.StyleHint, sortNames[order])
	}
	hint := func(s string) string { return a.styles.Render(tui.StyleHint, s) }
	t := tableCells{branch: hint("Branch"), remote: hint("Remote"), langs: hint("Languages"), last: hint("Last")}
	x := 2
	t.name = title(orderName, x, c.name)
	x += c.name + colGap
	if c.branch > 0 {
		x += c.branch + colGap
	}
	t.changes = title(orderChanges, x, colChanges)
	x += colChanges + colGap + c.remote + colGap + c.langs + colGap
	if c.lines > 0 {
		t.lines = title(orderLines, x, c.lines)
	}
	return "  " + c.join(t)
}

// table adds a row for each entry and one for each of its working trees.
func (a *Area) table(out []listLine, p *place, entries []entry, width int, focused bool) []listLine {
	c := columnsOf(width)
	for _, e := range entries {
		out = append(out, a.tableLine(p, e.repo, width, focused, func() string { return a.tableRow(p, c, e) }))
		d := e.data()
		if d == nil {
			continue
		}
		for _, w := range d.Worktrees {
			open := e.repo
			if w.Inside {
				open = w.Repo
			}
			out = append(out, a.tableLine(p, open, width, focused, func() string { return a.treeRow(c, w) }))
			a.items[len(a.items)-1].tree = w.Path
		}
	}
	return out
}

// tableLine is a row that opens repo.
func (a *Area) tableLine(p *place, repo string, width int, focused bool, draw func() string) listLine {
	i := len(a.items)
	a.items = append(a.items, target{repo: repo})
	return listLine{hits: []hit{{0, width, i}}, draw: func() string {
		text := ansi.Truncate("  "+draw(), width, "…")
		if i == p.sel {
			text = look.Fill(text, width, focused)
		}
		return text
	}}
}

// displayName is the name of e in a list that does or does not show the folders as groups.
func (p *place) displayName(e entry) string {
	name := e.name
	if p.order != orderName && e.dir != "" {
		name = e.dir + "/" + name
	}
	if d := e.data(); d != nil && d.Linked {
		name += " (worktree)"
	}
	return name
}

func (a *Area) changesText(t api.OverviewTree) string {
	if t.Changes > 0 {
		return a.styles.Render(tui.StyleWarn, strconv.Itoa(t.Changes))
	}
	return a.styles.Render(tui.StyleOK, "clean")
}

// remoteText is what is to push and pull, "=" for nothing, and a word where there is nothing to compare with.
func (a *Area) remoteText(t api.OverviewTree) string {
	switch {
	case t.Unborn || t.Upstream == "":
		return a.styles.Render(tui.StyleHint, "none")
	case t.Gone:
		return a.styles.Render(tui.StyleWarn, "gone")
	case t.Ahead == 0 && t.Behind == 0:
		return a.styles.Render(tui.StyleHint, "=")
	}
	var parts []string
	if t.Ahead > 0 {
		parts = append(parts, a.styles.Render(tui.StyleOK, "↑"+strconv.Itoa(t.Ahead)))
	}
	if t.Behind > 0 {
		parts = append(parts, a.styles.Render(tui.StyleFail, "↓"+strconv.Itoa(t.Behind)))
	}
	return strings.Join(parts, " ")
}

func branchText(t api.OverviewTree) string {
	if t.Detached {
		return "@" + tui.Escape(t.Branch)
	}
	return tui.Escape(t.Branch)
}

// codeColumns are the bar and the number of lines of a repository, lines empty while there is no number.
func (a *Area) codeColumns(r *row, width int) (bar, lines string) {
	switch c := r.code; {
	case r.head() == "":
		return "", ""
	case r.codeErr:
		return a.styles.Render(tui.StyleWarn, "not counted"), ""
	case c == nil:
		return a.styles.Render(tui.StyleHint, "counting…"), ""
	default:
		lines = short(c.Lines)
		if c.Incomplete {
			lines = "~" + lines
		}
		var percents []int
		for _, s := range shares(c, shownBars) {
			percents = append(percents, s.percent)
		}
		return look.Stack(percents, width), lines
	}
}

func (a *Area) tableRow(p *place, c columns, e entry) string {
	name := a.styles.Render(tui.StyleTitle, tui.Escape(p.displayName(e)))
	d := e.data()
	if sign := a.warning(p, e.repo); sign != "" && d != nil {
		name = beside(name, sign, c.name)
	}
	switch {
	case e.r != nil && e.r.err != "":
		// The reason may take the other columns, in a narrow table most of that of the name too.
		return fit(name, min(c.name, max(ansi.StringWidth(name), 12)), false) + "  " + a.styles.Render(tui.StyleWarn, tui.Escape("Could not read: "+e.r.err))
	case d == nil:
		return fit(name, c.name, false) + "  " + a.styles.Render(tui.StyleHint, "Loading…")
	}
	t := tableCells{name: name, branch: a.styles.Render(tui.StyleHint, branchText(d.Tree)),
		changes: a.changesText(d.Tree), remote: a.remoteText(d.Tree)}
	if c.langs > 0 {
		t.langs, t.lines = a.codeColumns(e.r, c.langs)
		if len(d.Recent) > 0 {
			t.last = a.styles.Render(tui.StyleHint, a.age(d.Recent[0].When))
		}
	}
	return c.join(t)
}

// treeRow is a linked working tree below its repository.
func (a *Area) treeRow(c columns, w api.OverviewWorktree) string {
	name := a.styles.Render(tui.StyleHint, "└ worktree "+tui.Escape(look.BaseName(w.Path)))
	if w.Error != "" {
		return fit(name, c.name, false) + "  " + a.styles.Render(tui.StyleWarn, tui.Escape("could not read: "+w.Error))
	}
	return c.join(tableCells{name: name, branch: a.styles.Render(tui.StyleHint, branchText(w.Tree)),
		changes: a.changesText(w.Tree), remote: a.remoteText(w.Tree)})
}
