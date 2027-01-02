package files

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/texts"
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
		if b.draft.stop != nil {
			b.draft.stop() // it can take long
		}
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
	b.saving, b.ignored, b.unsure = true, false, nil
	b.gen++
	f.stopWatching(b)
	b.say("Saving…", false)
	t := texts.Text{FilesAt: f.at(), Text: text, Revision: revision, Encoding: b.encoding, EOL: b.eol, Sudo: sudo}
	f.sendText(b, t, func(out api.FileWritten, err error) {
		b.saving = false
		b.gen++
		if errors.Is(err, client.ErrClosed) {
			b.unsure = &sentText{text, snapshot}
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
			f.notSaved(b, err)
			f.syncDraft(b)
		case out.Status == api.FileChanged:
			f.conflicted(b)
		default:
			f.saved(b, out.Revision, sentText{text, snapshot})
		}
	})
}

func (f *File) saved(b *buffer, revision string, sent sentText) {
	b.base, b.disk, b.gone, b.compare, b.restored = revision, nil, false, nil, false
	b.file, b.stamp, b.large = sent.text, "", large(len(sent.text))
	b.editor.MarkSaved(sent.snapshot)
	// The server dropped the draft with the save.
	b.draft.kept, b.draft.stored, b.draft.tried, b.draft.known = false, -1, -1, sent.text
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
		f.host.WithSudo(f.bufferUnlock(b, "Compare", func(bool) { f.fetch(b, false, true, ask) }))
	} else {
		f.fetch(b, false, b.sudo, ask)
	}
	f.syncDraft(b)
}

// watch looks whether the file is still the one the edits are made on.
func (f *File) watch(b *buffer) {
	if b.watching || b.saving || b.closed || b.ignored || b.sudo && !f.sudoOpen() {
		return
	}
	f.fetch(b, true, b.sudo, nil)
}

// fetch takes what the file holds, with changed only if that is not what was seen last.
func (f *File) fetch(b *buffer, changed, sudo bool, then func()) {
	b.watching = true
	gen := b.gen
	r := reading{of: b, what: "Loading the file on disk", sudo: sudo, large: b.large, waited: then != nil}
	if changed {
		r.revision, r.stamp = b.base, b.stamp
		if b.disk != nil {
			r.revision, r.stamp, r.large = b.disk.Revision, b.disk.Stamp, large(b.disk.Size) && b.disk.Status == api.FileText
		}
	}
	f.fetchFile(direct[api.FileContent], r, func(res texts.File, err error) {
		b.watching = false
		if gen != b.gen || b.closed {
			return
		}
		switch {
		case errors.Is(err, context.Canceled):
			b.ignored = true
			b.say("The file changed on disk and was not loaded: you stopped it.", true)
			return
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
		case res.Unchanged && b.disk != nil:
			b.disk.Stamp = res.Stamp
		case res.Unchanged:
			b.stamp = res.Stamp
		default:
			f.seen(b, res)
		}
		if then != nil {
			then()
		}
	})
}

// seen takes a new content of the file.
func (f *File) seen(b *buffer, content texts.File) {
	b.gone = false
	b.foreign(content.FileContent)
	unsure := b.unsure
	b.unsure = nil
	switch {
	case unsure != nil && content.Status == api.FileText && content.Text == unsure.text && content.Revision != b.base:
		f.arrived(b, content, *unsure)
	case content.Revision == b.base:
		b.disk, b.compare = nil, nil
	case !b.dirty() && content.Status == api.FileText:
		f.takeDisk(b, content)
		b.say("The file changed and was loaded again.", false)
	default:
		b.disk = &content
		if b.compare != nil {
			f.compareWithDisk(b)
		}
	}
}

// takeDisk puts the content of the file into the editor.
func (f *File) takeDisk(b *buffer, content texts.File) {
	if err := b.editor.Load(content.Text); err != nil {
		b.say("The file is too large to edit.", true)
		return
	}
	b.note = ""
	b.base, b.encoding, b.eol = content.Revision, content.Encoding, content.EOL
	b.disk, b.compare, b.restored = nil, nil, false
	b.large = false
	b.holds(content)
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
		f.compareWithDisk(b)
	case msg.what == doOverwrite && b.disk != nil:
		f.write(b, b.disk.Revision)
	case msg.what == doReload && b.disk != nil:
		f.reload(b, *b.disk)
	case msg.what == doCreate && b.gone:
		f.recreate(b)
	}
}

func (f *File) reload(b *buffer, content texts.File) {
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
