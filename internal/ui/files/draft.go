package files

import (
	"encoding/json"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const (
	// draftAfter is the pause after which a draft is sent.
	draftAfter = time.Second
	// draftMost is how many pauses that are interrupted pass before it is sent all the same.
	draftMost = 10
)

// draftState is what is known about the draft of a buffer. Only one request of
// it is under way at a time.
type draftState struct {
	stored  int  // changes the server has, -1 for none
	tried   int  // changes last sent, so a refusal is not asked again and again
	kept    bool // the server has a draft
	sending bool
	timing  bool
	off     bool // the server keeps none
	refused bool
}

type draftMsg struct {
	b            *buffer
	seen, pauses int
}

// scheduleDraft sends the draft after a pause in the typing.
func (f *File) scheduleDraft(b *buffer) {
	if !b.draft.timing {
		f.wait(b, 0)
	}
}

func (f *File) wait(b *buffer, pauses int) {
	msg := draftMsg{b, b.changes, pauses}
	b.draft.timing = true
	if cmd := f.after(draftAfter, func(time.Time) tea.Msg { return msg }); cmd != nil {
		f.cmds = append(f.cmds, cmd)
	}
}

func (f *File) draftDue(msg draftMsg) {
	b := msg.b
	b.draft.timing = false
	if b.changes != msg.seen && msg.pauses < draftMost {
		f.wait(b, msg.pauses+1)
		return
	}
	f.syncDraft(b)
}

// syncDraft brings the draft of the server in line with the buffer, one request
// at a time. While saving, it waits for the answer.
func (f *File) syncDraft(b *buffer) {
	switch {
	case b.draft.sending || b.saving:
	case !b.dirty():
		if b.draft.kept {
			f.dropDraft(b)
		} else if b.closed {
			f.remove(b)
		}
	case !b.draft.off && b.draft.stored != b.changes && b.draft.tried != b.changes:
		f.writeDraft(b)
	}
}

func (f *File) writeDraft(b *buffer) {
	text, _ := b.editor.Snapshot()
	n := b.changes
	b.draft.sending, b.draft.tried = true, n
	req := api.DraftWrite{FilesAt: f.at(), Text: text, Revision: b.base, Encoding: b.encoding, EOL: b.eol}
	f.client.Call(api.MethodDraftWrite, req, func(res json.RawMessage, err error) {
		b.draft.sending = false
		var out api.DraftStored
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		switch {
		case err != nil:
			b.draft.refused = true
			b.say("Draft not kept: "+reason(err)+".", true)
		case !out.Available:
			b.draft.off = true
			b.say("Drafts are not kept here.", false)
		default:
			b.draft.refused, b.draft.kept, b.draft.stored = false, true, n
		}
		f.draftDone(b)
	})
}

func (f *File) dropDraft(b *buffer) {
	b.draft.sending = true
	f.client.Call(api.MethodDraftDrop, f.at(), func(_ json.RawMessage, err error) {
		b.draft.sending = false
		b.draft.kept, b.draft.stored, b.draft.tried = false, -1, -1
		if err != nil && b.closed {
			b.draft.off = true
		}
		f.draftDone(b)
	})
}

// draftDone goes on with what waited for a request of the draft.
func (f *File) draftDone(b *buffer) {
	if b.saveWaits {
		b.saveWaits = false
		f.write(b, b.saveOver)
		return
	}
	f.syncDraft(b)
}

// work says how safe the changes of a buffer are.
func (b *buffer) work() ui.Work {
	switch {
	case !b.dirty():
		return ui.WorkNone
	case b.draft.off || b.draft.refused && b.draft.tried == b.changes && !b.draft.sending:
		return ui.WorkAtRisk
	case b.draft.stored == b.changes && !b.draft.sending:
		return ui.WorkStored
	}
	return ui.WorkPending
}

// Unsaved implements ui.Keeper.
func (f *File) Unsaved() ui.Work {
	switch {
	case f.Editing():
		return f.buf.work()
	case f.kept:
		return ui.WorkStored
	}
	return ui.WorkNone
}

// UnsavedText implements ui.TextKeeper.
func (f *File) UnsavedText() string {
	if !f.Editing() {
		return ""
	}
	text, _ := f.buf.editor.Snapshot()
	return text
}

// Store implements ui.Keeper.
func (f *File) Store() tea.Cmd {
	f.storeDraft()
	return f.flush()
}

// storeDraft sends what the server does not have, also what it refused.
func (f *File) storeDraft() {
	if f.buf != nil {
		f.buf.draft.tried = -1
		f.syncDraft(f.buf)
	}
}

// lookForDraft finds out whether changes are kept that are in no editor, such as after a restart.
func (f *File) lookForDraft() {
	if f.looked = true; f.Editing() {
		return
	}
	direct(f, api.MethodDraftRead, f.at(), func(draft api.Draft, err error) {
		f.kept = err == nil && draft.Found && !f.Editing()
	})
}
