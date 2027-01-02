package files

import (
	"context"
	"errors"
	"path"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// maxEdit is the largest text the editor takes: a file of UTF-16 grows as UTF-8.
	maxEdit = 2 << 20
)

// buffer is what is edited of a file. It stays until it is closed, whatever
// leaves the screen.
type buffer struct {
	editor *tui.Editor
	stop   context.CancelFunc // ends the coloring of editor
	// base is the revision the edits are made on, encoding and eol those of its
	// content, which saving keeps.
	base, encoding, eol string
	restored            bool // a draft differs from the file and was not saved yet

	disk    *api.FileContent // what the file holds now, if not base
	gone    bool             // the file is not there
	compare *compare         // the comparison on the screen, nil for the editor
	note    string           // the last thing to tell
	failed  bool             // the note is bad news

	owner string // of a file of somebody else
	sudo  bool   // only sudo can read it, so no draft of it is sent

	saving     bool
	saveWaits  bool   // for the draft under way
	saveOver   string // the revision it saves over
	closeAfter bool   // close once saved
	watching   bool
	gen        int // counts saves, older answers of watching are dropped

	draft   draftState
	closed  bool // to be removed once the server has dropped the draft
	changes int  // counts changes of the text

	formattable bool // a Markdown text short enough to show formatted

	places *places // of the values to fill, as last looked up
}

func (b *buffer) dirty() bool { return !b.closed && (b.restored || b.editor.Modified()) }

func (b *buffer) say(note string, failed bool) { b.note, b.failed = note, failed }

func (f *File) newEditor(life context.Context, text string) (*tui.Editor, error) {
	keys, ids := look.EditorKeys()
	translator, err := tui.NewTranslator(i18n.English, i18n.Catalogs[tui.TextID]{}, keys)
	if err != nil {
		return nil, err
	}
	spec := tui.EditorSpec{
		Keys: ids, MaxBytes: maxEdit, Numbers: true, Lists: isMarkdown(f.path),
		HighlightParts: f.colorer(life), HighlightCode: f.syntax.Highlight, MaxFormatBytes: maxFormatted,
	}
	e, err := tui.NewEditor(spec, keys, translator)
	if err != nil {
		return nil, err
	}
	return e, e.Load(text)
}

func isMarkdown(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".md" || ext == ".markdown"
}

// editable reports that the editor can open: for a text, or for a draft whose file is gone.
func (f *File) editable() bool {
	d := f.doc
	return d.view != nil && d.message == "" && !d.content.ReadOnly || d.gone && f.kept
}

// startEdit asks who edits the file.
func (f *File) startEdit() {
	d := f.doc
	if d.content.ReadOnly {
		d.note = archiveNote
		return
	}
	switch {
	case f.Editing() || f.opening || !f.editable() || f.host.EditedElsewhere():
		return
	case d.gone:
		f.editLost()
		return
	case d.sudo:
		// No external editor is started with sudo, and no draft is read or kept.
		f.offer(d, d.content, api.Draft{Available: true}, nil)
		return
	case f.space == "":
		f.load(d) // an external editor needs a space for its terminal
		return
	}
	f.opening = true
	at := f.at()
	at.Space = f.space
	direct(f, api.MethodFilesEdit, api.FilesEdit{FilesAt: at, Focus: true}, func(res api.FileEditing, err error) {
		f.opening = false
		if f.doc != d || !f.shown {
			return
		}
		switch {
		case err != nil:
			d.note = "Could not edit: " + reason(err)
		case !res.External:
			f.load(d)
		case res.Reason != "":
			f.host.Ask(ui.Question{
				Title: "External editor", Lines: []string{"It cannot start: " + res.Reason + "."},
				Choices: []ui.Choice{{Label: "Edit here", Msg: editHereMsg{d}}, {Label: "Cancel"}},
			})
		default:
			d.note = "Editing in a new tab."
			f.host.ToTerminal()
		}
	})
}

type editHereMsg struct{ doc *document }

// load reads the file again for the editor, then asks for a draft.
func (f *File) load(d *document) {
	if f.doc != d || f.opening {
		return
	}
	f.opening = true
	direct(f, api.MethodFilesRead, api.FilesRead{FilesAt: f.at()}, func(content api.FileContent, err error) {
		if err != nil || content.Status != api.FileText {
			f.opening = false
			why := "it is no longer a text file of a size to edit"
			if err != nil {
				why = reason(err)
			}
			d.note = "Could not open the file in the editor: " + why
			return
		}
		direct(f, api.MethodDraftRead, f.at(), func(draft api.Draft, draftErr error) {
			f.opening = false
			if f.doc == d && f.shown {
				f.offer(d, content, draft, draftErr)
			}
		})
	})
}

// editLost opens the draft of a file that is gone.
func (f *File) editLost() {
	d := f.doc
	f.opening = true
	direct(f, api.MethodDraftRead, f.at(), func(draft api.Draft, err error) {
		f.opening = false
		switch {
		case f.doc != d || !d.gone:
		case err != nil:
			d.note = "The draft cannot be read: " + reason(err) + "."
		case !draft.Found:
			f.kept = false
		default:
			if b := f.openDraft(d, draft); b != nil {
				b.gone = true
			}
		}
	})
}

type offered struct {
	doc     *document
	content api.FileContent
	draft   api.Draft
}

type restoreMsg struct {
	offered
	restore bool
}

// offer asks about a draft that was found, and else opens the editor.
func (f *File) offer(d *document, content api.FileContent, draft api.Draft, err error) {
	var note string
	switch {
	case err != nil:
		note = "The draft cannot be read: " + reason(err) + "."
	case !draft.Available:
		note = "Drafts are not kept here."
	case draft.Found:
		lines := []string{"Unsaved changes of " + f.path + " were kept."}
		if draft.Revision != content.Revision {
			lines = append(lines, "The file changed since then.")
		}
		o := offered{d, content, draft}
		f.host.Ask(ui.Question{Title: "Draft found", Lines: lines, Choices: []ui.Choice{
			{Label: "Restore", Msg: restoreMsg{o, true}}, {Label: "Discard", Msg: restoreMsg{o, false}},
			{Label: "Cancel"},
		}})
		return
	}
	if b := f.openFile(d, content); b != nil && note != "" {
		b.say(note, false)
		b.draft.off = true
	}
}

// restore takes the answer about a draft.
func (f *File) restore(msg restoreMsg) {
	c, d := msg.content, msg.draft
	if f.doc != msg.doc || f.Editing() {
		return
	}
	if !msg.restore {
		if b := f.openFile(msg.doc, c); b != nil {
			b.draft.kept = true
			f.dropDraft(b)
		}
		return
	}
	b := f.openDraft(msg.doc, d)
	if b == nil {
		return
	}
	b.foreign(c)
	b.restored = d.Text != c.Text || d.Revision != c.Revision
	if d.Revision != c.Revision {
		b.disk = &c
	}
	f.syncDraft(b)
}

// openFile edits what the file holds.
func (f *File) openFile(d *document, c api.FileContent) *buffer {
	b := f.openBuffer(d, c.Text)
	if b != nil {
		b.base, b.encoding, b.eol = c.Revision, c.Encoding, c.EOL
		b.foreign(c)
	}
	return b
}

// openDraft goes on with a draft, which the server has already.
func (f *File) openDraft(d *document, draft api.Draft) *buffer {
	b := f.openBuffer(d, draft.Text)
	if b != nil {
		b.base, b.encoding, b.eol = draft.Revision, draft.Encoding, draft.EOL
		b.restored, b.draft.kept, b.draft.stored = true, true, b.changes
	}
	return b
}

// openBuffer puts the editor on the screen.
func (f *File) openBuffer(d *document, text string) *buffer {
	life, stop := context.WithCancel(f.life)
	e, err := f.newEditor(life, text)
	if err != nil {
		stop()
		d.note = "Could not open the editor: " + err.Error()
		if errors.Is(err, tui.ErrEditorTooLarge) {
			d.note = "Too large to edit."
		}
		return nil
	}
	if d.view != nil {
		goToLine(e, f.firstLine(d)) // before it is formatted, where the keys skip lines
	}
	b := &buffer{editor: e, stop: stop, formattable: isMarkdown(f.path) && len(text) <= maxFormatted}
	b.draft.stored, b.draft.tried = -1, -1
	f.buf, f.kept = b, false
	return b
}

// foreign takes what content says about who may read and write the file.
func (b *buffer) foreign(content api.FileContent) {
	b.owner = content.Owner
	if content.Sudo {
		b.sudo, b.draft.off = true, true
	}
}

// maxSteps bounds the way of the cursor to the line that was read.
const maxSteps = 20_000

// goToLine moves the cursor of an editor, which only its keys can.
func goToLine(e *tui.Editor, line int) {
	line = min(line, maxSteps)
	for {
		at, column := e.Position()
		key := tea.KeyDown
		switch {
		case at == line:
			return
		case at > line:
			key = tea.KeyUp
		}
		e.Update(tea.KeyPressMsg{Code: key})
		if next, col := e.Position(); next == at && col == column {
			return
		}
	}
}

// remove takes a buffer away.
func (f *File) remove(b *buffer) {
	if f.buf == b {
		f.buf = nil
	}
}

// discard drops the changes and the draft, and shows the file again.
func (f *File) discard(b *buffer) {
	b.stop()
	b.closed, b.restored, b.closeAfter, b.saveWaits = true, false, false, false
	if f.buf == b {
		f.read()
	}
	f.syncDraft(b)
}

// close leaves the editor, asking about unsaved changes first.
func (f *File) close(b *buffer) {
	if !b.dirty() {
		f.discard(b)
		return
	}
	f.host.Ask(ui.Question{
		Title: "Unsaved changes", Lines: []string{f.path + " has unsaved changes."},
		Choices: []ui.Choice{
			{Label: "Save", Msg: closeMsg{b, true}}, {Label: "Discard", Msg: closeMsg{b, false}},
			{Label: "Cancel"},
		},
	})
}

type closeMsg struct {
	b    *buffer
	save bool
}

// isGone reports that the server says a file is not there.
func isGone(err error) bool {
	var e *proto.Error
	return errors.As(err, &e) && e.Code == api.CodeNotFound
}

// editResult does what the editor asks for.
func (f *File) editResult(b *buffer, r tui.EditorResult) {
	if r.Changed {
		f.changed(b)
	}
	if r.Err != nil {
		b.say("The file would become too large.", true)
	}
	if r.Copy {
		f.host.Copy(r.Text)
	}
	if r.Paste {
		f.host.Paste()
	}
}

func (f *File) changed(b *buffer) {
	b.changes++
	b.note = ""
	f.scheduleDraft(b)
}
