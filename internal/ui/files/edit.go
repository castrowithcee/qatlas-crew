package files

import (
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const (
	// maxEdit is the largest text the editor takes: a file of UTF-16 grows as UTF-8.
	maxEdit = 2 << 20

	keyIndent  tui.ActionID = "files.indent"
	keyOutdent tui.ActionID = "files.outdent"
)

// buffer is a file being edited. It is shared by the spaces that show it and
// stays until it is closed, whatever leaves the screen.
type buffer struct {
	root, path string
	editor     *tui.Editor
	// base is the revision the edits are made on, encoding and eol those of its
	// content, which saving keeps.
	base, encoding, eol string
	restored            bool // a draft differs from the file and was not saved yet

	disk    *api.FileContent // what the file holds now, if not base
	gone    bool             // the file is not there
	compare *compare         // the comparison on the screen, nil for the editor
	note    string           // the last thing to tell
	failed  bool             // the note is bad news

	saving     bool
	saveWaits  bool   // for the draft under way
	saveOver   string // the revision it saves over
	closeAfter bool   // close once saved
	watching   bool
	gen        int // counts saves, older answers of watching are dropped

	draft   draftState
	closed  bool // to be removed once the server has dropped the draft
	changes int  // counts changes of the text
}

func bufferKey(root, path string) string { return root + "\x00" + path }

func (b *buffer) at() api.FilesAt { return api.FilesAt{Root: b.root, Path: b.path} }

func (b *buffer) dirty() bool { return !b.closed && (b.restored || b.editor.Modified()) }

func (b *buffer) say(note string, failed bool) { b.note, b.failed = note, failed }

// editorKeys is the table of the keys of the editor, which may bind what the
// list does otherwise.
func editorKeys() (*tui.Keymap, tui.EditorKeys) {
	actions := tui.EditorActions()
	for _, a := range tui.StandardActions() {
		if a.ID == tui.ActionBack {
			actions = append(actions, a)
		}
	}
	for _, k := range []struct {
		id    tui.ActionID
		key   string
		label tui.TextID
	}{
		{keyIndent, "tab", tui.TextEditorIndent},
		{keyOutdent, "shift+tab", tui.TextEditorOutdent},
	} {
		actions = append(actions, tui.Action{ID: k.id, Level: tui.LevelCtrl, DefaultKeys: []string{k.key}, Help: k.label})
	}
	m, err := tui.NewKeymap(actions, tui.CharsetUnicode)
	if err != nil {
		panic(fmt.Sprintf("the keys of the editor: %v", err))
	}
	return m, tui.EditorKeys{
		Undo: tui.ActionEditorUndo, Redo: tui.ActionEditorRedo, Copy: tui.ActionEditorCopy,
		Cut: tui.ActionEditorCut, SelectAll: tui.ActionEditorSelectAll, Indent: keyIndent, Outdent: keyOutdent,
		Wrap: tui.ActionEditorWrap, Numbers: tui.ActionEditorNumbers, Find: tui.ActionEditorFind,
		Back: tui.ActionBack, NextMatch: tui.ActionEditorNextMatch, PrevMatch: tui.ActionEditorPrevMatch,
		MatchCase: tui.ActionEditorMatchCase, Regexp: tui.ActionEditorRegexp,
		InSelection: tui.ActionEditorInSelection, Replace: tui.ActionEditorReplace,
		ReplaceAll: tui.ActionEditorReplaceAll,
	}
}

func (a *Area) newEditor(path, text string) (*tui.Editor, error) {
	keys, ids := editorKeys()
	translator, err := tui.NewTranslator(i18n.English, i18n.Catalogs[tui.TextID]{}, keys)
	if err != nil {
		return nil, err
	}
	spec := tui.EditorSpec{Keys: ids, MaxBytes: maxEdit, Numbers: true}
	if len(text) <= maxColored {
		syntax := a.syntax
		spec.Highlight = func(s string) [][]tui.TextSpan { return syntax.Highlight(path, s) }
	}
	e, err := tui.NewEditor(spec, keys, translator)
	if err != nil {
		return nil, err
	}
	return e, e.Load(text)
}

// Attach implements ui.Hosted.
func (a *Area) Attach(h ui.Host) { a.host = h }

// editable reports that the open file can be edited.
func (d *document) editable() bool { return d.root != "" && d.view != nil && d.message == "" }

// startEdit asks who edits the open file.
func (a *Area) startEdit(p *place) {
	d := p.file
	if d == nil || !d.editable() || p.opening {
		return
	}
	if b := a.buffers[bufferKey(d.root, d.path)]; b != nil && !b.closed {
		p.edit = b
		a.watch(b)
		return
	}
	p.opening = true
	req := api.FilesEdit{FilesAt: api.FilesAt{Space: p.space, Root: d.root, Path: d.path}, Focus: true}
	direct(a, api.MethodFilesEdit, req, func(res api.FileEditing, err error) {
		p.opening = false
		if p.file != d || !a.shown {
			return
		}
		switch {
		case err != nil:
			d.note = "Could not edit: " + reason(err)
		case !res.External:
			a.load(p, d)
		case res.Reason != "":
			a.host.Ask(ui.Question{
				Title: "External editor", Lines: []string{"It cannot start: " + res.Reason + "."},
				Choices: []ui.Choice{{Label: "Edit here", Msg: editHereMsg{p, d}}, {Label: "Cancel"}},
			})
		default:
			d.note = "Editing in a new pane."
			a.host.ToTerminal()
		}
	})
}

type editHereMsg struct {
	place *place
	doc   *document
}

// load reads the file again for the editor, then asks for a draft.
func (a *Area) load(p *place, d *document) {
	if p.file != d || p.opening {
		return
	}
	p.opening = true
	at := api.FilesAt{Root: d.root, Path: d.path}
	direct(a, api.MethodFilesRead, api.FilesRead{FilesAt: at}, func(content api.FileContent, err error) {
		if err != nil || content.Status != api.FileText {
			p.opening = false
			d.note = "Could not open the file in the editor."
			return
		}
		direct(a, api.MethodDraftRead, at, func(draft api.Draft, draftErr error) {
			p.opening = false
			if p.file != d || !a.shown {
				return
			}
			a.offer(p, d, content, draft, draftErr)
		})
	})
}

type offered struct {
	place   *place
	doc     *document
	content api.FileContent
	draft   api.Draft
}

type restoreMsg struct {
	offered
	restore bool
}

// offer asks about a draft that was found, and else opens the editor.
func (a *Area) offer(p *place, d *document, content api.FileContent, draft api.Draft, err error) {
	o := offered{p, d, content, draft}
	var note string
	switch {
	case err != nil:
		note = "The draft cannot be read: " + reason(err) + "."
	case !draft.Available:
		note = "Drafts are not kept here."
	case draft.Found:
		lines := []string{"Unsaved changes of " + d.path + " were kept."}
		if draft.Revision != content.Revision {
			lines = append(lines, "The file changed since then.")
		}
		a.host.Ask(ui.Question{Title: "Draft found", Lines: lines, Choices: []ui.Choice{
			{Label: "Restore", Msg: restoreMsg{o, true}}, {Label: "Discard", Msg: restoreMsg{o, false}},
			{Label: "Cancel"},
		}})
		return
	}
	if b := a.openBuffer(o, content.Text, content.Revision, content.Encoding, content.EOL); b != nil && note != "" {
		b.say(note, false)
		b.draft.off = true
	}
}

// restore takes the answer about a draft.
func (a *Area) restore(msg restoreMsg) {
	o := msg.offered
	if o.place.file != o.doc {
		return
	}
	c, d := o.content, o.draft
	if !msg.restore {
		if b := a.openBuffer(o, c.Text, c.Revision, c.Encoding, c.EOL); b != nil {
			b.draft.kept = true
			a.dropDraft(b)
		}
		return
	}
	b := a.openBuffer(o, d.Text, d.Revision, d.Encoding, d.EOL)
	if b == nil {
		return
	}
	b.restored = d.Text != c.Text || d.Revision != c.Revision
	b.draft.kept, b.draft.stored = true, b.changes
	if d.Revision != c.Revision {
		b.disk = &c
	}
	a.syncDraft(b)
}

// openBuffer puts the editor on the screen.
func (a *Area) openBuffer(o offered, text, revision, encoding, eol string) *buffer {
	d := o.doc
	e, err := a.newEditor(d.path, text)
	if errors.Is(err, tui.ErrEditorTooLarge) {
		d.note = "Too large to edit."
		return nil
	}
	if err != nil {
		d.note = "Could not open the editor."
		return nil
	}
	b := &buffer{root: d.root, path: d.path, editor: e, base: revision, encoding: encoding, eol: eol}
	b.draft.stored, b.draft.tried = -1, -1
	a.placeCursor(d, e)
	a.buffers[bufferKey(b.root, b.path)] = b
	o.place.edit = b
	return b
}

// maxSteps bounds the way of the cursor to the line that was read.
const maxSteps = 20_000

// placeCursor starts the editor where the file was read. The editor can only be
// moved by its keys.
func (a *Area) placeCursor(d *document, e *tui.Editor) {
	if d.view == nil {
		return
	}
	for line := a.topLine(d.view) + 1; ; {
		at, column := e.Position()
		if at >= min(line, maxSteps) {
			return
		}
		e.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		if next, col := e.Position(); next == at && col == column {
			return
		}
	}
}

// remove takes a buffer away from every space.
func (a *Area) remove(b *buffer) {
	k := bufferKey(b.root, b.path)
	if a.buffers[k] == b {
		delete(a.buffers, k)
	}
	a.hide(b)
}

// hide ends the editing on every space that shows b.
func (a *Area) hide(b *buffer) {
	for _, p := range a.places {
		if p.edit != b {
			continue
		}
		p.edit = nil
		if p.file != nil {
			a.read(p)
		}
	}
}

// discard drops the changes and the draft.
func (a *Area) discard(b *buffer) {
	b.closed, b.restored, b.closeAfter, b.saveWaits = true, false, false, false
	a.hide(b)
	a.syncDraft(b)
}

// close leaves the editor, asking about unsaved changes first.
func (a *Area) close(b *buffer) {
	if !b.dirty() {
		a.discard(b)
		return
	}
	a.host.Ask(ui.Question{
		Title: "Unsaved changes", Lines: []string{b.path + " has unsaved changes."},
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
func (a *Area) editResult(b *buffer, r tui.EditorResult) {
	if r.Changed {
		a.changed(b)
	}
	if r.Err != nil {
		b.say("The file would become too large.", true)
	}
	if r.Copy {
		a.host.Copy(r.Text)
	}
}

func (a *Area) changed(b *buffer) {
	b.changes++
	b.note = ""
	a.scheduleDraft(b)
}

// recolor runs what an editor on the screen has to work out.
func (a *Area) recolor(p *place) tea.Cmd {
	if p == nil || p.edit == nil {
		return nil
	}
	return p.edit.editor.Recolor()
}
