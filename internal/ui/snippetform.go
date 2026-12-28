package ui

import (
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	snippetFormWidth  = 84
	snippetLargeWidth = 120
	snippetRowsMost   = 8 // of the text before it scrolls

	// The buttons in the foot, as the rows of their surfaces.
	snippetSave   = -1
	snippetCancel = -2

	// Parts of the form that can have the keyboard. Buttons are named by what they do.
	partName   = "name"
	partText   = "text"
	partFile   = "file"
	partArgs   = "args"
	partTag    = "tag"
	partSave   = "save"
	partCancel = "cancel"
)

// snippetForm makes a new snippet or changes one.
type snippetForm struct {
	book    snippetBook
	old     *snippetEntry    // nil for a new one
	base    snippets.Snippet // holds what the form does not ask for
	replace string           // the source of the original, for a version of one's own
	origin  *snippetEntry    // that original

	name, tag renaming
	// file and args are those of a script, tail the line breaks its file ends with.
	file, args renaming
	tail       string
	text       *tui.Editor
	styles     tui.Styles // with the icons, as of the last layout
	kind       string
	shell      string
	os         []string
	tags       []string
	vars       map[string]*snippetVar
	in         string // the source it is saved in
	start      snippetValues

	focus  string
	big    bool
	top    int  // the first row of the content that shows
	follow bool // the content scrolls to the part with the keyboard
	note   string
	warned bool // the text looks like a secret, and saving once more keeps it
	alone  bool // it was not opened from the list
}

// snippetValues are what the form showed when it opened.
type snippetValues struct {
	name, text, kind, shell, in string
	file, args                  string
	tags, os                    []string
}

func newSnippetEditor(text string) (*tui.Editor, error) {
	keys, ids := look.EditorKeys()
	// The field of a form has neither search nor saving of its own.
	ids.Find, ids.Back, ids.Save = "", "", ""
	translator, err := tui.NewTranslator(i18n.English, i18n.Catalogs[tui.TextID]{}, keys)
	if err != nil {
		return nil, err
	}
	e, err := tui.NewEditor(tui.EditorSpec{Keys: ids, MaxBytes: maxPrompt, Wrap: true, FieldLook: tui.FieldsFlat}, keys, translator)
	if err != nil {
		return nil, err
	}
	if err := e.Load(text); err != nil {
		return nil, err
	}
	e.Update(tea.KeyPressMsg{Code: tea.KeyEnd, Mod: tea.ModCtrl}) // to go on writing
	return e, nil
}

// editSnippet opens the form with old, nil for a new snippet. Editing one of a
// source that is not written to makes a version of one's own.
func (m *Model) editSnippet(b snippetBook, old *snippetEntry) {
	f := &snippetForm{book: b, old: old, focus: partName, in: ownSource, kind: snippets.KindCommand, shell: b.shell}
	if old != nil {
		f.base, f.in = old.Snippet, old.source
		f.kind, f.shell = old.KindOf(), old.ShellOf()
		if old.script() {
			f.kind, f.shell = kindScript, b.shell
			if err := f.loadScript(*old); err != nil {
				m.inform("Not possible", "The script cannot be edited: "+clean(err.Error(), false))
				return
			}
		}
		if !b.canWrite(old.source) {
			f.replace, f.origin, f.old, f.in = old.source, old, nil, ownSource
			f.base.Replaces = old.source + "/" + old.ID
		}
	}
	m.openSnippetForm(f)
}

// saveSelection opens the form for a new snippet with the text selected in the
// pane, if any.
func (m *Model) saveSelection(pane state.ID) {
	text := ""
	if m.mark.pane == pane && m.mark.text != nil {
		text = *m.mark.text
	}
	b := m.readSnippets(pane)
	if !b.writable() {
		m.clearSelection()
		m.listSnippets(b, "") // says why
		return
	}
	f := &snippetForm{book: b, focus: partName, in: ownSource, kind: snippets.KindCommand, shell: b.shell, alone: true}
	if m.client.Pane(pane).Agent != "" {
		f.kind = snippets.KindText
	}
	f.base.Command = text
	m.openSnippetForm(f)
	if m.mark.pane == pane && m.mark.text == nil {
		// The form is open already, so that no key goes to the program.
		m.selectedText(pane, func(text string) { f.fill(m, text) })
	}
	m.clearSelection()
}

// fill puts in the text that was not known when the form opened.
func (f *snippetForm) fill(m *Model, text string) {
	if f.text == nil || f.body() != "" {
		return
	}
	if err := f.text.Load(strings.TrimRight(text, "\n")); err != nil {
		f.say(m, "The selected text cannot be used: "+err.Error())
		return
	}
	f.syncVars()
	f.start.text = f.body()
	m.relayout()
}

// openSnippetForm fills in what base holds and shows the form.
func (m *Model) openSnippetForm(f *snippetForm) {
	f.name = field(f.base.Name)
	text := strings.TrimRight(f.base.Command, "\n")
	editor, err := newSnippetEditor(text)
	if err != nil {
		m.inform("Not possible", "The snippet cannot be edited: "+err.Error())
		return
	}
	f.text = editor
	f.os, f.tags = slices.Clone(f.base.OS), slices.Clone(f.base.Tags)
	f.loadVars()
	if f.old == nil && f.origin == nil {
		f.tail = "\n"
	}
	f.start = f.values()
	m.show(f)
}

func (f *snippetForm) body() string {
	text, _ := f.text.Snapshot()
	return strings.TrimRight(text, "\n")
}

func (f *snippetForm) values() snippetValues {
	return snippetValues{f.name.String(), f.body(), f.kind, f.shell, f.in, f.file.String(), f.args.String(),
		slices.Clone(f.tags), slices.Clone(f.os)}
}

// modified reports that closing would lose something.
func (f *snippetForm) modified() bool {
	now := f.values()
	return now.name != f.start.name || now.text != f.start.text || now.kind != f.start.kind || now.shell != f.start.shell ||
		now.in != f.start.in || now.file != f.start.file || now.args != f.start.args || !slices.Equal(now.tags, f.start.tags) || !slices.Equal(now.os, f.start.os) ||
		strings.TrimSpace(f.tag.String()) != "" || f.varsModified()
}

func (f *snippetForm) say(m *Model, note string) {
	f.note = note
	m.relayout()
}

// cancel closes the form, asking first if that would lose something.
func (f *snippetForm) cancel(m *Model) {
	if !f.modified() {
		f.leave(m)
		return
	}
	m.show(&dialog{
		title: "Discard changes?", lines: []string{"Your changes to the snippet will be lost."},
		buttons: []string{"Keep editing", "Discard"}, picks: []func(*Model){nil, f.leave}, under: f,
	})
}

// leave goes back to where the form was opened.
func (f *snippetForm) leave(m *Model) {
	if f.alone {
		m.closePopup()
		return
	}
	key := ""
	if f.old != nil {
		key = f.old.key()
	}
	m.listSnippets(m.readSnippets(f.book.pane), key)
}

func (m *Model) askDeleteSnippet(b snippetBook, e snippetEntry) {
	if !b.canWrite(e.source) {
		m.inform("Nothing deleted", "You cannot write to "+clean(b.label(e.source), false)+".")
		return
	}
	under, lines := m.pop, []string{clean(e.Name, false), "Its file in the shared folder is deleted."}
	if note := b.deleteNote(e); note != "" {
		lines = append(lines, note)
	}
	m.show(&dialog{title: "Delete snippet?", under: under, buttons: []string{"Delete", "Cancel"}, lines: lines,
		accept: func(m *Model) {
			var err error
			if e.script() {
				err = b.sources[e.source].RemoveScript(e.ID, e.Revision)
			} else {
				err = b.sources[e.source].Remove(e.ID, e.Revision)
			}
			m.syncSnippetsSoon()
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
