package overview

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// leastCard is the least width of a card, with its frame and the gap after it.
	leastCard = 36
	cardGap   = 2
	cardInset = 2 // before the first card, where the titles of the groups start
	mostBar   = 30
)

// cards adds the entries side by side, as many as width holds.
func (a *Area) cards(out []listLine, p *place, entries []entry, width int, focused bool) []listLine {
	across := max((width-cardInset)/leastCard, 1)
	for len(entries) > 0 {
		row := entries[:min(across, len(entries))]
		entries = entries[len(row):]
		out = a.cardRow(out, p, row, (width-cardInset)/across, focused)
	}
	return out
}

// cardRow adds the lines of the cards of row, each wide cells and as high as the highest one.
func (a *Area) cardRow(out []listLine, p *place, row []entry, wide int, focused bool) []listLine {
	var hits []hit
	first, height := len(a.items), 0
	for i, e := range row {
		hits = append(hits, hit{cardInset + i*wide, cardInset + i*wide + wide - cardGap, len(a.items)})
		a.items = append(a.items, target{repo: e.repo})
		height = max(height, cardHeight(e))
	}
	var drawn [][]string        // once one of the lines shows
	for y := range height + 2 { // the frame
		out = append(out, listLine{hits: hits, draw: func() string {
			if drawn == nil {
				for i, e := range row {
					drawn = append(drawn, a.card(p, e, wide-cardGap, height, first+i == p.sel, focused))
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
			return strings.Repeat(" ", cardInset) + strings.TrimRight(b.String(), " ")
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

// card is what one repository says in height rows within a frame of width cells. The frame of the selected one is in
// the accent while the list has the keyboard.
func (a *Area) card(p *place, e entry, width, height int, selected, focused bool) []string {
	hint := func(s string) string { return a.styles.Render(tui.StyleHint, s) }
	name := a.styles.Render(tui.StyleTitle, tui.Escape(p.displayName(e)))
	d := e.data()
	if d != nil {
		name += " " + hint(branchText(d.Tree))
		if sign := a.warning(p, e.repo); sign != "" {
			name = beside(name, sign, width-4)
		}
	}
	lines := []string{name}
	switch {
	case e.r != nil && e.r.err != "":
		lines = append(lines, a.styles.Render(tui.StyleWarn, tui.Escape("Could not read: "+e.r.err)))
	case d == nil:
		lines = append(lines, hint("Loading…"))
	default:
		bar, legend := a.cardCode(e.r, width-4)
		lines = append(lines, a.cardState(d), bar, legend)
		for _, w := range d.Worktrees {
			text := "└ " + look.BaseName(w.Path) + " · " + standing(w.Tree)
			if w.Error != "" {
				text = "└ " + look.BaseName(w.Path) + " · could not read: " + w.Error
			}
			lines = append(lines, hint(tui.Escape(text)))
		}
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	frame := tui.StyleBorder
	switch {
	case selected && focused:
		frame = tui.StyleActive
	case selected:
		frame = tui.StyleTitle
	}
	return look.Framed(a.styles, frame, width, lines)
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
