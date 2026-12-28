package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The keyboard and the mouse of the form of a snippet.

func (f *snippetForm) key(m *Model, k tea.Key) {
	switch {
	case keyName(k) == "ctrl+s":
		if !k.IsRepeat {
			f.save(m)
		}
	case k.Code == tea.KeyTab && k.Mod&^tea.ModShift == 0:
		f.move(m, k.Mod&tea.ModShift != 0)
	case f.focus == partText && f.editorKey(m, k):
	case k.Code == tea.KeyEscape:
		f.cancel(m)
	case f.focus == partSave || f.focus == partCancel:
		f.footKey(m, k)
	default:
		f.partKey(m, k)
	}
}

// editorKey gives a key to the text and reports whether it took it.
func (f *snippetForm) editorKey(m *Model, k tea.Key) bool {
	before := f.values()
	res, handled := f.text.Update(tea.KeyPressMsg(k))
	if handled {
		f.edited(m, res, before)
	}
	return handled
}

func (f *snippetForm) edited(m *Model, r tui.EditorResult, before snippetValues) {
	if r.Copy {
		m.clip = r.Text
	}
	if r.Paste {
		m.pasteKey()
	}
	f.syncVars()
	f.follow = true
	f.settle(m, before)
	if r.Err != nil {
		f.sayAt(partText, look.LevelWarning, "The text would become too long.")
		m.relayout()
	}
}

func (f *snippetForm) footKey(m *Model, k tea.Key) {
	switch {
	case k.Code != tea.KeyEnter && k.Code != tea.KeyKpEnter && k.Code != tea.KeySpace:
	case f.focus == partSave:
		f.save(m)
	default:
		f.cancel(m)
	}
}

// partKey is for a field to type in or a button of the content.
func (f *snippetForm) partKey(m *Model, k tea.Key) {
	part, ok := f.part(m, f.focus)
	if !ok {
		return
	}
	enter, before := k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter, f.values()
	if f.revealPart(m, part, k) {
		return
	}
	switch {
	case part.field == nil:
		if enter || k.Code == tea.KeySpace {
			f.press(m, part)
		}
		return
	case f.focus == partTag && enter:
		f.commitTags(true)
	case f.focus == partTag && k.Code == tea.KeyBackspace && f.tag.String() == "":
		if n := len(f.tags); n > 0 {
			f.tags = f.tags[:n-1]
		}
	case enter:
		f.move(m, false)
		return
	default:
		part.field.edit(m, k)
		f.commitTags(false)
		f.syncVars()
	}
	f.follow = true
	f.settle(m, before)
}

// revealPart scrolls the part with the keyboard back into view for a key that would act on it, and reports whether it
// was out of it.
func (f *snippetForm) revealPart(m *Model, part formPart, k tea.Key) bool {
	acts := k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter || part.field == nil && k.Code == tea.KeySpace ||
		f.focus == partTag && k.Code == tea.KeyBackspace
	if !acts || f.shown(f.layout(m), part.r).Height > 0 {
		return false
	}
	f.follow = true
	m.relayout()
	return true
}

// order are the parts that can have the keyboard, as tab goes through them.
func (f *snippetForm) order(m *Model) []string {
	var out []string
	for _, p := range f.layout(m).parts {
		if p.key != "" {
			out = append(out, p.key)
		}
	}
	return append(out, partCancel, partSave)
}

func (f *snippetForm) move(m *Model, back bool) {
	order := f.order(m)
	by := 1
	if back {
		by = len(order) - 1
	}
	f.focus = order[(max(slices.Index(order, f.focus), 0)+by)%len(order)]
	f.follow = true
	m.relayout()
}

// press does what a button of the content says. The keyboard stays where it
// is, unless that is gone afterwards.
func (f *snippetForm) press(m *Model, p formPart) {
	before := f.values()
	p.act()
	if !slices.Contains(f.order(m), f.focus) {
		f.focus = partTag
	}
	f.follow = true
	f.settle(m, before)
}

func (f *snippetForm) part(m *Model, key string) (formPart, bool) {
	parts := f.layout(m).parts
	i := slices.IndexFunc(parts, func(p formPart) bool { return p.key == key })
	if i < 0 {
		return formPart{}, false
	}
	return parts[i], true
}

func (f *snippetForm) paste(m *Model, text string) {
	if f.focus == partText {
		before := f.values()
		res, _ := f.text.Paste(text)
		f.edited(m, res, before)
		return
	}
	if part, ok := f.part(m, f.focus); ok && part.field != nil {
		before := f.values()
		part.field.Insert(text)
		f.commitTags(false)
		f.syncVars()
		f.follow = true
		f.settle(m, before)
	}
}

func (f *snippetForm) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep:
		f.wheel(m, t, g)
	case t.action == partText && f.textGesture(m, g):
	case t.kind == onOutside:
		if g.Kind == Click {
			f.cancel(m)
		}
	case t.kind == onItem:
		f.itemGesture(m, t, g)
	}
}

func (f *snippetForm) itemGesture(m *Model, t target, g Gesture) {
	switch {
	case t.row == snippetSave:
		if clicked(g) {
			f.save(m)
		}
		return
	case t.row == snippetCancel:
		if clicked(g) {
			f.cancel(m)
		}
		return
	}
	part, ok := f.part(m, t.action)
	switch {
	case !ok:
	case part.field != nil:
		if m.fieldGesture(part.field, g) {
			f.focus, f.follow = part.key, true
			m.relayout()
		}
	case clicked(g):
		f.press(m, part)
	}
}

func (f *snippetForm) wheel(m *Model, t target, g Gesture) {
	switch {
	case g.Sideways:
	case t.action == partText && f.wheelText(m, g.Steps):
		m.dirty = true
	default:
		f.top, f.follow = f.top+g.Steps*wheelRows, false
		m.relayout()
	}
}

// wheelText scrolls the text and reports whether it moved. At its end the form around it goes on.
func (f *snippetForm) wheelText(m *Model, steps int) bool {
	l := f.layout(m)
	i := slices.IndexFunc(l.parts, func(p formPart) bool { return p.key == partText })
	if i < 0 {
		return false
	}
	r := f.shown(l, l.parts[i].r)
	if r.Height == 0 || r.Width == 0 {
		return false
	}
	before, _ := f.textView(r)
	f.text.Wheel(steps)
	after, _ := f.textView(r)
	return !slices.Equal(before, after)
}

// textGesture places the cursor and selects in the text, and moves its bar.
func (f *snippetForm) textGesture(m *Model, g Gesture) bool {
	targets := f.textTargets(m)
	switch {
	case targets == nil:
		return false
	case m.grip.Kit(targets, g, g.X, g.Y):
	case clicked(g):
		mouse := tui.NewMouseMap(targets, true, nil)
		click := tea.MouseClickMsg(mouseAt(g, g.X, g.Y))
		if f.text.Mouse(mouse, click) {
			f.text.Mouse(mouse, tea.MouseReleaseMsg(click))
		}
	case g.Button == Left:
		dragEditor(f.text, targets, g)
	default:
		return false
	}
	f.focus = partText
	m.relayout()
	return true
}
