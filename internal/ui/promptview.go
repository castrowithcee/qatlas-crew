package ui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	promptApply  = "apply"
	promptCancel = "cancel"
	promptCopy   = "copy"

	// narrowPrompt is the width below which the window takes the whole screen.
	narrowPrompt = 60
)

// promptPage is the window as it is drawn, with its targets on the screen.
type promptPage struct {
	box, inner Rect
	lines      []string
	targets    []tui.Target
}

func (m *Model) promptPage() promptPage {
	out := promptPage{box: Rect{0, 0, m.width, m.height}}
	if m.width >= narrowPrompt && m.height >= 12 {
		out.box = Rect{2, 1, m.width - 4, m.height - 2}
	}
	out.inner = out.box
	if out.box.Width >= 3 && out.box.Height >= 3 {
		out.inner = Rect{out.box.X + 1, out.box.Y + 1, out.box.Width - 2, out.box.Height - 2}
	}
	w, styles, in := m.prompt, look.Styles(), out.inner
	lines, targets := look.Buttons(styles, in.Width, m.promptButtons())
	out.lines, out.targets = lines, tui.OffsetTargets(targets, in.X, in.Y)
	say := func(style tui.TextStyle, text string) {
		for _, line := range strings.Split(m.method.Wrap(clean(text, false), max(in.Width, 1), ""), "\n") {
			out.lines = append(out.lines, styles.Render(style, line))
		}
	}
	switch {
	case w.leaving:
		say(tui.StyleHint, "Closing…")
		return out
	case w.editor == nil:
		say(tui.StyleHint, "Reading the prompt…")
		return out
	case w.writing:
		say(tui.StyleHint, "Writing…")
	}
	if w.insert {
		say(tui.StyleHint, "The input of this program cannot be read. Your text is pasted at its cursor.")
	}
	if w.note != "" {
		say(tui.StyleWarn, w.note)
	}
	if w.unsure > 0 {
		say(tui.StyleHint, "A line break may have been read as a space in "+strconv.Itoa(w.unsure)+" place(s).")
	}
	if room := in.Height - len(out.lines); room > 0 {
		view, targets := w.editor.View(styles, in.Width, room)
		out.targets = append(out.targets, tui.OffsetTargets(targets, in.X, in.Y+len(out.lines))...)
		out.lines = append(out.lines, strings.Split(look.Restyle(view, targets), "\n")...)
	}
	return out
}

func (m *Model) promptButtons() []look.Button {
	w := m.prompt
	var out []look.Button
	if w.editor != nil && !w.writing && !w.gone {
		label := "Apply"
		if w.insert {
			label = "Paste"
		}
		if key := m.promptKey(); key != "" {
			label += " " + key
		}
		out = append(out, look.Button{ID: promptApply, Label: label, Accent: true})
	}
	if !w.writing {
		out = append(out, look.Button{ID: promptCancel, Label: "Cancel esc"})
	}
	if w.editor != nil {
		out = append(out, look.Button{ID: promptCopy, Label: "Copy all"})
	}
	return out
}

func (m *Model) drawPrompt(c *canvas) {
	p := m.promptPage()
	m.prompt.targets = p.targets
	m.prompt.closeSign = Rect{p.box.X + p.box.Width - 4, p.box.Y, 3, 1}
	c.ClearArea(uv.Rect(p.box.X, p.box.Y, p.box.Width, p.box.Height))
	if p.box.Width >= 3 && p.box.Height >= 3 {
		bold := uv.Style{Attrs: uv.AttrBold}
		drawBox(c, p.box, look.Current().Focus)
		c.line(p.box.X+2, p.box.Y, p.box.Width-7, span{" Edit prompt ", bold})
		c.line(p.box.X+p.box.Width-4, p.box.Y, 3, span{" × ", look.Current().Button})
	}
	if p.inner.Width <= 0 || p.inner.Height <= 0 {
		return
	}
	lines := p.lines[:min(len(p.lines), p.inner.Height)]
	drawStyled(c, p.inner, strings.Join(lines, "\n"))
}

func (m *Model) promptKeyPress(k tea.Key) {
	w := m.prompt
	m.dirty = true
	if key := m.promptKey(); key != "" && keyName(k) == key {
		if !k.IsRepeat {
			m.writePrompt()
		}
		return
	}
	if w.editor != nil {
		res, handled, paste := look.EditorKey(w.editor, tea.KeyPressMsg(k))
		if paste {
			m.pasteKey()
		}
		if handled {
			m.promptResult(res)
			return
		}
	}
	if k.Code == tea.KeyEscape {
		m.cancelPrompt()
	}
}

func (m *Model) promptPaste(text string) {
	if w := m.prompt; w.editor != nil {
		res, _ := w.editor.Paste(text)
		m.promptResult(res)
		m.dirty = true
	}
}

func (m *Model) promptResult(r tui.EditorResult) {
	if r.Err != nil {
		m.prompt.note = "The text would become too long."
	}
	if r.Copy {
		m.clip = r.Text
	}
}

// promptMessage takes the results of the work of the editor.
func (m *Model) promptMessage(msg tea.Msg) bool {
	if m.prompt == nil || m.prompt.editor == nil || !m.prompt.editor.Handle(msg) {
		return false
	}
	m.dirty = true
	return true
}

func (m *Model) promptGesture(g Gesture) {
	w := m.prompt
	if w == nil {
		return
	}
	m.dirty = true
	switch {
	case g.Kind == WheelStep:
		if w.editor != nil && !g.Sideways {
			w.editor.Wheel(g.Steps)
		}
	case w.editor != nil && m.grip.Kit(m.promptPage().targets, g, g.X, g.Y):
	case clicked(g):
		m.promptClick(g)
	case w.editor != nil && g.Button == Left:
		m.promptDrag(g)
	}
}

// promptClick takes a click: the close sign and the buttons first, then the
// text, then the status row of the editor.
func (m *Model) promptClick(g Gesture) {
	p, w := m.promptPage(), m.prompt
	if g.Y == p.box.Y && g.X >= p.box.X+p.box.Width-4 && g.X < p.box.X+p.box.Width-1 {
		m.cancelPrompt()
		return
	}
	mouse := tui.NewMouseMap(p.targets, true, nil)
	click := tea.MouseClickMsg(mouseAt(g, g.X, g.Y))
	r := mouse.Handle(click)
	if id, ok := look.Clicked(r); ok {
		switch id {
		case promptApply:
			m.writePrompt()
		case promptCancel:
			m.cancelPrompt()
		case promptCopy:
			m.clip, _ = w.editor.Snapshot()
		}
		return
	}
	if w.editor == nil {
		return
	}
	if w.editor.Mouse(mouse, click) {
		w.editor.Mouse(mouse, tea.MouseReleaseMsg(click))
		return
	}
	res, _ := w.editor.Click(r)
	m.promptResult(res)
}

// promptDrag selects text.
func (m *Model) promptDrag(g Gesture) {
	e, mouse := m.prompt.editor, tui.NewMouseMap(m.promptPage().targets, true, nil)
	move := tea.MouseMotionMsg(mouseAt(g, g.X, g.Y))
	switch g.Kind {
	case DragStart:
		e.Mouse(mouse, tea.MouseClickMsg(mouseAt(g, g.StartX, g.StartY)))
		e.Mouse(mouse, move)
	case DragMove:
		e.Mouse(mouse, move)
	case DragEnd:
		e.Mouse(mouse, move)
		e.Mouse(mouse, tea.MouseReleaseMsg(move))
	case DragCancel:
		e.Mouse(mouse, tea.MouseReleaseMsg(move))
	}
}

func mouseAt(g Gesture, x, y int) tea.Mouse {
	out := tea.Mouse{Button: tea.MouseLeft, X: x, Y: y}
	if g.Mods&api.ModShift != 0 {
		out.Mod = tea.ModShift
	}
	return out
}
