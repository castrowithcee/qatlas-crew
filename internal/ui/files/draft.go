package files

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/texts"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const (
	// draftAfter is the pause after which a draft is sent.
	draftAfter = time.Second
	// draftMost is how many pauses that are interrupted pass before it is sent all the same.
	draftMost = 10

	// The server writes the whole draft of a large text to its disk each time.
	largeDraftAfter = 5 * time.Second
	largeDraftMost  = 2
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

	known string             // the text the server has, of the draft or else of the file
	stop  context.CancelFunc // ends sending a large one, nil for others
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
	pause := draftAfter
	if b.large {
		pause = largeDraftAfter
	}
	if cmd := f.after(pause, func(time.Time) tea.Msg { return msg }); cmd != nil {
		f.cmds = append(f.cmds, cmd)
	}
}

func (f *File) draftDue(msg draftMsg) {
	b := msg.b
	b.draft.timing = false
	most := draftMost
	if b.large {
		most = largeDraftMost
	}
	if b.changes != msg.seen && msg.pauses < most {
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
	t := texts.Text{FilesAt: f.at(), Text: text, Revision: b.base, Encoding: b.encoding, EOL: b.eol}
	f.sendDraft(b, t, func(out api.DraftStored, err error) {
		b.draft.sending, b.draft.stop = false, nil
		switch {
		case f.life.Err() != nil:
			return
		case errors.Is(err, context.Canceled): // a save goes first
			b.draft.tried = -1
		case err != nil:
			b.draft.refused = true
			why := reason(err)
			if errors.Is(err, texts.ErrOutdated) {
				why = "this size takes a newer qcrew on the server"
			}
			if b.note == "" || !b.failed || !errors.Is(err, texts.ErrOutdated) { // that it was not saved matters more
				b.say("Draft not kept: "+why+".", true)
			}
		case !out.Available:
			b.draft.off = true
			b.say("Drafts are not kept here.", false)
		default:
			b.draft.refused, b.draft.kept, b.draft.stored, b.draft.known = false, true, n, text
		}
		f.draftDone(b)
	})
}

// sendDraft sends the unsaved text, and of a large one only what has changed.
func (f *File) sendDraft(b *buffer, t texts.Text, done func(api.DraftStored, error)) {
	if !b.large && len(t.Text) <= wholeText {
		direct(f, api.MethodDraftWrite, api.DraftWrite{FilesAt: t.FilesAt, Text: t.Text, Revision: t.Revision,
			Encoding: t.Encoding, EOL: t.EOL}, done)
		return
	}
	var out api.DraftStored
	m, known := &move{}, b.draft.known
	b.draft.stop = func() { m.stop() }
	f.inParts(m, func(ctx context.Context, x *texts.Texts) (err error) {
		out, err = x.WriteDraft(ctx, t, known, nil)
		return err
	}, func(err error) {
		if err != nil {
			done(api.DraftStored{}, err)
			return
		}
		done(out, nil)
	})
}

// readDraft reads the unsaved text that the server has, in parts if it does not fit one answer.
func (f *File) readDraft(done func(api.Draft, error)) {
	direct(f, api.MethodDraftRead, f.at(), func(draft api.Draft, err error) {
		if err == nil || !f.inPartsThere() {
			done(draft, err)
			return
		}
		m, at := &move{what: "Loading the draft", of: f, waited: true}, f.at()
		f.inParts(m, func(ctx context.Context, x *texts.Texts) (err error) {
			draft, err = x.ReadDraft(ctx, at, m.progress)
			return err
		}, func(err error) {
			if err != nil {
				done(api.Draft{}, err)
				return
			}
			done(draft, nil)
		})
	})
}

func (f *File) dropDraft(b *buffer) {
	b.draft.sending = true
	f.client.Call(api.MethodDraftDrop, f.at(), func(_ json.RawMessage, err error) {
		b.draft.sending = false
		b.draft.kept, b.draft.stored, b.draft.tried, b.draft.known = false, -1, -1, b.file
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
	found := func(draft api.Draft, err error) { f.kept = err == nil && draft.Found && !f.Editing() }
	direct(f, api.MethodDraftRead, f.at(), func(draft api.Draft, err error) {
		if err == nil || !f.inPartsThere() {
			found(draft, err)
			return
		}
		direct(f, api.MethodDraftOpen, api.DraftOpen{FilesAt: f.at(), Look: true}, func(draft api.DraftOpened, err error) {
			found(draft.Draft, err)
		})
	})
}
