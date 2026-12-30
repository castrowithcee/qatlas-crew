package ui

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// typedBehind is a key or a paste that came while the text was written.
type typedBehind struct {
	key   tea.Key
	paste string
}

// waits keeps what is typed into a line that stays while its text is written: it belongs to the next prompt.
func (w *promptWindow) waits(b typedBehind) bool {
	if w.stays && w.writing {
		w.behind = append(w.behind, b)
		return true
	}
	return false
}

// catchUp takes in what waited. After a failure nothing of it sends the text that is still there.
func (m *Model) catchUp(w *promptWindow, done bool) {
	behind, note := w.behind, w.note
	w.behind = nil
	for _, b := range behind {
		switch {
		case b.paste != "":
			m.promptPaste(w, b.paste)
		case done || !sendsPrompt(b.key):
			m.promptKeyPress(w, b.key)
		}
	}
	if !done {
		w.note = note
	}
}

// readFirst reads the field before text is written there. What it holds that the user has not seen comes in front of
// the text, and nothing is written yet.
func (m *Model) readFirst(w *promptWindow, text string, send bool) {
	m.callPrompt(w, api.MethodPromptOpen, api.PromptOpen{Pane: w.pane}, func(res json.RawMessage, err error) {
		var out api.PromptOpened
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		unseen := out.Text != "" && out.Text != w.took && out.Text != text
		again := err == nil && out.Insert && w.doubted
		if err == nil && !unseen && !again {
			w.state, w.insert = out.State, out.Insert
			m.putPrompt(w, text, send)
			return
		}
		w.writing = false
		w.editor.SetReadOnly(false)
		switch {
		case again:
			w.note = "Not applied: the agent may have your text already."
			if send {
				w.note = "Not sent: the agent may have your text already."
			}
			m.askPaste(w, send, "The connection ended while it was on its way. Pasted again, the agent can get it twice.")
		case err != nil:
			m.unreadField(w, send, err)
		default:
			w.joinField(text, out)
		}
		m.catchUp(w, false)
	})
}

// joinField puts what the field holds in front of text.
func (w *promptWindow) joinField(text string, field api.PromptOpened) {
	if w.joined { // what stands there from last time has changed
		text = strings.TrimSuffix(strings.TrimPrefix(text+"\n", w.took+"\n"), "\n")
	}
	joined := field.Text
	if text != "" {
		joined += "\n" + text
	}
	if w.editor.Load(joined) != nil {
		w.note = "The field of the agent holds text already, and with yours it would become too long."
		return
	}
	w.edits++
	w.editor.Update(tea.KeyPressMsg{Code: tea.KeyEnd, Mod: tea.ModCtrl})
	w.took, w.joined, w.unsure = field.Text, true, field.Unsure
	w.note = "The field of the agent held text already. It is now in front of yours: check it, then send or apply again."
}

// unreadField says why the field was not read. Unless the agent asks something or is gone, the text can be pasted there.
func (m *Model) unreadField(w *promptWindow, send bool, err error) {
	failed, does := "Not applied: ", "Your text is pasted at the cursor of the agent, behind what its field holds."
	if send {
		failed, does = "Not sent: ", "Your text is pasted at the cursor of the agent, and what its field already holds is sent along."
	}
	w.note = failed + clean(reason(err), false)
	if unknownMethod(err) {
		m.tellOutdated(w.home.id, "Editing a prompt")
	}
	var e *proto.Error
	if !errors.As(err, &e) || e.Code != api.CodePromptRefused || m.machineOf(w).Pane(w.pane).AgentStatus == api.AgentBlocked {
		return
	}
	m.askPaste(w, send, does)
}

// askPaste asks whether the text is pasted into a field that is not read, under the note that says why.
func (m *Model) askPaste(w *promptWindow, send bool, does string) {
	w.refused = &dialog{title: "Edit prompt", lines: []string{w.note, does}, buttons: []string{"Paste", "Keep editing"}, at: 1,
		lost:  w.hidden,
		picks: []func(*Model){func(m *Model) { m.pasteUnread(w, send) }, nil}}
}

// pasteUnread writes the text to a field that could not be read.
func (m *Model) pasteUnread(w *promptWindow, send bool) {
	if !slices.Contains(m.prompts, w) || w.writing || w.gone || m.away() {
		return
	}
	text, _ := w.editor.Snapshot()
	w.writing, w.note, w.state, w.insert = true, "", "", true
	w.editor.SetReadOnly(true)
	m.putPrompt(w, text, send)
	m.relayout()
}
