package ui

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// promptPause lets the agent take in the text, and show a question, before the enter.
const promptPause = 300 * time.Millisecond

// promptPaused comes when the text of a window has been in the field for promptPause.
type promptPaused struct {
	w    *promptWindow
	then func()
}

// sendInSteps sends the text to a server without prompt.send: it writes the text, looks for a question and presses
// enter. done gets what went wrong, as prompt.send would say it.
func (m *Model) sendInSteps(w *promptWindow, text string, done func(error)) {
	on := m.machineOf(w)
	if on.Pane(w.pane).AgentStatus == api.AgentBlocked {
		done(&proto.Error{Code: api.CodePromptRefused, Message: "the agent waits for an answer, give that first"})
		return
	}
	method, req, _ := w.request(text, false)
	m.callPrompt(w, method, req, func(res json.RawMessage, err error) {
		var written api.PromptWritten
		if err == nil && method == api.MethodPromptWrite {
			err = json.Unmarshal(res, &written)
		}
		if err != nil {
			done(err)
			return
		}
		switch on.Pane(w.pane).Agent {
		case "codex":
			// On Windows it sees no paste but fast typing, in which an enter is a line break. This key ends that and
			// does nothing behind a text. A server this old does not say its system.
			on.Send(api.MethodPaneKey, api.PaneKey{Pane: w.pane, Key: api.Key{Code: api.KeyRight}})
		case "copilot": // ignores an enter from the last loss of focus on
			on.Send(api.MethodPaneInput, api.PaneInput{Pane: w.pane, Data: []byte("\x1b[I")})
		}
		m.later = append(m.later, m.after(promptPause, func(time.Time) tea.Msg {
			return promptPaused{w, func() { m.enterUnasked(w, on, text, written.Unchanged, done) }}
		}))
	})
}

// enterUnasked presses enter in the field that holds text, unless that could answer a question. With unchanged the
// server has only compared the text with what it read before, so the field is read again.
func (m *Model) enterUnasked(w *promptWindow, on *client.Client, text string, unchanged bool, done func(error)) {
	unsent := func(why string) {
		done(&proto.Error{Code: api.CodePromptUnsent,
			Message: why + ". The text is in the input field of the agent but was not sent off"})
	}
	if m.machineOf(w) != on {
		unsent("the connection was lost")
		return
	}
	// An empty text is not pasted, but refused like any other while the agent asks something.
	method, req := api.MethodPromptInsert, any(api.PromptInsert{Pane: w.pane})
	if unchanged {
		method, req = api.MethodPromptOpen, api.PromptOpen{Pane: w.pane}
	}
	m.callPrompt(w, method, req, func(res json.RawMessage, err error) {
		var field api.PromptOpened
		if err == nil && unchanged {
			err = json.Unmarshal(res, &field)
		}
		switch status := on.Pane(w.pane).AgentStatus; {
		case err != nil:
			unsent(reason(err))
		case unchanged && field.Text != text:
			done(&proto.Error{Code: api.CodePromptRefused, Message: "the prompt has changed since it was opened"})
		case status == api.AgentBlocked:
			unsent("the agent waits for an answer, give that first")
		case status == "" || status == api.AgentUnknown:
			unsent("it is not known whether the agent waits for an answer")
		default:
			enter := api.PaneKey{Pane: w.pane, Key: api.Key{Code: api.KeyEnter}}
			m.callPrompt(w, api.MethodPaneKey, enter, func(_ json.RawMessage, err error) {
				var e *proto.Error
				if errors.As(err, &e) {
					unsent(e.Message)
					return
				}
				done(err)
			})
		}
	})
}

// promptPausedMessage goes on with a window that is still open.
func (m *Model) promptPausedMessage(msg promptPaused) {
	if slices.Contains(m.prompts, msg.w) {
		msg.then()
		m.relayout()
	}
}
