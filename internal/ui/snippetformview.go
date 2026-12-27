package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const wheelRows = 3

// The window of the form: its content scrolls above the notes and the buttons.

type snippetFormLayout struct {
	windowLayout
	parts []formPart
	view  Rect // where the parts show
	notes []formNote
	total int // rows of the content
}

type formNote struct {
	text  string
	style uv.Style
}

// warning is what the form says about a text that looks like a secret.
func (f *snippetForm) warning() string {
	if f.warned && secretText.MatchString(f.body()) {
		return "This looks like a password or token. It would stay in the history of the repository. " +
			"Better ask for it with {{token}}."
	}
	return ""
}

func (f *snippetForm) window(m *Model) popupWindow {
	title := "Edit snippet"
	if f.old == nil && f.replace == "" {
		title = "New snippet"
	}
	save := "Save"
	if f.warning() != "" {
		save = "Save anyway"
	}
	w := popupWindow{title: title, width: snippetFormWidth, fills: true, buttons: []windowButton{
		formButton(save, snippetSave, true), formButton("Cancel", snippetCancel, false),
	}}
	w.buttons[1].chosen = f.focus == partCancel
	if f.big {
		w.width, w.height = snippetLargeWidth, m.height
	}
	if f.replace != "" {
		w.aside = f.ownNote()
		if m.method.StringWidth(w.title+" "+w.aside+windowClose) > w.room(m) {
			w.aside = ""
		}
	}
	return w
}

func (f *snippetForm) ownNote() string {
	return "your own version, it replaces the one from " + clean(f.book.label(f.replace), false)
}

func (f *snippetForm) notes(m *Model, width int) []formNote {
	var out []formNote
	add := func(text string, style uv.Style) {
		if text != "" {
			for _, line := range wrapped(m, clean(text, false), width) {
				out = append(out, formNote{line, style})
			}
		}
	}
	add(f.note, uv.Style{})
	add(f.warning(), changedStyle())
	return out
}

func (f *snippetForm) layout(m *Model) snippetFormLayout {
	w := f.window(m)
	// The column beside the content is for the mark of its scrolling.
	width := max(w.room(m)-1, 1)
	var l snippetFormLayout
	l.notes = f.notes(m, width)
	// First as if the screen were all view, to know how high the window wants to be.
	all := f.build(m, width, w.aside == "" && f.replace != "", m.height)
	w.rows = all.y + len(l.notes)
	l.windowLayout = w.layout(m)
	in := l.content
	l.view = Rect{in.X, in.Y, max(in.Width-1, 0), max(in.Height-len(l.notes), 0)}
	b := f.build(m, width, w.aside == "" && f.replace != "", l.view.Height)
	l.parts, l.total = b.parts, b.y
	f.scroll(l)
	return l
}

// scroll keeps the part with the keyboard in the view while it follows.
func (f *snippetForm) scroll(l snippetFormLayout) {
	i := slices.IndexFunc(l.parts, func(p formPart) bool { return p.key == f.focus })
	if f.follow && i >= 0 {
		r := l.parts[i].r
		// The label above it stays in sight.
		f.top = max(min(f.top, r.Y-1), r.Y+r.Height-l.view.Height)
		f.top = min(f.top, r.Y)
	}
	f.top = max(min(f.top, l.total-l.view.Height), 0)
}

// shown is where a part is on the screen, empty if it has scrolled away.
func (f *snippetForm) shown(l snippetFormLayout, r Rect) Rect {
	y0, y1 := max(r.Y-f.top, 0), min(r.Y+r.Height-f.top, l.view.Height)
	if y1 <= y0 {
		return Rect{}
	}
	return Rect{l.view.X + r.X, l.view.Y + y0, r.Width, y1 - y0}
}

func (f *snippetForm) place(m *Model, add func(Surface, target)) {
	l := f.layout(m)
	l.windowLayout.place(m, add)
	for _, p := range l.parts {
		r := f.shown(l, p.r)
		switch {
		case r.Height == 0:
		case p.key != "":
			add(Surface{ID: "form:" + p.key, Rect: r}, target{kind: onItem, action: p.key})
		}
	}
}

func (f *snippetForm) draw(m *Model, c *canvas) *tea.Cursor {
	l := f.layout(m)
	l.windowLayout.draw(m, c)
	var cursor *tea.Cursor
	for _, p := range l.parts {
		if r := f.shown(l, p.r); r.Height > 0 && p.draw != nil {
			if at := p.draw(c, r); at != nil {
				cursor = at
			}
		}
	}
	f.drawScroll(c, l)
	for i, n := range l.notes {
		if y := l.view.Y + l.view.Height + i; y < l.content.Y+l.content.Height {
			c.line(l.view.X, y, l.view.Width, span{n.text, n.style})
		}
	}
	f.drawFoot(m, c, l)
	return cursor
}

func (f *snippetForm) drawScroll(c *canvas, l snippetFormLayout) {
	height := l.view.Height
	if l.total <= height || height == 0 {
		return
	}
	size := max(height*height/l.total, 1)
	top := f.top * (height - size) / (l.total - height)
	for y := range size {
		c.line(l.view.X+l.view.Width, l.view.Y+top+y, 1, span{"┃", look.Current().Quiet})
	}
}

// drawFoot marks Save while it has the keyboard and says at the left what key
// saves.
func (f *snippetForm) drawFoot(m *Model, c *canvas, l snippetFormLayout) {
	save := l.buttonsAt[0]
	if f.focus == partSave {
		style := look.Current().ButtonAccent
		style.Underline = uv.UnderlineSingle
		c.line(save.X, save.Y, save.Width, span{" " + l.buttons[0].label + " ", style})
	}
	hint := "Ctrl+S saves"
	if cancel := l.buttonsAt[1]; !m.narrow() && cancel.Height > 0 && cancel.X-l.view.X > len(hint)+1 {
		c.line(l.view.X, cancel.Y, len(hint), span{hint, look.Current().Quiet})
	}
}

// textRows is how many rows the text takes, wrapped to width.
func (f *snippetForm) textRows(m *Model, width int) int {
	text, _ := f.text.Snapshot()
	// The last column is for the bar, and the one before it for the cursor.
	room, rows := max(width-2, 1), 0
	for _, line := range strings.Split(text, "\n") {
		used, n := 0, 1
		for _, r := range line {
			cells := tui.EditorDefaultTabWidth
			if r != '\t' {
				cells = m.method.StringWidth(string(r))
			}
			if used+cells > room && used > 0 {
				used, n = 0, n+1
			}
			used += cells
		}
		rows += n
	}
	return rows
}

// shownRows is how many rows of the text show.
func (f *snippetForm) shownRows(m *Model) int {
	l := f.layout(m)
	i := slices.IndexFunc(l.parts, func(p formPart) bool { return p.key == partText })
	if i < 0 {
		return 0
	}
	return f.shown(l, l.parts[i].r).Height
}

// textView draws the text into r, without the status row of the editor.
func (f *snippetForm) textView(r Rect) (lines []string, targets []tui.Target) {
	f.text.SetFocused(f.focus == partText)
	view, all := f.text.View(look.Styles(), r.Width, r.Height+1)
	lines = strings.Split(look.Restyle(view, all), "\n")
	for _, t := range all {
		if t.Rect.Y < r.Height {
			t.Rect.Height = min(t.Rect.Height, r.Height-t.Rect.Y)
			targets = append(targets, t)
		}
	}
	return lines[:min(len(lines), r.Height)], tui.OffsetTargets(targets, r.X, r.Y)
}

// textTargets are those of the text as it shows, nil while it does not.
func (f *snippetForm) textTargets(m *Model) []tui.Target {
	l := f.layout(m)
	i := slices.IndexFunc(l.parts, func(p formPart) bool { return p.key == partText })
	if i < 0 {
		return nil
	}
	r := f.shown(l, l.parts[i].r)
	if r.Height == 0 || r.Width == 0 {
		return nil
	}
	_, targets := f.textView(r)
	return targets
}
