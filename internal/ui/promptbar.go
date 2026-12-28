package ui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	promptUndo   = "undo"
	promptRedo   = "redo"
	promptSearch = "search"

	// promptTitleCells stay for the title, which is also where a window is held, beside the buttons in the upper line.
	promptTitleCells = 16
)

// promptActions are the buttons above the text: those of the editor, then the layouts there is room for.
func (m *Model) promptActions(w *promptWindow, place promptPlace) (out []look.Button) {
	styles := m.iconStyles()
	add := func(id, label string, accent bool) {
		out = append(out, look.Button{ID: id, Label: look.Labeled(styles, label), Accent: accent})
	}
	if w.editor != nil {
		add(promptUndo, "Undo", false)
		add(promptRedo, "Redo", false)
		add(promptSearch, "Search", false)
		add(promptCopy, "Copy all", false)
	}
	if len(place.fits) < 2 {
		return out
	}
	for _, c := range promptLayouts() {
		if as := c.value.(string); slices.Contains(place.fits, as) {
			add(promptMove+as, strings.ToUpper(c.label[:1])+c.label[1:], as == place.as)
		}
	}
	return out
}

// actions puts the buttons into the upper line of the window. Where they leave no room for the title there, it
// returns the rows to draw above the text instead, in which "Copy all" is short, the icon copyIcon, if that saves a row.
func (p *promptPage) actions(buttons []look.Button, copyIcon string) (rows []string, targets []tui.Target) {
	if len(buttons) == 0 {
		return nil, nil
	}
	lines, at := look.Buttons(look.Styles(), 1<<16, buttons)
	width := lipgloss.Width(lines[0])
	if p.framed() && width <= p.box.Width-closeCells-1-promptTitleCells {
		p.headAt = Rect{p.box.X + p.box.Width - closeCells - 1 - width, p.box.Y, width, 1}
		p.head = lines[0]
		p.targets = append(p.targets, tui.OffsetTargets(at, p.headAt.X, p.box.Y)...)
		return nil, nil
	}
	rows, targets = look.Buttons(look.Styles(), max(p.inner.Width, 1), buttons)
	if i := slices.IndexFunc(buttons, func(b look.Button) bool { return b.ID == promptCopy }); len(rows) > 1 && i >= 0 {
		short := slices.Clone(buttons)
		short[i].Label = copyIcon
		rows, targets = look.Buttons(look.Styles(), max(p.inner.Width, 1), short)
	}
	return rows, targets
}

// promptNeeds are the rows a window of that width needs for both of its bars, what it says and two rows of text.
func (m *Model) promptNeeds(w *promptWindow, width int) int {
	const frame, actions, text, blank, answers = 2, 1, 2, 1, 1
	return frame + actions + len(m.promptNotes(w, max(width-frame, 1))) + text + blank + answers
}

// searching reports that the search of an editor is open.
func searching(e *tui.Editor) bool {
	return slices.ContainsFunc(e.Hints(), func(h tui.Hint) bool { return h.Action == tui.ActionBack })
}

// editorView draws the editor in rows rows without the status row of the kit, whose buttons stand above the text.
// An open search has its own in that row, which therefore shows while it is open.
func editorView(e *tui.Editor, styles tui.Styles, width, rows int) (string, []tui.Target) {
	if searching(e) {
		return look.FrameEditor(styles, e, width, rows)
	}
	view, targets := e.View(styles, width, rows+1)
	lines := strings.Split(view, "\n")
	shown := targets[:0]
	for _, t := range targets {
		if t.Rect.Y >= rows {
			continue
		}
		t.Rect.Height = min(t.Rect.Height, rows-t.Rect.Y)
		shown = append(shown, t)
	}
	return strings.Join(lines[:min(rows, len(lines))], "\n"), shown
}
