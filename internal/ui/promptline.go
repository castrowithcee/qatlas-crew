package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	promptLayoutList = "layouts" // the button that offers the layouts

	promptLineMost = 8  // the rows the text grows to before it scrolls
	promptLineCols = 24 // the least width of the line, for its buttons and some text
	promptLineRoom = 4  // the least height of its terminal: the two rules, the text and a row of output

	promptLineLeast = 3 // the height of the empty line: the two rules and the text
)

// lineButtons are the buttons at the end of the line, as one row. The narrow view has no room for a list of layouts.
func (m *Model) lineButtons(w *promptWindow) (row string, targets []tui.Target) {
	styles := m.iconStyles()
	var buttons []look.Button
	add := func(id, label string) {
		if icon := styles.Icon(look.ActionIcon(label)); icon != "" {
			label = icon
		}
		buttons = append(buttons, look.Button{ID: id, Label: label})
	}
	if m.narrow() {
		add(promptMove+config.PromptLarge, "Large")
	} else {
		add(promptLayoutList, "Layout")
	}
	if !w.placed {
		add(promptSend, "Send")
	}
	if !w.stays {
		add(promptCancel, "Close")
	}
	lines, targets := look.Buttons(look.Styles(), 1<<16, buttons)
	return lines[0], targets
}

// lineSize is what the line says above its text in a box of that width, and the columns of the text.
func (m *Model) lineSize(w *promptWindow, width int) (notes []string, cols int) {
	row, _ := m.lineButtons(w)
	return m.promptNotes(w, max(width-2, 1)), max(width-1-lipgloss.Width(row), 2)
}

// placeLine puts the line at the bottom of its terminal, as high as its text is wrapped.
func (m *Model) placeLine(p *promptPlace, t *tile) {
	r := p.room
	most := r.Height - 3 // the rules and a row of output
	notes, cols := m.lineSize(p.w, r.Width)
	rows := len(notes)
	if e := p.w.editor; e != nil && !p.w.leaving {
		rows += p.w.lineRows(cols, min(max(most-rows, 1), promptLineMost))
	}
	height := min(max(rows, 1), most) + 2
	p.box = Rect{r.X, r.Y + r.Height - height, r.Width, height}
	t.prompt = p.w
	cutBelow(t, p.box.Y)
}

// lineRows is the least height at which the editor shows its text without a scroll bar, at most most. An open search
// takes all of them. The kit does not say how many rows a wrapped text has.
func (w *promptWindow) lineRows(cols, most int) int {
	if searching(w.editor) {
		return most
	}
	if w.blank() {
		return 1
	}
	if now := (lineFit{w.edits, cols, most, w.fit.rows}); w.fit != now {
		now.rows = fitLine(w.editor, cols, most)
		w.fit = now
	}
	return w.fit.rows
}

// blank reports that there is no text. Snapshot ends the step that undo takes back, so nothing that runs for every key
// may ask for it while the user types.
func (w *promptWindow) blank() bool {
	if line, column := w.editor.Position(); line != 1 || column != 1 {
		return false
	}
	text, _ := w.editor.Snapshot()
	return text == ""
}

// lineFit is the outcome of fitLine, which draws the text up to eight times and is needed many times for each key.
type lineFit struct {
	edits      int
	cols, most int
	rows       int
}

func fitLine(e *tui.Editor, cols, most int) int {
	for rows := most; rows > 0; rows-- {
		_, targets := editorView(e, look.Styles(), cols, rows)
		if slices.ContainsFunc(targets, func(t tui.Target) bool { return t.Rect.Width == 1 && t.Rect.X == cols-1 }) {
			return min(rows+1, most)
		}
	}
	return 1
}

// linePage is the line: what it says, the text, and the buttons behind its last row.
func (m *Model) linePage(place promptPlace) promptPage {
	w, box := place.w, place.box
	in := Rect{box.X, box.Y + 1, box.Width, max(box.Height-2, 0)}
	out := promptPage{box: box, inner: in}
	notes, cols := m.lineSize(w, box.Width)
	for _, note := range notes[:min(len(notes), in.Height)] {
		out.lines = append(out.lines, " "+note)
	}
	top := len(out.lines)
	if rows := in.Height - top; rows > 0 && w.editor != nil && !w.leaving {
		w.editor.SetFocused(m.prompt() == w)
		view, targets := editorView(w.editor, look.Styles(), cols, rows)
		out.targets = tui.OffsetTargets(targets, in.X+1, in.Y+top)
		for _, line := range strings.Split(look.Restyle(view, targets), "\n") {
			out.lines = append(out.lines, " "+line)
		}
	}
	out.lines = append(out.lines, make([]string, max(in.Height-len(out.lines), 0))...)
	if last := len(out.lines) - 1; last >= 0 {
		row, targets := m.lineButtons(w)
		out.lines[last] += strings.Repeat(" ", max(cols+1-lipgloss.Width(out.lines[last]), 0)) + row
		out.targets = append(out.targets, tui.OffsetTargets(targets, in.X+1+cols, in.Y+last)...)
	}
	return out
}

func (m *Model) drawLine(c *canvas, place promptPlace, p promptPage) {
	w, box := place.w, p.box
	w.closeSign = Rect{}
	c.ClearArea(uv.Rect(box.X, box.Y, box.Width, box.Height))
	style := look.Current().Frame
	if m.prompt() == w {
		style = look.Current().Focus
	}
	rule := span{strings.Repeat("─", box.Width), style}
	c.line(box.X, box.Y, box.Width, rule)
	c.line(box.X, box.Y+box.Height-1, box.Width, rule)
	if m.asked(w) && m.prompt() == w {
		c.line(box.X+1, box.Y, max(box.Width-2, 0), span{" " + m.askedNote(box.Width-4) + " ", look.Current().Mode})
	}
	drawStyled(c, p.inner, strings.Join(p.lines, "\n"))
	m.markIcons(c, box, look.IconNames()...)
	notes, cols := m.lineSize(w, box.Width)
	if w.editor == nil || w.writing || len(notes) >= p.inner.Height {
		return
	}
	if w.blank() {
		hint := "Write to " + clean(m.client.Pane(w.pane).Agent, false)
		if w.lasting() && w.insert {
			hint += ". Send also sends what its own field holds"
		}
		c.line(box.X+2, p.inner.Y+len(notes), max(cols-2, 0), span{hint, look.Current().Quiet})
	}
}

// askedNote says in the rule above the line how to answer the agent. A row of its own would hide one of the question.
func (m *Model) askedNote(width int) string {
	how := "click into it to answer"
	if key := m.promptKey(); key != "" && !m.narrow() {
		how = key + " to answer"
	}
	if long := "The agent asks something, " + how; lipgloss.Width(long) <= width {
		return long
	}
	return how
}

// lineKey takes the keys that differ in the line: enter sends and ctrl+j starts a new line, which it turns into the
// enter of the editor. An open search keeps both.
func (m *Model) lineKey(w *promptWindow, k *tea.Key) bool {
	if p, ok := m.placeOf(w); !ok || p.as != config.PromptLine || w.editor == nil || searching(w.editor) {
		return false
	}
	switch {
	case k.Mod == 0 && (k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter):
		if !k.IsRepeat {
			m.writePrompt(w, true)
		}
		return true
	case k.Mod == tea.ModCtrl && k.Code == 'j':
		*k = tea.Key{Code: tea.KeyEnter}
	}
	return false
}

// layoutMenu offers the layouts there is room for.
func (m *Model) layoutMenu(place promptPlace, x, y int) {
	w := place.w
	var entries []entry
	for _, c := range promptLayouts() {
		if as := c.value.(string); slices.Contains(place.fits, as) {
			entries = append(entries, entry{label: strings.ToUpper(c.label[:1]) + c.label[1:],
				run: func(m *Model) { m.choosePromptLayout(w, as) }})
		}
	}
	m.openMenu(x, y, func(m *Model) bool { return !slices.Contains(m.prompts, w) }, entries)
}
