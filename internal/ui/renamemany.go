package ui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The window that renames several entries, with a line for each name.

const (
	renameWidth    = 64
	renameRowsMost = 12 // of the names before they scroll
	renameRowsMax  = 1 << 20

	renameText   = "rename:text"
	renameGo     = "rename:go"
	renameCancel = "rename:cancel"
)

// RenameHost is the part of Host that asks for several names.
type RenameHost interface {
	// RenameMany opens a window with a line for each of names, which must show as they are. send gets the typed
	// names, one for each, and calls done with "" once they are taken, else with why not, which the window shows
	// while it keeps the lines. done reports whether the window was still there for it.
	RenameMany(names []string, send func(names []string, done func(problem string) bool))
}

// RenameMany implements RenameHost.
func (h areaHost) RenameMany(names []string, send func([]string, func(string) bool)) {
	if h.gone() || len(names) == 0 {
		return
	}
	editor, err := newNamesEditor(strings.Join(names, "\n"))
	if err != nil {
		h.m.inform("Not possible", "The names cannot be edited: "+clean(err.Error(), false))
		return
	}
	h.m.show(&renameWindow{names: names, editor: editor, send: send, focus: renameText, lost: h.gone})
}

func newNamesEditor(text string) (*tui.Editor, error) {
	keys, ids := look.EditorKeys()
	ids.Find, ids.Back, ids.Save = "", "", ""
	translator, err := tui.NewTranslator(i18n.English, i18n.Catalogs[tui.TextID]{}, keys)
	if err != nil {
		return nil, err
	}
	e, err := tui.NewEditor(tui.EditorSpec{Keys: ids, MaxBytes: renameRowsMax}, keys, translator)
	if err != nil {
		return nil, err
	}
	return e, e.Load(text)
}

type renameWindow struct {
	names   []string
	editor  *tui.Editor
	send    func([]string, func(string) bool)
	focus   string
	problem string
	busy    bool // the names are on their way
	styles  tui.Styles
	lost    func() bool
}

type renameLayout struct {
	windowLayout
	text  Rect
	notes []messageRow
}

func (w *renameWindow) frame() popupWindow {
	button := func(key, label, tip string) windowButton {
		return windowButton{label: label, surface: key, target: target{kind: onItem, action: key, tip: tip},
			chosen: w.focus == key}
	}
	rename := button(renameGo, "Rename", "Give every entry the name of its line")
	rename.main = true
	cancel := button(renameCancel, "Cancel", "Close without renaming")
	cancel.cancel = true
	aside := strconv.Itoa(len(w.names)) + " entries"
	return popupWindow{title: "Rename", aside: aside, width: renameWidth, fills: true,
		buttons: []windowButton{rename, cancel}}
}

func (w *renameWindow) layout(m *Model) renameLayout {
	win := w.frame()
	width := max(win.room(m), 1)
	w.styles = m.iconStyles()
	l := renameLayout{notes: m.messageRows(look.LevelWarning, width, w.problem)}
	// The line above the names and one below them that the editor wants to go on writing.
	win.rows = 1 + min(len(w.names)+1, renameRowsMost) + len(l.notes)
	l.windowLayout = win.layout(m)
	in := l.content
	l.text = Rect{in.X, in.Y + 1, in.Width, max(in.Height-1-len(l.notes), 0)}
	return l
}

// view draws the names into r, without the status row of the editor.
func (w *renameWindow) view(r Rect) (lines []string, targets []tui.Target) {
	w.editor.SetFocused(w.focus == renameText)
	view, all := w.editor.View(w.styles, r.Width, r.Height+1)
	lines = strings.Split(look.Restyle(view, all), "\n")
	for _, t := range all {
		if t.Rect.Y < r.Height {
			t.Rect.Height = min(t.Rect.Height, r.Height-t.Rect.Y)
			targets = append(targets, t)
		}
	}
	return lines[:min(len(lines), r.Height)], tui.OffsetTargets(targets, r.X, r.Y)
}

func (w *renameWindow) place(m *Model, add func(Surface, target)) {
	l := w.layout(m)
	l.windowLayout.place(m, add)
	add(Surface{ID: renameText, Rect: l.text}, target{kind: onItem, action: renameText})
}

func (w *renameWindow) draw(m *Model, c *canvas) *tea.Cursor {
	l := w.layout(m)
	l.windowLayout.draw(m, c)
	in := l.content
	if in.Height > 0 {
		c.line(in.X, in.Y, in.Width, span{"One name per line, in the order of the list.", look.Current().Quiet})
	}
	if l.text.Height > 0 && l.text.Width > 0 {
		lines, _ := w.view(l.text)
		drawEditorRows(c, l.text, lines)
	}
	for i, n := range l.notes {
		if y := l.text.Y + l.text.Height + i; y < in.Y+in.Height {
			m.drawMessageRow(c, in.X, y, in.Width, n)
		}
	}
	w.drawFoot(m, c, l)
	return nil
}

func (w *renameWindow) drawFoot(m *Model, c *canvas, l renameLayout) {
	const hint = "Nothing is replaced"
	if cancel := l.buttonsAt[1]; !m.narrow() && cancel.Height > 0 && cancel.X-l.content.X > len(hint)+1 {
		c.line(l.content.X, cancel.Y, len(hint), span{hint, look.Current().Quiet})
	}
}

// submit sends the lines, if there is one for each name.
func (w *renameWindow) submit(m *Model) {
	if w.busy {
		return
	}
	text, _ := w.editor.Snapshot()
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) != len(w.names) {
		w.say(m, strconv.Itoa(len(w.names))+" names are needed, there are "+strconv.Itoa(len(lines))+".")
		return
	}
	w.busy, w.problem = true, ""
	w.send(lines, func(problem string) bool {
		w.busy = false
		if m.pop != overlay(w) {
			return false
		}
		if problem == "" {
			m.closePopup()
		} else {
			w.say(m, problem)
		}
		m.dirty = true
		return true
	})
}

func (w *renameWindow) say(m *Model, problem string) {
	w.problem, m.dirty = clean(problem, false), true
	m.relayout()
}

// cancel closes the window, asking first if that would lose typed names.
func (w *renameWindow) cancel(m *Model) {
	if !w.editor.Modified() {
		m.closePopup()
		return
	}
	m.show(&dialog{
		title: "Discard changes?", lines: []string{"The names you have typed will be lost."},
		buttons: []string{"Keep editing", "Discard"}, picks: []func(*Model){nil, (*Model).closePopup}, under: w,
	})
}

func (w *renameWindow) press(m *Model, key string) {
	if key == renameGo {
		w.submit(m)
		return
	}
	w.cancel(m)
}

func (w *renameWindow) key(m *Model, k tea.Key) {
	switch name := keyName(k); {
	case name == "ctrl+enter" || name == "ctrl+s":
		if !k.IsRepeat {
			w.submit(m)
		}
	case k.Code == tea.KeyEscape:
		w.cancel(m)
	case k.Code == tea.KeyTab:
		order := []string{renameText, renameCancel, renameGo}
		by := 1
		if k.Mod&tea.ModShift != 0 {
			by = 2
		}
		for i, key := range order {
			if key == w.focus {
				w.focus = order[(i+by)%len(order)]
				break
			}
		}
		m.relayout()
	case w.focus == renameText:
		res, _ := w.editor.Update(tea.KeyPressMsg(k))
		w.edited(m, res)
	case k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter || k.Code == tea.KeySpace:
		if !k.IsRepeat {
			w.press(m, w.focus)
		}
	}
}

func (w *renameWindow) edited(m *Model, r tui.EditorResult) {
	if r.Changed {
		w.problem = ""
	}
	if r.Copy {
		m.clip = r.Text
	}
	if r.Paste {
		m.pasteKey()
	}
	m.relayout()
}

func (w *renameWindow) paste(m *Model, text string) {
	if w.focus == renameText {
		res, _ := w.editor.Paste(text)
		w.edited(m, res)
	}
}

func (w *renameWindow) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep:
		if !g.Sideways {
			w.editor.Wheel(g.Steps)
			m.dirty = true
		}
	case t.action == renameText:
		w.textGesture(m, g)
	case t.kind == onOutside:
		if g.Kind == Click {
			w.cancel(m)
		}
	case t.kind == onItem && clicked(g):
		w.press(m, t.action)
	}
}

// textGesture places the cursor and selects in the names, and moves their bar.
func (w *renameWindow) textGesture(m *Model, g Gesture) {
	_, targets := w.view(w.layout(m).text)
	switch {
	case m.grip.Kit(targets, g, g.X, g.Y):
	case clicked(g):
		mouse := tui.NewMouseMap(targets, true, nil)
		click := tea.MouseClickMsg(mouseAt(g, g.X, g.Y))
		if w.editor.Mouse(mouse, click) {
			w.editor.Mouse(mouse, tea.MouseReleaseMsg(click))
		}
	case g.Button == Left:
		dragEditor(w.editor, targets, g)
	default:
		return
	}
	w.focus = renameText
	m.relayout()
}

func (w *renameWindow) gone(*Model) bool { return w.lost() }
