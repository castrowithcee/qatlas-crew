package files

import (
	"encoding/json"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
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
func (a *Area) scheduleDraft(b *buffer) {
	if !b.draft.timing {
		a.wait(b, 0)
	}
}

func (a *Area) wait(b *buffer, pauses int) {
	msg := draftMsg{b, b.changes, pauses}
	b.draft.timing = true
	if cmd := a.after(draftAfter, func(time.Time) tea.Msg { return msg }); cmd != nil {
		a.cmds = append(a.cmds, cmd)
	}
}

func (a *Area) draftDue(msg draftMsg) {
	b := msg.b
	b.draft.timing = false
	if b.changes != msg.seen && msg.pauses < draftMost {
		a.wait(b, msg.pauses+1)
		return
	}
	a.syncDraft(b)
}

// syncDraft brings the draft of the server in line with the buffer, one request
// at a time. While saving, it waits for the answer.
func (a *Area) syncDraft(b *buffer) {
	switch {
	case b.draft.sending || b.saving:
	case !b.dirty():
		if b.draft.kept {
			a.dropDraft(b)
		} else if b.closed {
			a.remove(b)
		}
	case !b.draft.off && b.draft.stored != b.changes && b.draft.tried != b.changes:
		a.writeDraft(b)
	}
}

func (a *Area) writeDraft(b *buffer) {
	text, _ := b.editor.Snapshot()
	n := b.changes
	b.draft.sending, b.draft.tried = true, n
	req := api.DraftWrite{FilesAt: b.at(), Text: text, Revision: b.base, Encoding: b.encoding, EOL: b.eol}
	a.client.Call(api.MethodDraftWrite, req, func(res json.RawMessage, err error) {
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
		a.draftDone(b)
	})
}

func (a *Area) dropDraft(b *buffer) {
	b.draft.sending = true
	a.client.Call(api.MethodDraftDrop, b.at(), func(_ json.RawMessage, err error) {
		b.draft.sending = false
		b.draft.kept, b.draft.stored, b.draft.tried = false, -1, -1
		if err != nil && b.closed {
			b.draft.off = true
		}
		a.draftDone(b)
	})
}

// draftDone goes on with what waited for a request of the draft.
func (a *Area) draftDone(b *buffer) {
	if b.saveWaits {
		b.saveWaits = false
		a.write(b, b.saveOver)
		return
	}
	a.syncDraft(b)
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
func (a *Area) Unsaved(space state.ID) (worst ui.Work) {
	for _, b := range a.buffers {
		if space != "" && (a.places[space] == nil || a.places[space].edit != b) {
			continue
		}
		worst = max(worst, b.work())
	}
	return worst
}

// Store implements ui.Keeper.
func (a *Area) Store() tea.Cmd {
	a.storeDrafts()
	return a.flush()
}

// storeDrafts sends what the server does not have, also what it refused.
func (a *Area) storeDrafts() {
	for _, b := range a.buffers {
		b.draft.tried = -1
		a.syncDraft(b)
	}
}
