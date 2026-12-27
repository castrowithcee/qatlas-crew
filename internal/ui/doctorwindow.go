package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	kit "github.com/castrowithcee/qatlas-kit/doctor"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/doctor"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	doctorTitle = "Doctor"
	doctorWidth = 72
	// doctorWord is the column of the words for the severities, the longest is "not checked".
	doctorWord = 13

	doctorClose = "Close"
	doctorFix   = "Fix"
	doctorCopy  = "Copy report"
)

// doctorText is a paragraph of the window: text in a style, after a word in a column of its own if there is one.
type doctorText struct {
	word        string
	wordStyle   uv.Style
	indent      int
	text        string
	style       uv.Style
	step, steps int // draws a bar instead of text if steps is not 0
}

func severityStyle(s kit.Severity) uv.Style {
	t := look.Current()
	switch s {
	case kit.SeverityError:
		return uv.Style{Fg: t.Blocked, Attrs: uv.AttrBold}
	case kit.SeverityWarning:
		return uv.Style{Fg: t.Working, Attrs: uv.AttrBold}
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
		return append(out, doctorText{text: "The setup was not checked: " + w.failed, style: behindStyle()})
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
	out := []doctorText{{word: doctor.StateWord(f.Severity), wordStyle: severityStyle(f.Severity), text: f.Subject}}
	next, commands := doctor.NextStep(f)
	for _, text := range []string{f.Cause, f.Reason, next} {
		if text != "" {
			out = append(out, doctorText{indent: 2, text: text})
		}
	}
	for _, command := range commands {
		out = append(out, doctorText{indent: 4, text: command})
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

func (w *doctorWindow) rows(m *Model, width int) (out []doctorRow) {
	for _, p := range w.texts() {
		if p.steps > 0 {
			spans := barSpans(p.step * 100 / p.steps)
			out = append(out, doctorRow{sep: "\n", spans: spans, text: spanText(spans)})
			continue
		}
		at := p.indent
		word := ""
		if p.word != "" {
			at = doctorWord
			word = p.word + strings.Repeat(" ", max(doctorWord-len(p.word), 0))
		}
		text := clean(p.text, false)
		pieces := wrapped(m, text, width-at)
		seps := WrapSeps(text, pieces)
		for i, piece := range pieces {
			row := doctorRow{at: at, text: piece, sep: seps[i], spans: []span{{strings.Repeat(" ", at), uv.Style{}}, {piece, p.style}}}
			if i == 0 && word != "" {
				row = doctorRow{text: word + piece, sep: seps[i], spans: []span{{word, p.wordStyle}, {piece, p.style}}}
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
	if !w.busy && len(w.fixes) > 0 {
		labels = append(labels, doctorFix)
	}
	if !slices.Contains(labels, w.button) {
		w.button = doctorClose // so that a key pressed too early repairs nothing
	}
	for _, label := range labels {
		b := button(label)
		switch label {
		case doctorCopy:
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
		w.scroll(m, g.Steps)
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
	markText(c, w.Marked())
	return nil
}
