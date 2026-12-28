package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func insertedPrompt(id state.ID, text string) string {
	req, _ := json.Marshal(api.PromptInsert{Pane: id, Text: text})
	return "prompt.insert " + string(req)
}

func pressed(id state.ID, code api.KeyCode) string {
	req, _ := json.Marshal(api.PaneKey{Pane: id, Key: api.Key{Code: code}})
	return "pane.key " + string(req)
}

// oldServer is a prompt of an agent whose server has no prompt.send.
type oldServer struct {
	*fixture
	id     state.ID
	paused []tea.Msg // what waits until the agent has taken in the text
}

func onOldServer(t *testing.T, opened api.PromptOpened) *oldServer {
	t.Helper()
	f, id := claude(t, wide, 24)
	old := &oldServer{fixture: f, id: id}
	f.server.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { return "no", api.CodeUnknownMethod })
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) { return opened, "" })
	old.agentIs(promptAgent, api.AgentIdle)
	f.model.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		if d == promptPause {
			old.paused = append(old.paused, fn(time.Time{}))
		}
		return nil
	}
	f.press("ctrl+e")
	return old
}

func (f *oldServer) agentIs(agent, status string) {
	f.server.Describe(api.Pane{ID: f.id, Status: api.StatusRunning, Agent: agent, AgentStatus: status})
	f.settle()
}

// sends presses the button and returns what the server got besides the request that it does not know.
func (f *oldServer) sends() []string {
	f.t.Helper()
	f.server.Requests()
	f.promptClick(promptTarget(f.fixture, promptSend))
	got := f.requests()
	if len(got) == 0 || !strings.HasPrefix(got[0], "prompt.send ") {
		f.t.Fatalf("requests %q", got)
	}
	return got[1:]
}

// goesOn ends the pause and returns what the server got then.
func (f *oldServer) goesOn() []string {
	f.t.Helper()
	if len(f.paused) != 1 {
		f.t.Fatalf("%d pauses", len(f.paused))
	}
	msg := f.paused[0]
	f.paused = nil
	f.send(msg)
	return f.requests()
}

func (f *oldServer) wantGot(what string, got []string, want ...string) {
	f.t.Helper()
	if !slices.Equal(got, want) {
		f.t.Errorf("%s: the server got %q, want %q", what, got, want)
	}
}

// wantUnsent checks what the window says, and whether its text may be sent again.
func (f *oldServer) wantUnsent(note string, again bool) {
	f.t.Helper()
	w := f.model.prompt()
	if w == nil || w.writing || !strings.Contains(w.note, note) {
		f.t.Fatalf("no window with the note %q: %+v", note, w)
	}
	if w.placed == again {
		f.t.Errorf("it can be sent again: %t", !again)
	}
}

func TestPromptIsSentToAnOldServer(t *testing.T) {
	for name, tc := range map[string]struct {
		opened api.PromptOpened
		agent  string
	}{
		"readable":   {api.PromptOpened{Text: promptText, State: "s"}, promptAgent},
		"unreadable": {api.PromptOpened{Insert: true}, promptAgent},
		"codex":      {api.PromptOpened{Text: promptText, State: "s"}, "codex"},
		"copilot":    {api.PromptOpened{Insert: true}, "copilot"},
	} {
		t.Run(name, func(t *testing.T) {
			f := onOldServer(t, tc.opened)
			f.agentIs(tc.agent, api.AgentIdle)
			f.typeText("one")
			f.press("enter")
			f.typeText("two")
			text := tc.opened.Text + "one\ntwo"
			want := []string{wrotePrompt(f.id, text)}
			if tc.opened.Insert {
				want[0] = insertedPrompt(f.id, text)
			}
			switch tc.agent {
			case "codex":
				want = append(want, pressed(f.id, api.KeyRight))
			case "copilot":
				focus, _ := json.Marshal(api.PaneInput{Pane: f.id, Data: []byte("\x1b[I")})
				want = append(want, "pane.input "+string(focus))
			}
			f.wantGot("at first", f.sends(), want...)
			if f.model.prompt() == nil {
				t.Fatal("it closed before the text was sent")
			}
			f.wantGot("after the pause", f.goesOn(), insertedPrompt(f.id, ""), pressed(f.id, api.KeyEnter))
			if f.model.prompt() != nil {
				t.Error("the window is still open")
			}
		})
	}
}

// An old server says that a text is unchanged without a look at the field.
func TestUnchangedPromptOnAnOldServer(t *testing.T) {
	for _, field := range []string{promptText, "something else"} {
		f := onOldServer(t, api.PromptOpened{Text: promptText, State: "s"})
		f.server.Answer(api.MethodPromptWrite, func(json.RawMessage) (any, string) { return api.PromptWritten{Unchanged: true}, "" })
		f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) { return api.PromptOpened{Text: field, State: "t"}, "" })
		f.wantGot("at first", f.sends(), wrotePrompt(f.id, promptText))
		got := f.goesOn()
		if field == promptText {
			f.wantGot(field, got, opened(f.id), pressed(f.id, api.KeyEnter))
			continue
		}
		f.wantGot(field, got, opened(f.id))
		f.wantUnsent("Not sent: the prompt has changed", true)
	}
}

func TestOldServerNeverAnswersAQuestion(t *testing.T) {
	unreadable := api.PromptOpened{Insert: true}
	refuse := func(json.RawMessage) (any, string) { return "it asks", api.CodePromptRefused }

	f := onOldServer(t, unreadable)
	f.typeText("go")
	f.agentIs(promptAgent, api.AgentBlocked)
	f.wantGot("asks before", f.sends())
	f.wantUnsent("Not sent: the agent waits for an answer", true)

	f = onOldServer(t, unreadable)
	f.typeText("go")
	f.server.Answer(api.MethodPromptInsert, refuse)
	f.wantGot("asks on the screen before", f.sends(), insertedPrompt(f.id, "go"))
	f.wantUnsent("Not sent: it asks", true)

	for name, then := range map[string]func(*oldServer){
		"on the screen": func(f *oldServer) { f.server.Answer(api.MethodPromptInsert, refuse) },
		"its status":    func(f *oldServer) { f.agentIs(promptAgent, api.AgentBlocked) },
		"unclear":       func(f *oldServer) { f.agentIs(promptAgent, api.AgentUnknown) },
	} {
		f = onOldServer(t, unreadable)
		f.typeText("go")
		f.wantGot(name, f.sends(), insertedPrompt(f.id, "go"))
		then(f)
		f.server.Requests()
		f.wantGot(name, f.goesOn(), insertedPrompt(f.id, ""))
		f.wantUnsent("The text is in the input field", false)
	}
}

func TestOldServerIsLostWhileSending(t *testing.T) {
	silent := func(json.RawMessage) (any, string) { return clienttest.Silent, "" }
	for method, note := range map[string]string{
		api.MethodPromptInsert: "The text is in the input field", api.MethodPaneKey: "It is not known whether the text was sent",
	} {
		f := onOldServer(t, api.PromptOpened{Insert: true})
		f.typeText("go")
		f.sends()
		f.server.Answer(method, silent)
		f.goesOn()
		f.client.Close()
		f.client.GiveUp()
		f.wantUnsent(note, false)
	}
}

func TestOldServerWithoutPromptWrite(t *testing.T) {
	f := onOldServer(t, api.PromptOpened{Text: promptText, State: "s"})
	f.server.Answer(api.MethodPromptWrite, func(json.RawMessage) (any, string) { return "no", api.CodeUnknownMethod })
	f.sends()
	f.wantUnsent("too old", true)
}

// The line that stays reads the field first and is empty again afterwards.
func TestAlwaysOpenSendsToAnOldServer(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	id := f.paneIDs()[0]
	f.server.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { return "no", api.CodeUnknownMethod })
	f.agentIs(id, promptAgent, api.AgentIdle)
	var paused tea.Msg
	f.model.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		if d == promptPause {
			paused = fn(time.Time{})
		}
		return nil
	}
	for _, status := range []string{api.AgentIdle, api.AgentBlocked} {
		f.typeText("one")
		f.press("ctrl+enter")
		f.want(opened(id), sent(id, "s", "one"), wrotePrompt(id, "one"))
		f.agentIs(id, promptAgent, status)
		f.server.Requests()
		f.send(paused)
		if status == api.AgentIdle {
			f.want(insertedPrompt(id, ""), pressed(id, api.KeyEnter))
			f.wantLine("sent", "")
			f.field = ""
			continue
		}
		f.want(insertedPrompt(id, ""))
		if w := f.wantLine("a question", ""); !strings.Contains(w.note, "The text is in the input field") {
			t.Errorf("the note is %q", w.note)
		}
	}
}
