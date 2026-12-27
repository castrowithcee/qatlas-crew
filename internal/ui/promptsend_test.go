package ui

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func sent(id state.ID, state, text string) string {
	req, _ := json.Marshal(api.PromptSend{Pane: id, State: state, Text: text})
	return "prompt.send " + string(req)
}

func TestPromptIsSent(t *testing.T) {
	for name, send := range map[string]func(f *fixture){
		"ctrl+enter": func(f *fixture) { f.send(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModCtrl}) },
		"button":     func(f *fixture) { f.model.promptClick(promptTarget(f, promptSend)) },
	} {
		f, id := claude(t, wide, 24)
		f.press("ctrl+e")
		f.server.Requests()
		send(f)
		f.send(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModCtrl}) // while the server works
		f.settle()
		f.want(sent(id, "s", promptText))
		if f.model.prompt != nil {
			t.Error(name, "window still open")
		}
	}
}

func TestPromptOfAnUnreadableFieldIsSent(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return api.PromptOpened{Insert: true}, ""
	})
	f.press("ctrl+e")
	f.server.Requests()
	f.model.promptClick(promptTarget(f, promptSend))
	f.settle()
	f.want() // empty text is not sent
	if !strings.Contains(f.screen(), "nothing to send") {
		t.Errorf("screen\n%s", f.screen())
	}
	f.typeText("go")
	f.model.promptClick(promptTarget(f, promptSend))
	f.settle()
	f.want(sent(id, "", "go"))
}

func TestPromptSendFails(t *testing.T) {
	for name, tc := range map[string]struct {
		code, note string
		again      bool // the text may be sent once more
	}{
		"the agent asks": {api.CodePromptRefused, "Not sent: why", true},
		"old server":     {api.CodeUnknownMethod, "too old", true},
		"left in field":  {api.CodePromptUnsent, "Not sent: why", false},
	} {
		f, _ := claude(t, wide, 24)
		f.server.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { return "why", tc.code })
		f.press("ctrl+e")
		f.model.promptClick(promptTarget(f, promptSend))
		if f.promptText() != promptText || !strings.Contains(f.screen(), tc.note) {
			t.Fatal(name, "\n"+f.screen())
		}
		f.server.Requests()
		f.send(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModCtrl})
		f.settle()
		if got := f.server.Requests(); (len(got) != 0) != tc.again {
			t.Error(name, got)
		}
		if strings.Contains(f.screen(), " Send ") != tc.again {
			t.Error(name, "\n"+f.screen())
		}
	}
}
