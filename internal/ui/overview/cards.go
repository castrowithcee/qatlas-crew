package overview

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// leastCard is the least width of a card, with its mark and the gap after it.
	leastCard = 36
	cardGap   = 2
	mostBar   = 30
)

// cards adds the entries side by side, as many as width holds.
func (a *Area) cards(out []listLine, p *place, entries []entry, width int, focused bool) []listLine {
	across := max(width/leastCard, 1)
	for len(entries) > 0 {
		row := entries[:min(across, len(entries))]
		entries = entries[len(row):]
		out = a.cardRow(out, p, row, width/across, focused)
		if len(entries) > 0 {
			out = append(out, plain(""))
		}
	}
	return out
}

// cardRow adds the lines of the cards of row, each wide cells.
func (a *Area) cardRow(out []listLine, p *place, row []entry, wide int, focused bool) []listLine {
	var hits []hit
	first, height := len(a.items), 0
	for i, e := range row {
		hits = append(hits, hit{i * wide, i*wide + wide - cardGap, len(a.items)})
		a.items = append(a.items, target{repo: e.repo})
		height = max(height, cardHeight(e))
	}
	var drawn [][]string // once one of the lines shows
	for y := range height {
		out = append(out, listLine{hits: hits, draw: func() string {
			if drawn == nil {
				for i, e := range row {
					drawn = append(drawn, a.card(p, e, wide-cardGap, first+i == p.sel, focused))
				}
			}
			var b strings.Builder
			for _, card := range drawn {
				text := ""
				if y < len(card) {
					text = card[y]
				}
				b.WriteString(fit(text, wide, false))
			}
			return strings.TrimRight(b.String(), " ")
		}})
	}
	return out
}

func cardHeight(e entry) int {
	if d := e.data(); d != nil {
		return 4 + len(d.Worktrees)
	}
	return 2
}

// card is what one repository says in width cells, the first two of which are for the mark.
func (a *Area) card(p *place, e entry, width int, selected, focused bool) []string {
	hint := func(s string) string { return a.styles.Render(tui.StyleHint, s) }
	name := a.styles.Render(tui.StyleTitle, tui.Escape(p.displayName(e)))
	mark := "  "
	if selected {
		mark = "> "
		if focused {
			name = a.styles.Render(tui.StyleActiveRow, ansi.Strip(name))
		}
	}
	d := e.data()
	if d != nil {
		name += " " + hint(branchText(d.Tree))
	}
	lines := []string{name}
	switch {
	case e.r != nil && e.r.err != "":
		lines = append(lines, a.styles.Render(tui.StyleWarn, tui.Escape("Could not read: "+e.r.err)))
	case d == nil:
		lines = append(lines, hint("Loading…"))
	default:
		bar, legend := a.cardCode(e.r, width-2)
		lines = append(lines, a.cardState(d), bar, legend)
		for _, w := range d.Worktrees {
			text := "└ " + look.BaseName(w.Path) + " · " + standing(w.Tree)
			if w.Error != "" {
				text = "└ " + look.BaseName(w.Path) + " · could not read: " + w.Error
			}
			lines = append(lines, hint(tui.Escape(text)))
		}
	}
	for i := range lines {
		lead := "  "
		if i == 0 {
			lead = mark
		}
		lines[i] = ansi.Truncate(lead+lines[i], width, "…")
	}
	return lines
}

// cardState is how the repository stands, on one line.
func (a *Area) cardState(d *api.OverviewRepo) string {
	changes := a.changesText(d.Tree)
	if n := d.Tree.Changes; n > 0 {
		changes = a.styles.Render(tui.StyleWarn, count(n, "change", "changes"))
	}
	text := changes + "  " + a.remoteText(d.Tree)
	if len(d.Recent) > 0 {
		text += "  " + a.styles.Render(tui.StyleHint, a.age(d.Recent[0].When)+" ago")
	}
	return text
}

// cardCode are the bar of the languages and their names, or why there are none.
func (a *Area) cardCode(r *row, width int) (bar, legend string) {
	bar, lines := a.codeColumns(r, min(width, mostBar))
	if lines == "" {
		return bar, ""
	}
	parts := []string{lines + " lines"}
	for _, s := range shares(r.code, 3) {
		parts = append(parts, tui.Escape(s.name)+" "+percentText(s.percent))
	}
	return bar, a.styles.Render(tui.StyleHint, strings.Join(parts, "  "))
}
