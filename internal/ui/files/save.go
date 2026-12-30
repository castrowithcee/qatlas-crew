package files

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// save writes the text over the revision it was made on. With closeAfter the
// editor closes once it is saved.
func (f *File) save(b *buffer, closeAfter bool) {
	b.closeAfter = closeAfter
	switch {
	case b.saving:
	case !b.dirty() && b.disk == nil && !b.gone:
		if closeAfter {
			f.discard(b)
		}
	default:
		f.write(b, b.base)
	}
}

// write saves over the file of revision, and over no other.
func (f *File) write(b *buffer, revision string) {
	if b.saving || b.closed {
		return
	}
	if b.draft.sending {
		b.saveWaits, b.saveOver = true, revision
		return
	}
	f.put(b, revision, f.sudoOpen(), false)
}

// put writes the text, with sudo if asked to. fresh says that sudo was just opened for it.
func (f *File) put(b *buffer, revision string, sudo, fresh bool) {
	if b.saving || b.closed {
		return
	}
	text, snapshot := b.editor.Snapshot()
	b.saving = true
	b.gen++
	b.say("Saving…", false)
	req := api.FilesWrite{FilesAt: f.at(), Text: text, Revision: revision, Encoding: b.encoding, EOL: b.eol, Sudo: sudo}
	f.client.Call(api.MethodFilesWrite, req, func(res json.RawMessage, err error) {
		b.saving = false
		b.gen++
		var out api.FileWritten
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		switch {
		case b.closed:
			f.syncDraft(b)
		case !sudo && codeOf(err) == api.CodeNoRights, !fresh && codeOf(err) == api.CodeSudoClosed:
			f.client.Sudo.Open = false
			f.saveWithSudo(b, revision)
			f.syncDraft(b)
		case err != nil:
			b.closeAfter = false
			b.say("Could not save: "+reason(err)+".", true)
			f.syncDraft(b)
		case out.Status == api.FileChanged:
			f.conflicted(b)
		default:
			f.saved(b, out.Revision, snapshot)
		}
	})
}

func (f *File) saved(b *buffer, revision string, snapshot uint64) {
	b.base, b.disk, b.gone, b.compare, b.restored = revision, nil, false, nil, false
	b.editor.MarkSaved(snapshot)
	// The server dropped the draft with the save.
	b.draft.kept, b.draft.stored, b.draft.tried = false, -1, -1
	b.say("Saved.", false)
	if b.closeAfter && !b.editor.Modified() {
		f.discard(b)
		return
	}
	b.closeAfter = false
	f.syncDraft(b)
}

// conflicted reads what the file holds now and asks what to do.
func (f *File) conflicted(b *buffer) {
	b.say("Not saved.", true)
	ask := func() { f.askConflict(b) }
	if b.sudo && !f.sudoOpen() {
		// The user is saving, so sudo may be asked for to see what is there now.
		f.host.WithSudo(f.bufferUnlock(b, "Compare", func(bool) { f.fetch(b, "", true, ask) }))
	} else {
		f.fetch(b, "", b.sudo, ask)
	}
	f.syncDraft(b)
}

// watch looks whether the file is still the one the edits are made on.
func (f *File) watch(b *buffer) {
	if b.watching || b.saving || b.closed || b.sudo && !f.sudoOpen() {
		return
	}
	known := b.base
	if b.disk != nil {
		known = b.disk.Revision
	}
	f.fetch(b, known, b.sudo, nil)
}

// fetch takes what the file holds, if it is not of revision known.
func (f *File) fetch(b *buffer, known string, sudo bool, then func()) {
	b.watching = true
	gen := b.gen
	req := api.FilesRead{FilesAt: f.at(), Revision: known, Sudo: sudo}
	direct(f, api.MethodFilesRead, req, func(res api.FileContent, err error) {
		b.watching = false
		if gen != b.gen || b.closed {
			return
		}
		switch {
		case codeOf(err) == api.CodeSudoClosed:
			f.client.Sudo.Open = false
			return
		case codeOf(err) == api.CodeNoRights:
			return // only a save asks for sudo
		case isGone(err):
			b.gone, b.disk = true, nil
			b.compare = nil
		case err != nil:
			b.say("Could not read the file: "+reason(err)+".", true)
			return
		case res.Unchanged:
		default:
			f.seen(b, res)
		}
		if then != nil {
			then()
		}
	})
}

// seen takes a new content of the file.
func (f *File) seen(b *buffer, content api.FileContent) {
	b.gone = false
	b.foreign(content)
	switch {
	case content.Revision == b.base:
		b.disk, b.compare = nil, nil
	case !b.dirty() && content.Status == api.FileText:
		f.takeDisk(b, content)
		b.say("The file changed and was loaded again.", false)
	default:
		b.disk = &content
		if b.compare != nil {
			b.compare = f.newCompare(b)
		}
	}
}

// takeDisk puts the content of the file into the editor.
func (f *File) takeDisk(b *buffer, content api.FileContent) {
	if err := b.editor.Load(content.Text); err != nil {
		b.say("The file is too large to edit.", true)
		return
	}
	b.note = ""
	b.base, b.encoding, b.eol = content.Revision, content.Encoding, content.EOL
	b.disk, b.compare, b.restored = nil, nil, false
	b.changes++
	f.syncDraft(b)
}

// version is the file the user is asked about, "" if it is gone.
func (b *buffer) version() string {
	if b.disk == nil {
		return ""
	}
	return b.disk.Revision
}

// The answers to a conflict. Each holds the version it was about.
const (
	doCompare   = "compare"
	doOverwrite = "overwrite"
	doReload    = "reload"
	doCreate    = "create"
	doDiscard   = "discard"
	doCancel    = "cancel"
)

type conflictMsg struct {
	b             *buffer
	what, version string
}

func (f *File) conflictChoice(b *buffer, label, what string) ui.Choice {
	return ui.Choice{Label: label, Msg: conflictMsg{b, what, b.version()}}
}

// askConflict asks if the editor is on the screen, else the banner tells.
func (f *File) askConflict(b *buffer) {
	if !f.shown || f.buf != b || b.disk == nil && !b.gone {
		return
	}
	q := ui.Question{Title: "File changed", Lines: []string{f.path + " changed on disk. It was not saved."}}
	if b.gone {
		q = ui.Question{Title: "File gone", Lines: []string{f.path + " is not there any more."}}
		q.Choices = []ui.Choice{
			f.conflictChoice(b, "Create again", doCreate), f.conflictChoice(b, "Discard", doDiscard),
		}
	} else {
		q.Choices = []ui.Choice{
			f.conflictChoice(b, "Compare", doCompare), f.conflictChoice(b, "Overwrite", doOverwrite),
			f.conflictChoice(b, "Load file", doReload),
		}
	}
	q.Choices = append(q.Choices, f.conflictChoice(b, "Cancel", doCancel))
	f.host.Ask(q)
}

// answer does what the user chose, if the file is still what was asked about.
func (f *File) answer(msg conflictMsg) {
	b := msg.b
	if b.closed || f.buf != b {
		return
	}
	switch {
	case msg.what == doCancel:
		b.closeAfter = false
	case msg.what == doDiscard:
		f.discard(b)
	case msg.version != b.version():
		f.askConflict(b)
	case msg.what == doCompare:
		b.closeAfter = false
		b.compare = f.newCompare(b)
	case msg.what == doOverwrite && b.disk != nil:
		f.write(b, b.disk.Revision)
	case msg.what == doReload && b.disk != nil:
		f.reload(b, *b.disk)
	case msg.what == doCreate && b.gone:
		f.recreate(b)
	}
}

func (f *File) reload(b *buffer, content api.FileContent) {
	if content.Status != api.FileText {
		f.discard(b) // the viewer says what it is
		return
	}
	f.takeDisk(b, content)
}

// recreate makes the file again and saves into it.
func (f *File) recreate(b *buffer) {
	f.client.Call(api.MethodFilesCreate, api.FilesCreate{FilesAt: f.at()}, func(res json.RawMessage, err error) {
		var out api.FileCreated
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		if err != nil {
			b.say("Could not create the file: "+reason(err)+".", true)
			f.watch(b)
			return
		}
		b.gone = false
		f.write(b, out.Revision)
	})
}
