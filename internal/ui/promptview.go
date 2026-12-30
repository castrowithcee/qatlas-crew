package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	promptApply  = "apply"
	promptSend   = "send"
	promptCancel = "cancel"
	promptCopy   = "copy"
	promptMove   = "layout:" // starts the ID of the button of a layout
)

// promptPage is the window as it is drawn, with its targets on the screen.
type promptPage struct {
	box, inner Rect
	lines      []string
	head       string // the buttons in the upper line, at headAt
	headAt     Rect
	targets    []tui.Target
	bare       bool // in the second sidebar, whose row of tabs has its name and the sign that closes it
}

func (m *Model) promptPage(place promptPlace) promptPage {
	if place.as == config.PromptLine {
		return m.linePage(place)
	}
	out := promptPage{box: place.box, inner: place.box, bare: place.as == config.PromptSidebar}
	if out.framed() {
		out.inner = Rect{out.box.X + 1, out.box.Y + 1, out.box.Width - 2, out.box.Height - 2}
	}
	w, styles, in := place.w, m.iconStyles(), out.inner
	bars, barTargets := out.actions(m.promptActions(w, place), m.iconStyles().Icon(look.ActionIcon("Copy all")))
	notes := m.promptNotes(w, max(in.Width, 1))
	foot, feet := m.promptFoot(w, in)
	room := in.Height - len(foot)
	above := slices.Concat(bars, notes)
	if out.bare {
		above, barTargets = m.viewHead(w, room-1-promptViewText, bars, barTargets, notes)
	}
	out.targets = append(out.targets, tui.OffsetTargets(barTargets, in.X, in.Y)...)
	out.targets = append(out.targets, tui.OffsetTargets(feet, in.X, in.Y+room)...)
	out.lines = above
	// A blank row stays between the text and the answers, on which a click does nothing.
	if left := room - len(out.lines) - 1; left > 0 && w.editor != nil && !w.leaving {
		w.editor.SetFocused(m.prompt() == w)
		view, targets := editorView(w.editor, styles, in.Width, left)
		out.targets = append(out.targets, tui.OffsetTargets(targets, in.X, in.Y+len(out.lines))...)
		out.lines = append(out.lines, strings.Split(look.Restyle(view, targets), "\n")...)
	}
	out.lines = append(out.lines, make([]string, max(room-len(out.lines), 0))...)
	out.lines = append(out.lines[:max(room, 0)], foot...)
	return out
}

func (p *promptPage) framed() bool { return !p.bare && p.box.Width >= 3 && p.box.Height >= 3 }

// promptNotes is what the window says above the text.
func (m *Model) promptNotes(w *promptWindow, width int) []string {
	var out []string
	say := func(style tui.TextStyle, text string) {
		for _, line := range strings.Split(m.method.Wrap(clean(text, false), width, ""), "\n") {
			out = append(out, look.Styles().Render(style, line))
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
	if w.insert && !w.lasting() { // whose hint says it
		say(tui.StyleHint, "The input of this program cannot be read. Your text is pasted at its cursor, "+
			"and Send also sends what its field already holds.")
	}
	if w.note != "" {
		out = append(out, look.LevelWarning.Lines(m.iconStyles(), clean(w.note, false), width)...)
	}
	if w.unsure > 0 {
		say(tui.StyleHint, "A line break may have been read as a space in "+strconv.Itoa(w.unsure)+" place(s).")
	}
	return out
}

// promptFoot are the buttons at the lower right.
func (m *Model) promptFoot(w *promptWindow, in Rect) (lines []string, targets []tui.Target) {
	var buttons []look.Button
	if !w.writing {
		buttons = append(buttons, look.Button{ID: promptCancel, Label: "Cancel"})
	}
	if w.editor != nil && !w.writing && !w.placed {
		label := "Apply"
		if w.insert {
			label = "Paste"
		}
		buttons = append(buttons, look.Button{ID: promptApply, Label: label},
			look.Button{ID: promptSend, Label: "Send", Accent: true})
	}
	lines, targets = look.Buttons(look.Styles(), in.Width, buttons)
	for i, line := range lines {
		left := max(in.Width-lipgloss.Width(line), 0)
		lines[i] = strings.Repeat(" ", left) + line
		for j := range targets {
			if targets[j].Rect.Y == i {
				targets[j].Rect.X += left
			}
		}
	}
	return lines, targets
}

// drawPrompts draws the windows and returns where they are.
func (m *Model) drawPrompts(c *canvas) (boxes []Rect) {
	for _, place := range m.promptPlaces() {
		m.drawPrompt(c, place)
		boxes = append(boxes, place.box)
	}
	return boxes
}

func (m *Model) drawPrompt(c *canvas, place promptPlace) {
	p, w := m.promptPage(place), place.w
	w.targets, w.inLine = p.targets, place.as == config.PromptLine
	if w.inLine {
		m.drawLine(c, place, p)
		return
	}
	w.closeSign = Rect{}
	if !p.bare {
		w.closeSign = Rect{p.box.X + p.box.Width - 4, p.box.Y, 3, 1}
	}
	c.ClearArea(uv.Rect(p.box.X, p.box.Y, p.box.Width, p.box.Height))
	if p.framed() {
		style := look.Current().Frame
		if m.prompt() == w {
			style = look.Current().Focus
		}
		drawBox(c, p.box, style)
		m.drawPromptFrame(c, place, p)
	}
	if p.inner.Width <= 0 || p.inner.Height <= 0 {
		return
	}
	lines := p.lines[:min(len(p.lines), p.inner.Height)]
	drawStyled(c, p.inner, strings.Join(lines, "\n"))
	m.markIcons(c, p.box, append(look.MessageIcons(), look.IconNames()...)...)
}

// drawPromptFrame fills the frame: the title, the buttons, the close sign and the corner of a free window.
func (m *Model) drawPromptFrame(c *canvas, place promptPlace, p promptPage) {
	w := place.w
	end := p.box.X + p.box.Width - closeCells - 1
	c.line(end, p.box.Y, closeCells, span{" × ", look.Current().Button})
	if p.head != "" {
		drawStyled(c, p.headAt, p.head)
		end = p.headAt.X
	}
	title := []span{{" Edit prompt ", uv.Style{Attrs: uv.AttrBold}}}
	if w.modified() {
		title = append(title, span{"✎ ", look.Current().Accent})
	}
	if agent := clean(m.client.Pane(w.pane).Agent, false); agent != "" {
		title = append(title, span{agent + " ", look.Current().Quiet})
	}
	c.line(p.box.X+1, p.box.Y, end-p.box.X-1, title...)
	if place.as == config.PromptFree {
		c.line(p.box.X+p.box.Width-1, p.box.Y+p.box.Height-1, 1, span{"◢", look.Current().Accent})
	}
}

// appliesPrompt reports the keys that do what "Apply" does.
func (m *Model) appliesPrompt(w *promptWindow, k tea.Key) bool {
	name := keyName(k)
	return name == "ctrl+s" || name != "" && name == m.promptKey() && !w.stays
}

// sendsPrompt reports ctrl+enter. A terminal that reports it as enter gets a
// new line instead.
func sendsPrompt(k tea.Key) bool {
	return k.Mod == tea.ModCtrl && (k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter)
}

func (m *Model) promptKeyPress(w *promptWindow, k tea.Key) {
	m.dirty = true
	if w.waits(typedBehind{key: k}) {
		return
	}
	if applies := m.appliesPrompt(w, k); applies || sendsPrompt(k) {
		if !k.IsRepeat {
			m.writePrompt(w, !applies)
		}
		return
	}
	if w.editor != nil {
		if res, handled := w.editor.Update(tea.KeyPressMsg(k)); handled {
			m.promptResult(w, res)
			return
		}
	}
	switch {
	case k.Code == tea.KeyEscape:
		m.cancelPrompt(w)
	case !k.IsRepeat:
		m.directKey(k, keyName(k)) // such as one for another tab
	}
}

func (m *Model) promptPaste(w *promptWindow, text string) {
	if w.editor != nil && text != "" && !w.waits(typedBehind{paste: text}) {
		res, _ := w.editor.Paste(text)
		m.promptResult(w, res)
		m.dirty = true
	}
}

func (m *Model) promptResult(w *promptWindow, r tui.EditorResult) {
	if r.Changed {
		w.edits++
	}
	if r.Changed && w.stays {
		w.note = "" // else it would stand there for good
	}
	if r.Err != nil {
		w.note = "The text would become too long."
	}
	if r.Copy {
		m.clip = r.Text
	}
	if r.Paste {
		m.pasteKey()
	}
	if w.as == config.PromptLine || w.inLine {
		m.relayout() // the line may have grown or shrunk
	}
}

// recolorPrompts starts the work that is due in the editors.
func (m *Model) recolorPrompts() (cmds []tea.Cmd) {
	for _, w := range m.prompts {
		if w.editor == nil {
			continue
		}
		if cmd := w.editor.Recolor(); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return cmds
}

// promptMessage takes the results of that work.
func (m *Model) promptMessage(msg tea.Msg) bool {
	if paused, ok := msg.(promptPaused); ok {
		m.promptPausedMessage(paused)
		return true
	}
	for _, w := range m.prompts {
		if w.editor != nil && w.editor.Handle(msg) {
			m.dirty = true
			return true
		}
	}
	return false
}

// focusPrompt takes the focus to the pane of a window, and with typed the keyboard to the window.
func (m *Model) focusPrompt(w *promptWindow, typed bool) {
	m.dirty = true
	if w.as == config.PromptSidebar && m.promptRoom() {
		if typed {
			m.openArea(kindPrompt)
		}
		return
	}
	if typed {
		m.takeKeys(w)
	}
	if !m.away() {
		m.focusPane(w.pane)
	}
}

func (m *Model) promptGesture(w *promptWindow, g Gesture) {
	place, ok := m.placeOf(w)
	if !ok {
		return
	}
	targets := m.promptPage(place).targets
	m.dirty = true
	switch {
	case m.dragPrompt(place, targets, g):
	case g.Kind == WheelStep:
		if w.editor != nil && !g.Sideways {
			w.editor.Wheel(g.Steps)
		}
	case w.editor != nil && m.grip.Kit(targets, g, g.X, g.Y):
	case clicked(g):
		m.promptClick(place, g)
	case w.editor != nil && g.Button == Left:
		dragEditor(w.editor, targets, g)
	}
}

// promptClick takes a click: the close sign and the buttons first, then the
// text, then the search of the editor.
func (m *Model) promptClick(place promptPlace, g Gesture) {
	p, w := m.promptPage(place), place.w
	if end := p.box.X + p.box.Width - 1; place.as != config.PromptLine && !p.bare && g.Y == p.box.Y && g.X >= end-closeCells && g.X < end {
		m.cancelPrompt(w)
		return
	}
	mouse := tui.NewMouseMap(p.targets, true, nil)
	click := tea.MouseClickMsg(mouseAt(g, g.X, g.Y))
	r := mouse.Handle(click)
	if id, ok := look.Clicked(r); ok {
		m.pressPromptButton(place, id, g)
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
	m.promptResult(w, res)
}

// pressPromptButton does what the button of that ID says.
func (m *Model) pressPromptButton(place promptPlace, id string, g Gesture) {
	w := place.w
	switch id {
	case promptApply:
		m.writePrompt(w, false)
	case promptSend:
		m.writePrompt(w, true)
	case promptCancel:
		m.cancelPrompt(w)
	case promptCopy:
		m.clip, _ = w.editor.Snapshot()
	case promptUndo:
		m.actPrompt(w, tui.ActionEditorUndo)
	case promptRedo:
		m.actPrompt(w, tui.ActionEditorRedo)
	case promptSearch:
		m.actPrompt(w, tui.ActionEditorFind)
	case promptLayoutList:
		m.layoutMenu(place, g.X, g.Y)
	default:
		m.choosePromptLayout(w, strings.TrimPrefix(id, promptMove))
	}
}

// actPrompt does what a button of the editor stands for.
func (m *Model) actPrompt(w *promptWindow, id tui.ActionID) {
	res, _ := w.editor.Act(id)
	m.promptResult(w, res)
}

// dragEditor selects text in an editor that was drawn with targets.
func dragEditor(e *tui.Editor, targets []tui.Target, g Gesture) {
	mouse := tui.NewMouseMap(targets, true, nil)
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
