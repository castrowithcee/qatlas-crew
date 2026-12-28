package ui

import (
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/doctor"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	doctorTitle = "Doctor"
	doctorWidth = 72
	// doctorWord is the column of the words for the severities, the longest is "warning" or "unknown".
	doctorWord = 9

	doctorClose = "Close"
	doctorFix   = "Fix"
	doctorCopy  = "Copy report"
	doctorList  = "Show processes"
)

// doctorText is a paragraph of the window: text in a style, after an icon and a word in columns of their own if it is
// the first of a finding, or under its text if it follows one.
type doctorText struct {
	icon        tui.IconName
	word        string
	wordStyle   uv.Style
	under       bool
	indent      int // without a column, and in the copied report
	text        string
	style       uv.Style
	step, steps int // draws a bar instead of text if steps is not 0
}

var severityIcons = map[kit.Severity]tui.IconName{
	kit.SeverityError: icons.CircleCross, kit.SeverityWarning: icons.Warning, kit.SeverityUnchecked: icons.Help,
	kit.SeverityInfo: icons.Info, kit.SeverityOK: icons.Check,
}

func severityStyle(s kit.Severity) uv.Style {
	t := look.Current()
	switch s {
	case kit.SeverityError:
		return uv.Style{Fg: t.Blocked, Attrs: uv.AttrBold}
	case kit.SeverityWarning:
		return uv.Style{Fg: t.Working, Attrs: uv.AttrBold}
	case kit.SeverityOK:
		return uv.Style{Fg: t.Idle}
	}
	return t.Quiet
}

// texts is the content of the window, and what "Copy report" copies once there is a report.
func (w *doctorWindow) texts() (out []doctorText) {
	bold := uv.Style{Attrs: uv.AttrBold}
	if w.busy {
		doing := w.now.doing
		if doing == "" {
			doing = "Starting"
		}
		return []doctorText{{text: doing}, {step: w.now.step, steps: max(w.now.all, 1)}}
	}
	for _, text := range w.outcomes {
		out = append(out, doctorText{text: text})
	}
	if len(out) > 0 {
		out = append(out, doctorText{})
	}
	if w.failed != "" {
		return append(out, doctorText{text: "qcrew could not check the setup: " + w.failed, style: behindStyle()})
	}
	out = append(out, doctorText{text: doctor.Tally(w.report), style: bold})
	if len(w.fixes) > 0 {
		out = append(out, doctorText{}, doctorText{text: "Fix does this:"})
	}
	for _, f := range w.fixes {
		out = append(out, doctorText{text: "· " + f.Repair.Summary})
		for _, step := range f.Repair.Display {
			out = append(out, doctorText{indent: 2, text: step, style: look.Current().Quiet})
		}
	}
	for _, area := range byArea(w.report.Findings) {
		out = append(out, doctorText{}, doctorText{text: doctor.AreaTitles[area[0].Area], style: look.Current().Accent})
		for _, f := range area {
			out = append(out, findingTexts(f)...)
		}
	}
	return out
}

func findingTexts(f kit.Finding) []doctorText {
	out := []doctorText{{icon: severityIcons[f.Severity], word: doctor.StateWord(f.Severity),
		wordStyle: severityStyle(f.Severity), text: f.Subject}}
	next, commands := doctor.NextStep(f)
	for _, text := range []string{f.Cause, f.Reason, next} {
		if text != "" {
			out = append(out, doctorText{under: true, indent: 2, text: text})
		}
	}
	for _, command := range commands {
		out = append(out, doctorText{under: true, indent: 4, text: command})
	}
	return out
}

// doctorRow is a line of the window. The text the mouse selects starts at the column at.
type doctorRow struct {
	at    int
	text  string
	sep   string // what stands before it in the text
	spans []span
}

// severityIconWidth is the column of the severity icons, 0 where none are shown.
func (m *Model) severityIconWidth() (width int) {
	styles := m.iconStyles()
	for _, name := range severityIcons {
		width = max(width, m.method.StringWidth(styles.Icon(name)))
	}
	return width
}

func (w *doctorWindow) rows(m *Model, width int) (out []doctorRow) {
	styles, icon := m.iconStyles(), m.severityIconWidth()
	before := 0 // the icon and the blank after it, which are not selected
	if icon > 0 {
		before = icon + 1
	}
	for _, p := range w.texts() {
		if p.steps > 0 {
			spans := barSpans(p.step * 100 / p.steps)
			out = append(out, doctorRow{sep: "\n", spans: spans, text: spanText(spans)})
			continue
		}
		at := p.indent
		if p.word != "" || p.under {
			at = before + doctorWord
		}
		text := clean(p.text, false)
		pieces := wrapped(m, text, width-at)
		seps := WrapSeps(text, pieces)
		for i, piece := range pieces {
			row := doctorRow{at: at, text: piece, sep: seps[i], spans: []span{{strings.Repeat(" ", at), uv.Style{}}, {piece, p.style}}}
			if i == 0 && p.word != "" {
				word := p.word + strings.Repeat(" ", max(doctorWord-len(p.word), 0))
				glyph := styles.Icon(p.icon)
				gap := strings.Repeat(" ", before-m.method.StringWidth(glyph))
				row = doctorRow{at: before, text: word + piece, sep: seps[i],
					spans: []span{{glyph, p.wordStyle}, {gap, uv.Style{}}, {word, p.wordStyle}, {piece, p.style}}}
			}
			out = append(out, row)
		}
	}
	return out
}

func spanText(spans []span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.text)
	}
	return b.String()
}

// plain is the report for the clipboard, with no line broken.
func (w *doctorWindow) plain() string {
	var b strings.Builder
	for _, p := range w.texts() {
		b.WriteString(strings.Repeat(" ", p.indent))
		if p.word != "" {
			b.WriteString(p.word + ": ")
		}
		b.WriteString(clean(p.text, false) + "\n")
	}
	return b.String()
}

func (w *doctorWindow) window() popupWindow {
	button := func(label string) windowButton {
		return windowButton{label: label, surface: "doctor:" + label, target: target{kind: onItem, action: label},
			chosen: label == w.button}
	}
	out := popupWindow{title: doctorTitle, width: doctorWidth, fills: true}
	labels := []string{doctorClose}
	if !w.busy {
		labels = append(labels, doctorCopy)
	}
	if !w.busy && w.listed {
		labels = append(labels, doctorList)
	}
	if !w.busy && len(w.fixes) > 0 {
		labels = append(labels, doctorFix)
	}
	if !slices.Contains(labels, w.button) {
		w.button = doctorClose // so that a key pressed too early repairs nothing
	}
	for _, label := range labels {
		b := button(label)
		switch label {
		case doctorCopy, doctorList:
			out.manage = append(out.manage, b)
			continue
		case doctorFix:
			b.main = true
		case doctorClose:
			b.cancel, b.main = true, !slices.Contains(labels, doctorFix)
		}
		out.buttons = append(out.buttons, b)
	}
	return out
}

func (w *doctorWindow) layout(m *Model) (windowLayout, []doctorRow) {
	win := w.window()
	rows := w.rows(m, win.room(m))
	win.rows = len(rows)
	l := win.layout(m)
	w.first = max(min(w.first, len(rows)-l.content.Height), 0)
	return l, rows
}

func (w *doctorWindow) gone(*Model) bool { return false }

func (w *doctorWindow) paste(*Model, string) {}

func (w *doctorWindow) scroll(m *Model, by int) {
	w.first = max(w.first+by, 0) // layout holds it back at the end
	m.relayout()
}

// close ends a check. Repairs that have begun go on, and the check after them.
func (w *doctorWindow) close(m *Model) {
	if !w.fixing {
		w.stop()
	}
	m.closePopup()
}

func (w *doctorWindow) press(m *Model, label string) {
	switch label {
	case doctorClose:
		w.close(m)
	case doctorCopy:
		m.clip, m.copySaid = w.plain(), "Report copied"
	case doctorList:
		w.close(m)
		m.showLeftovers()
	case doctorFix:
		w.start(m, w.fixes)
	}
}

func (w *doctorWindow) key(m *Model, k tea.Key) {
	l, _ := w.layout(m)
	page := max(l.content.Height-1, 1)
	switch k.Code {
	case tea.KeyEscape:
		w.close(m)
	case tea.KeyEnter, tea.KeyKpEnter:
		if !k.IsRepeat {
			w.press(m, w.button)
		}
	case tea.KeyTab, tea.KeyLeft, tea.KeyRight:
		by := 1
		if k.Code == tea.KeyLeft || k.Mod&tea.ModShift != 0 {
			by = -1
		}
		w.choose(m, l, by)
	case tea.KeyUp, tea.KeyKpUp:
		w.scroll(m, -1)
	case tea.KeyDown, tea.KeyKpDown:
		w.scroll(m, 1)
	case tea.KeyPgUp, tea.KeyKpPgUp:
		w.scroll(m, -page)
	case tea.KeyPgDown, tea.KeyKpPgDown:
		w.scroll(m, page)
	}
}

// choose goes to the next button, those of the foot and then that of the head.
func (w *doctorWindow) choose(m *Model, l windowLayout, by int) {
	var labels []string
	for _, i := range footOrder(l.buttons) {
		labels = append(labels, l.buttons[i].label)
	}
	for _, b := range l.manage {
		labels = append(labels, b.label)
	}
	w.button = labels[(slices.Index(labels, w.button)+by+len(labels))%len(labels)]
	m.relayout()
}

func (w *doctorWindow) place(m *Model, add func(Surface, target)) {
	l, _ := w.layout(m)
	l.place(m, add)
}

func (w *doctorWindow) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		w.scroll(m, g.Steps*wheelRows)
	case w.Gesture(w.selectable(m), g, g.X, g.Y):
		m.dirty = true
	case g.Kind == Click && t.kind == onOutside:
		w.close(m)
	case clicked(g) && t.kind == onItem:
		w.press(m, t.action)
	}
}

func (w *doctorWindow) selectable(m *Model) Text {
	return Text{Scroll: func(by int) { w.scroll(m, by) }, Area: func() TextArea {
		l, rows := w.layout(m)
		return TextArea{Area: l.content, Top: w.first, Len: len(rows), Width: m.method.StringWidth, Row: func(i int) TextRow {
			return TextRow{X: l.content.X + rows[i].at, Text: rows[i].text, Sep: rows[i].sep}
		}}
	}}
}

func (w *doctorWindow) bars(m *Model) []Bar {
	l, rows := w.layout(m)
	bar := look.Scrollbar{Total: len(rows), Height: l.content.Height, Top: w.first}
	return []Bar{{X: l.content.X + l.content.Width, Y: l.content.Y, Scrollbar: bar, Move: func(top int) {
		w.first = top
		m.relayout()
	}}}
}

func (w *doctorWindow) draw(m *Model, c *canvas) *tea.Cursor {
	l, rows := w.layout(m)
	l.draw(m, c)
	for i := range min(l.content.Height, len(rows)-w.first) {
		c.line(l.content.X, l.content.Y+i, l.content.Width, rows[w.first+i].spans...)
	}
	m.markIcons(c, l.content, slices.Collect(maps.Values(severityIcons))...)
	markText(c, w.Marked())
	return nil
}
