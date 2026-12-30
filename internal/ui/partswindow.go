package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The keyboard, the mouse and the scrolling of a window whose content is made of parts, shared by the windows that
// make secrets.

// partsContent is what such a window shows and does.
type partsContent interface {
	frame(m *Model) popupWindow
	build(m *Model, width int) partBuild
	act(m *Model, key string) // a button of the head or the foot
	changed(m *Model)         // a field was typed into
	cancel(m *Model)
	tip(key string) string // of a part
	// hint stands at the left of the foot, "" for none.
	hint() string
}

type partsWindow struct {
	of    partsContent
	focus string // the key of the part or button with the keyboard
	main  string // the key of the main button, which ctrl+enter presses
	top   int
	moved bool // the content is scrolled to the focus
}

type partsLayout struct {
	windowLayout
	parts []formPart
	total int
}

func windowChoice(key, label, tip string, focus string) windowButton {
	return windowButton{label: label, surface: "secret:" + key, target: target{kind: onItem, action: key, tip: tip},
		chosen: focus == key}
}

func (w *partsWindow) layout(m *Model) partsLayout {
	win := w.of.frame(m)
	width := max(win.room(m)-1, 1) // the column beside is for the mark of the scrolling
	b := w.of.build(m, width)
	if hint := w.of.hint(); hint != "" && m.narrow() { // the foot has no room for it there
		b.y++
		b.label(hint)
	}
	win.rows = b.y
	l := partsLayout{windowLayout: win.layout(m), parts: b.parts, total: b.y}
	l.content.Width = max(l.content.Width-1, 0)
	w.top = keepInView(l.parts, w.focus, w.moved, w.top, l.content.Height, l.total)
	return l
}

func (w *partsWindow) part(m *Model, key string) (formPart, bool) {
	parts := w.layout(m).parts
	i := slices.IndexFunc(parts, func(p formPart) bool { return p.key == key })
	if i < 0 {
		return formPart{}, false
	}
	return parts[i], true
}

// order are the parts and buttons that can have the keyboard, as tab goes through them.
func (w *partsWindow) order(m *Model) []string {
	l := w.layout(m)
	var out []string
	for _, p := range l.parts {
		if p.key != "" {
			out = append(out, p.key)
		}
	}
	for _, b := range l.manage {
		out = append(out, b.target.action)
	}
	for _, i := range footOrder(l.buttons) {
		out = append(out, l.buttons[i].target.action)
	}
	return out
}

func (w *partsWindow) move(m *Model, by int) {
	order := w.order(m)
	at := max(slices.Index(order, w.focus), 0)
	w.focus, w.moved = order[((at+by)%len(order)+len(order))%len(order)], true
	m.relayout()
}

func (w *partsWindow) scroll(m *Model, by int) {
	w.top, w.moved = max(w.top+by, 0), false
	m.relayout()
}

// press does what the part or button key stands for.
func (w *partsWindow) press(m *Model, key string) {
	if p, ok := w.part(m, key); ok {
		if p.act != nil {
			p.act()
		}
	} else {
		w.of.act(m, key)
	}
	m.relayout()
}

func (w *partsWindow) key(m *Model, k tea.Key) {
	switch {
	case keyName(k) == "ctrl+enter":
		if !k.IsRepeat {
			w.of.act(m, w.main)
		}
	case k.Code == tea.KeyEscape:
		w.of.cancel(m)
	case k.Code == tea.KeyTab:
		if k.Mod&tea.ModShift != 0 {
			w.move(m, -1)
		} else {
			w.move(m, 1)
		}
	case k.Code == tea.KeyPgUp || k.Code == tea.KeyKpPgUp:
		w.scroll(m, -wheelRows)
	case k.Code == tea.KeyPgDown || k.Code == tea.KeyKpPgDown:
		w.scroll(m, wheelRows)
	default:
		w.partKey(m, k)
	}
}

// partKey is for the field or button with the keyboard.
func (w *partsWindow) partKey(m *Model, k tea.Key) {
	enter := k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter
	switch part, ok := w.part(m, w.focus); {
	case ok && part.field != nil:
		if enter {
			w.of.act(m, w.main)
			return
		}
		part.field.edit(m, k)
		w.moved = true
		w.of.changed(m)
		m.relayout()
	case enter || k.Code == tea.KeySpace:
		if !k.IsRepeat {
			w.press(m, w.focus)
		}
	case k.Code == tea.KeyLeft || k.Code == tea.KeyUp:
		w.move(m, -1)
	case k.Code == tea.KeyRight || k.Code == tea.KeyDown:
		w.move(m, 1)
	}
}

func (w *partsWindow) paste(m *Model, text string) {
	if p, ok := w.part(m, w.focus); ok && p.field != nil {
		p.field.Insert(text)
		w.of.changed(m)
		m.relayout()
	}
}

func (w *partsWindow) place(m *Model, add func(Surface, target)) {
	l := w.layout(m)
	l.windowLayout.place(m, add)
	for _, p := range l.parts {
		if r := shownPart(l.content, w.top, p.r); r.Height > 0 && p.key != "" {
			add(Surface{ID: "secret:" + p.key, Rect: r}, target{kind: onItem, action: p.key, tip: w.of.tip(p.key)})
		}
	}
}

func (w *partsWindow) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep:
		if !g.Sideways {
			w.scroll(m, g.Steps*wheelRows)
		}
	case t.kind == onOutside:
		if g.Kind == Click {
			w.of.cancel(m)
		}
	case t.kind != onItem:
	default:
		if p, ok := w.part(m, t.action); ok && p.field != nil {
			if m.fieldGesture(p.field, g) {
				w.focus = p.key
				m.relayout()
			}
		} else if clicked(g) {
			w.focus = t.action
			w.press(m, t.action)
		}
	}
}

func (w *partsWindow) bars(m *Model) []Bar {
	l := w.layout(m)
	bar := look.Scrollbar{Total: l.total, Height: l.content.Height, Top: w.top}
	return []Bar{{X: l.content.X + l.content.Width, Y: l.content.Y, Scrollbar: bar, Move: func(top int) {
		w.top, w.moved = top, false
		m.relayout()
	}}}
}

func (w *partsWindow) draw(m *Model, c *canvas) *tea.Cursor {
	l := w.layout(m)
	l.windowLayout.draw(m, c)
	cursor := drawParts(c, l.content, w.top, l.parts)
	drawScrollMark(c, l.content, w.top, l.total)
	if hint := w.of.hint(); hint != "" && !m.narrow() {
		left, row := l.content.X+l.content.Width, 0
		for _, r := range l.buttonsAt {
			if r.Height > 0 && r.X < left {
				left, row = r.X, r.Y
			}
		}
		if left-l.content.X > len(hint)+1 {
			c.line(l.content.X, row, len(hint), span{hint, look.Current().Quiet})
		}
	}
	return cursor
}

// text adds wrapped rows of text in style.
func (b *partBuild) text(text string, style uv.Style) {
	for _, row := range wrapped(b.m, text, b.width) {
		b.line(span{row, style})
	}
}
