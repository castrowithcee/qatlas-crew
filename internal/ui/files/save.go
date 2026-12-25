package files

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// save writes the text over the revision it was made on. With closeAfter the
// editor closes once it is saved.
func (a *Area) save(b *buffer, closeAfter bool) {
	b.closeAfter = closeAfter
	switch {
	case b.saving:
	case !b.dirty() && b.disk == nil && !b.gone:
		if closeAfter {
			a.discard(b)
		}
	default:
		a.write(b, b.base)
	}
}

// write saves over the file of revision, and over no other.
func (a *Area) write(b *buffer, revision string) {
	if b.saving || b.closed {
		return
	}
	if b.draft.sending {
		b.saveWaits, b.saveOver = true, revision
		return
	}
	a.send(b, revision, a.sudoOpen(), false)
}

// send writes the text, with sudo if asked to. fresh says that sudo was just opened for it.
func (a *Area) send(b *buffer, revision string, sudo, fresh bool) {
	if b.saving || b.closed {
		return
	}
	text, snapshot := b.editor.Snapshot()
	b.saving = true
	b.gen++
	b.say("Saving…", false)
	req := api.FilesWrite{FilesAt: b.at(), Text: text, Revision: revision, Encoding: b.encoding, EOL: b.eol, Sudo: sudo}
	a.client.Call(api.MethodFilesWrite, req, func(res json.RawMessage, err error) {
		b.saving = false
		b.gen++
		var out api.FileWritten
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		switch {
		case b.closed:
			a.syncDraft(b)
		case !sudo && codeOf(err) == api.CodeNoRights, !fresh && codeOf(err) == api.CodeSudoClosed:
			a.sudo.open = false
			a.saveWithSudo(b, revision)
			a.syncDraft(b)
		case err != nil:
			b.closeAfter = false
			b.say("Could not save: "+reason(err)+".", true)
			a.syncDraft(b)
		case out.Status == api.FileChanged:
			a.conflicted(b)
		default:
			a.saved(b, out.Revision, snapshot)
		}
	})
}

func (a *Area) saved(b *buffer, revision string, snapshot uint64) {
	b.base, b.disk, b.gone, b.compare, b.restored = revision, nil, false, nil, false
	b.editor.MarkSaved(snapshot)
	// The server dropped the draft with the save.
	b.draft.kept, b.draft.stored, b.draft.tried = false, -1, -1
	b.say("Saved.", false)
	if b.closeAfter && !b.editor.Modified() {
		a.discard(b)
		return
	}
	b.closeAfter = false
	a.syncDraft(b)
}

// conflicted reads what the file holds now and asks what to do.
func (a *Area) conflicted(b *buffer) {
	b.say("Not saved.", true)
	ask := func() { a.askConflict(b) }
	if b.sudo && !a.sudoOpen() {
		// The user is saving, so sudo may be asked for to see what is there now.
		a.withSudo(a.bufferUnlock(b, "Compare", func(bool) { a.fetch(b, "", true, ask) }))
	} else {
		a.fetch(b, "", b.sudo, ask)
	}
	a.syncDraft(b)
}

// watch looks whether the file is still the one the edits are made on.
func (a *Area) watch(b *buffer) {
	if b.watching || b.saving || b.closed || b.sudo && !a.sudoOpen() {
		return
	}
	known := b.base
	if b.disk != nil {
		known = b.disk.Revision
	}
	a.fetch(b, known, b.sudo, nil)
}

// fetch takes what the file holds, if it is not of revision known.
func (a *Area) fetch(b *buffer, known string, sudo bool, then func()) {
	b.watching = true
	gen := b.gen
	req := api.FilesRead{FilesAt: b.at(), Revision: known, Sudo: sudo}
	direct(a, api.MethodFilesRead, req, func(res api.FileContent, err error) {
		b.watching = false
		if gen != b.gen || b.closed {
			return
		}
		switch {
		case codeOf(err) == api.CodeSudoClosed:
			a.sudo.open = false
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
			a.seen(b, res)
		}
		if then != nil {
			then()
		}
	})
}

// seen takes a new content of the file.
func (a *Area) seen(b *buffer, content api.FileContent) {
	b.gone = false
	b.foreign(content)
	switch {
	case content.Revision == b.base:
		b.disk, b.compare = nil, nil
	case !b.dirty() && content.Status == api.FileText:
		a.takeDisk(b, content)
		b.say("The file changed and was loaded again.", false)
	default:
		b.disk = &content
		if b.compare != nil {
			b.compare = a.newCompare(b)
		}
	}
}

// takeDisk puts the content of the file into the editor.
func (a *Area) takeDisk(b *buffer, content api.FileContent) {
	if err := b.editor.Load(content.Text); err != nil {
		b.say("The file is too large to edit.", true)
		return
	}
	b.note = ""
	b.base, b.encoding, b.eol = content.Revision, content.Encoding, content.EOL
	b.disk, b.compare, b.restored = nil, nil, false
	b.changes++
	a.syncDraft(b)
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

func (a *Area) conflictChoice(b *buffer, label, what string) ui.Choice {
	return ui.Choice{Label: label, Msg: conflictMsg{b, what, b.version()}}
}

// askConflict asks if the editor is on the screen, else the banner tells.
func (a *Area) askConflict(b *buffer) {
	if !a.shown || a.at == nil || a.at.edit != b || b.disk == nil && !b.gone {
		return
	}
	q := ui.Question{Title: "File changed", Lines: []string{b.path + " changed on disk. It was not saved."}}
	if b.gone {
		q = ui.Question{Title: "File gone", Lines: []string{b.path + " is not there any more."}}
		q.Choices = []ui.Choice{
			a.conflictChoice(b, "Create again", doCreate), a.conflictChoice(b, "Discard", doDiscard),
		}
	} else {
		q.Choices = []ui.Choice{
			a.conflictChoice(b, "Compare", doCompare), a.conflictChoice(b, "Overwrite", doOverwrite),
			a.conflictChoice(b, "Load file", doReload),
		}
	}
	q.Choices = append(q.Choices, a.conflictChoice(b, "Cancel", doCancel))
	a.host.Ask(q)
}

// answer does what the user chose, if the file is still what was asked about.
func (a *Area) answer(msg conflictMsg) {
	b := msg.b
	if b.closed || a.buffers[bufferKey(b.root, b.path)] != b {
		return
	}
	switch {
	case msg.what == doCancel:
		b.closeAfter = false
	case msg.what == doDiscard:
		a.discard(b)
	case msg.version != b.version():
		a.askConflict(b)
	case msg.what == doCompare:
		b.closeAfter = false
		b.compare = a.newCompare(b)
	case msg.what == doOverwrite && b.disk != nil:
		a.write(b, b.disk.Revision)
	case msg.what == doReload && b.disk != nil:
		a.reload(b, *b.disk)
	case msg.what == doCreate && b.gone:
		a.recreate(b)
	}
}

func (a *Area) reload(b *buffer, content api.FileContent) {
	if content.Status != api.FileText {
		a.discard(b) // the viewer says what it is
		return
	}
	a.takeDisk(b, content)
}

// recreate makes the file again and saves into it.
func (a *Area) recreate(b *buffer) {
	a.client.Call(api.MethodFilesCreate, api.FilesCreate{FilesAt: b.at()}, func(res json.RawMessage, err error) {
		var out api.FileCreated
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		if err != nil {
			b.say("Could not create the file: "+reason(err)+".", true)
			a.watch(b)
			return
		}
		b.gone = false
		a.write(b, out.Revision)
	})
}
