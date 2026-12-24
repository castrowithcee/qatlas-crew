package ui

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const snippetFormWidth = 72

// The parts of the form, as the rows of its surfaces. The first are its fields.
const (
	snippetName = iota
	snippetText
	snippetTags
	snippetFields
	snippetSave   = snippetFields
	snippetCancel = snippetFields + 1
)

var snippetLabels = [snippetFields]string{"Name", "Text or command", "Tags, split by commas"}

// snippetForm makes a new snippet or changes one.
type snippetForm struct {
	book   snippetBook
	old    *snippets.Snippet // nil for a new one
	base   snippets.Snippet  // holds what the form does not ask for
	fields [snippetFields]renaming
	start  [snippetFields]string // as they were opened
	focus  int
	note   string
}

func (m *Model) editSnippet(b snippetBook, old *snippets.Snippet) {
	f := &snippetForm{book: b, old: old}
	if old == nil && b.shell == snippets.ShellPowerShell {
		f.base.Shell = b.shell
	}
	if old != nil {
		f.base = *old
		for i, text := range []string{old.Name, old.Command, strings.Join(old.Tags, ", ")} {
			f.fields[i] = field(text)
			f.start[i] = string(f.fields[i].text)
		}
	}
	m.show(f)
}

// apply takes over the fields that were changed, so that what a field cannot
// show stays in the file as it is.
func (f *snippetForm) apply(s *snippets.Snippet) {
	changed := func(i int) (string, bool) {
		text := string(f.fields[i].text)
		return text, f.old == nil || text != f.start[i]
	}
	if v, ok := changed(snippetName); ok {
		s.Name = strings.TrimSpace(v)
	}
	if v, ok := changed(snippetText); ok {
		s.Command = v
	}
	if v, ok := changed(snippetTags); ok {
		s.Tags = nil
		for _, tag := range strings.Split(v, ",") {
			if tag = strings.TrimSpace(tag); tag != "" {
				s.Tags = append(s.Tags, tag)
			}
		}
	}
}

func (f *snippetForm) save(m *Model) {
	s := f.base
	f.apply(&s)
	if s.Name == "" || strings.TrimSpace(s.Command) == "" {
		f.say(m, "A snippet needs a name and a text.")
		return
	}
	if _, _, err := snippets.PlaceholdersFor(s.ShellOf(), s.Command); err != nil {
		f.say(m, "A {{name}} must not stand in quotes, its value is quoted by itself.")
		return
	}
	var err error
	if f.old == nil {
		err = f.book.file.Apply(snippets.Add(s))
	} else {
		err = f.book.file.ApplyFrom(f.book.seen, snippets.Change(f.old.Name, func(p *snippets.Snippet) error {
			f.apply(p)
			return nil
		}))
	}
	switch {
	case errors.Is(err, snippets.ErrChanged):
		f.reread(m)
	case errors.Is(err, snippets.ErrExists):
		f.say(m, "Another snippet already has this name.")
	case err != nil:
		f.say(m, "Not saved: "+err.Error())
	default:
		m.listSnippets(m.readSnippets(f.book.pane), s.Name)
	}
}

// reread waits for another save after the file has changed meanwhile.
func (f *snippetForm) reread(m *Model) {
	now := m.readSnippets(f.book.pane)
	switch {
	case !now.writable():
		m.listSnippets(now, "")
	case !slices.ContainsFunc(now.all, func(s snippets.Snippet) bool { return s.Name == f.old.Name }):
		f.book, f.old = now, nil
		f.say(m, "The snippet was removed meanwhile. Save again to add it.")
	default:
		f.book = now
		f.say(m, "The file changed meanwhile and nothing was written. Save again to write your change.")
	}
}

func (f *snippetForm) say(m *Model, note string) {
	f.note = note
	m.relayout()
}

func (f *snippetForm) cancel(m *Model) {
	name := ""
	if f.old != nil {
		name = f.old.Name
	}
	m.listSnippets(m.readSnippets(f.book.pane), name)
}

func (m *Model) askDeleteSnippet(b snippetBook, name string) {
	under := m.pop
	m.show(&dialog{title: "Delete snippet?", under: under, buttons: []string{"Delete", "Cancel"},
		lines: []string{clean(name, false), "It is gone in Qatlas Files too."},
		accept: func(m *Model) {
			err := b.file.ApplyFrom(b.seen, snippets.Remove(name))
			m.listSnippets(m.readSnippets(b.pane), "")
			switch {
			case errors.Is(err, snippets.ErrChanged):
				m.inform("Nothing deleted", "The file changed meanwhile and was read again.")
			case err != nil:
				m.inform("Nothing deleted", err.Error())
			}
		}})
}

func (f *snippetForm) gone(*Model) bool { return false }

func (f *snippetForm) key(m *Model, k tea.Key) {
	switch {
	case k.Code == tea.KeyEscape:
		f.cancel(m)
	case k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter:
		f.save(m)
	case k.Code == tea.KeyTab:
		by := 1
		if k.Mod&tea.ModShift != 0 {
			by = snippetFields - 1
		}
		f.focus = (f.focus + by) % snippetFields
		m.relayout()
	default:
		f.fields[f.focus].edit(k)
		f.say(m, "")
	}
}

func (f *snippetForm) paste(m *Model, text string) {
	f.fields[f.focus].insert(text)
	f.say(m, "")
}

func (f *snippetForm) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind != Click:
	case t.kind == onOutside:
		f.cancel(m)
	case g.Button != Left || t.kind != onItem:
	case t.row == snippetSave:
		f.save(m)
	case t.row == snippetCancel:
		f.cancel(m)
	default:
		f.focus = t.row
		m.relayout()
	}
}

type snippetFormLayout struct {
	box   Rect
	notes []string
	parts [snippetCancel + 1]Rect
	note  Rect
}

func (f *snippetForm) layout(m *Model) snippetFormLayout {
	w := max(min(snippetFormWidth, m.width), 0)
	var l snippetFormLayout
	if f.note != "" {
		l.notes = wrapped(m, clean(f.note, false), w-4)
	}
	h := max(min(2*snippetFields+len(l.notes)+5, m.height), 0)
	l.box = Rect{(m.width - w) / 2, (m.height - h) / 2, w, h}
	x, width, bottom := l.box.X+2, max(w-4, 0), l.box.Y+l.box.Height-1
	line := func(y, height int) Rect { return Rect{x, y, width, max(min(height, bottom-y), 0)} }
	for i := range snippetFields {
		l.parts[i] = line(l.box.Y+2+2*i, 1)
	}
	y := l.box.Y + 1 + 2*snippetFields
	l.note = line(y, len(l.notes))
	buttons := line(y+len(l.notes)+1, 1)
	l.parts[snippetSave] = Rect{buttons.X, buttons.Y, min(6, buttons.Width), buttons.Height}
	l.parts[snippetCancel] = Rect{buttons.X + 8, buttons.Y, max(min(12, buttons.Width-8), 0), buttons.Height}
	return l
}

func (f *snippetForm) place(m *Model, add func(Surface, target)) {
	l := f.layout(m)
	placeFrame(m, l.box, add)
	for row, r := range l.parts {
		if r.Width > 0 && r.Height > 0 {
			add(Surface{ID: "form:" + strconv.Itoa(row), Rect: r}, target{kind: onItem, row: row})
		}
	}
}

func (f *snippetForm) draw(m *Model, c *canvas) *tea.Cursor {
	l := f.layout(m)
	title := "Edit snippet"
	if f.old == nil {
		title = "New snippet"
	}
	popupFrame(c, l.box, title)
	var cursor *tea.Cursor
	t := look.Current()
	for i := range snippetFields {
		r := l.parts[i]
		if r.Height == 0 || r.Width < 3 {
			continue
		}
		label := snippetLabels[i]
		if i == snippetText {
			label += "  {{name}} asks for a value"
		}
		c.line(r.X, r.Y-1, r.Width, span{label, t.Quiet})
		text, column := f.fields[i].shown(m, r.Width-2)
		style := t.Quiet
		if i == f.focus {
			style = t.Accent
			if x := r.X + 2 + column; x < m.width {
				cursor = tea.NewCursor(x, r.Y)
			}
		}
		c.line(r.X, r.Y, r.Width, span{"> ", style}, span{text: text})
	}
	for i := range l.note.Height {
		c.line(l.note.X, l.note.Y+i, l.note.Width, span{text: l.notes[i]})
	}
	for row, label := range map[int]string{snippetSave: " Save ", snippetCancel: " esc Cancel "} {
		style := t.Button
		if row == snippetSave {
			style = t.ButtonAccent
		}
		if r := l.parts[row]; r.Width > 0 && r.Height > 0 {
			c.line(r.X, r.Y, r.Width, span{label, style})
		}
	}
	return cursor
}
