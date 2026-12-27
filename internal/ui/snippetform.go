package ui

import (
	"errors"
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
	old    *snippetEntry    // nil for a new one
	base   snippets.Snippet // holds what the form does not ask for
	fields [snippetFields]renaming
	start  [snippetFields]string // as they were opened
	focus  int
	note   string
}

func (m *Model) editSnippet(b snippetBook, old *snippetEntry) {
	f := &snippetForm{book: b, old: old}
	if old == nil && b.shell == snippets.ShellPowerShell {
		f.base.Shell = b.shell
	}
	// The text may have several lines, which its field keeps.
	f.fields[snippetText].Breaks = true
	if old != nil {
		f.base = old.Snippet
		for i, text := range []string{old.Name, old.Command, strings.Join(old.Tags, ", ")} {
			if i == snippetText {
				f.fields[i].Insert(strings.TrimRight(text, "\n"))
			} else {
				f.fields[i] = field(text)
			}
			f.start[i] = f.fields[i].String()
		}
	}
	m.show(f)
}

// apply takes over the fields that were changed, so that what a field cannot
// show stays in the file as it is.
func (f *snippetForm) apply(s *snippets.Snippet) {
	changed := func(i int) (string, bool) {
		text := f.fields[i].String()
		return text, f.old == nil || text != f.start[i]
	}
	if v, ok := changed(snippetName); ok {
		s.Name = strings.TrimSpace(v)
	}
	if v, ok := changed(snippetText); ok {
		s.Command = strings.TrimRight(v, "\n")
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
	switch _, err := s.Needs(); {
	case errors.Is(err, snippets.ErrQuoted):
		f.say(m, "A {{name}} must not stand in quotes, its value is quoted by itself.")
		return
	case err != nil:
		f.say(m, "Not saved: "+err.Error())
		return
	}
	saved, err := f.write(s)
	switch {
	case errors.Is(err, snippets.ErrChanged):
		f.reread(m)
	case err != nil:
		f.say(m, "Not saved: "+err.Error())
	default:
		m.listSnippets(m.readSnippets(f.book.pane), saved.key())
	}
}

// write adds s to the own source or puts it in place of the one that is edited.
func (f *snippetForm) write(s snippets.Snippet) (snippetEntry, error) {
	name := ownSource
	if f.old != nil {
		name = f.old.source
	}
	var stored snippets.Stored
	var err error
	if f.old == nil {
		stored, err = f.book.sources[name].Add(s)
	} else {
		stored, err = f.book.sources[name].Change(f.old.ID, f.old.Revision, s)
	}
	return snippetEntry{name, stored}, err
}

// reread waits for another save after the file has changed meanwhile.
func (f *snippetForm) reread(m *Model) {
	now := m.readSnippets(f.book.pane)
	switch {
	case !now.writable():
		m.listSnippets(now, "")
	default:
		f.book = now
		e, ok := now.find(f.old.key())
		if !ok {
			f.old = nil
			f.say(m, "The snippet was removed meanwhile. Save again to add it.")
			return
		}
		f.old, f.base = &e, e.Snippet
		f.say(m, "The file changed meanwhile and nothing was written. Save again to write your change.")
	}
}

func (f *snippetForm) say(m *Model, note string) {
	f.note = note
	m.relayout()
}

func (f *snippetForm) cancel(m *Model) {
	key := ""
	if f.old != nil {
		key = f.old.key()
	}
	m.listSnippets(m.readSnippets(f.book.pane), key)
}

func (m *Model) askDeleteSnippet(b snippetBook, e snippetEntry) {
	under := m.pop
	m.show(&dialog{title: "Delete snippet?", under: under, buttons: []string{"Delete", "Cancel"},
		lines: []string{clean(e.Name, false), "Its file in the shared folder is deleted."},
		accept: func(m *Model) {
			err := b.sources[e.source].Remove(e.ID, e.Revision)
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
		f.fields[f.focus].edit(m, k)
		f.say(m, "")
	}
}

func (f *snippetForm) paste(m *Model, text string) {
	f.fields[f.focus].Insert(text)
	f.say(m, "")
}

func (f *snippetForm) gesture(m *Model, t target, g Gesture) {
	switch {
	case t.kind == onItem && t.row < snippetFields:
		if m.fieldGesture(&f.fields[t.row], g) {
			f.focus = t.row
			m.relayout()
		}
	case g.Kind != Click:
	case t.kind == onOutside:
		f.cancel(m)
	case g.Button != Left || t.kind != onItem:
	case t.row == snippetSave:
		f.save(m)
	case t.row == snippetCancel:
		f.cancel(m)
	}
}

type snippetFormLayout struct {
	windowLayout
	notes  []string
	fields [snippetFields]Rect // each below its label
	note   Rect
}

func (f *snippetForm) window() popupWindow {
	title := "Edit snippet"
	if f.old == nil {
		title = "New snippet"
	}
	return popupWindow{title: title, width: snippetFormWidth, buttons: []windowButton{
		formButton("Save", snippetSave, true), formButton("Cancel", snippetCancel, false),
	}}
}

func (f *snippetForm) layout(m *Model) snippetFormLayout {
	w := f.window()
	var l snippetFormLayout
	if f.note != "" {
		l.notes = wrapped(m, clean(f.note, false), w.room(m))
	}
	w.rows = snippetFields*(1+fieldRows) + len(l.notes)
	l.windowLayout = w.layout(m)
	in := l.content
	field := fieldHeight(in.Height, w.rows)
	line := func(y, height int) Rect {
		return Rect{in.X, in.Y + y, in.Width, max(min(height, in.Height-y), 0)}
	}
	for i := range snippetFields {
		l.fields[i] = line(i*(1+field)+1, field)
	}
	l.note = line(snippetFields*(1+field), len(l.notes))
	return l
}

func (f *snippetForm) place(m *Model, add func(Surface, target)) {
	l := f.layout(m)
	l.windowLayout.place(m, add)
	for row, r := range l.fields {
		if r.Width > 0 && r.Height > 0 {
			add(Surface{ID: "form:" + strconv.Itoa(row), Rect: r}, target{kind: onItem, row: row})
		}
	}
}

func (f *snippetForm) draw(m *Model, c *canvas) *tea.Cursor {
	l := f.layout(m)
	l.windowLayout.draw(m, c)
	var cursor *tea.Cursor
	for i, r := range l.fields {
		if r.Height == 0 {
			continue
		}
		label := snippetLabels[i]
		if i == snippetText {
			label += "  {{name}} asks for a value"
		}
		c.line(r.X, r.Y-1, r.Width, span{label, look.Current().Quiet})
		if at := m.drawField(c, r, &f.fields[i], "", i == f.focus); at != nil {
			cursor = at
		}
	}
	for i := range l.note.Height {
		c.line(l.note.X, l.note.Y+i, l.note.Width, span{text: l.notes[i]})
	}
	return cursor
}
