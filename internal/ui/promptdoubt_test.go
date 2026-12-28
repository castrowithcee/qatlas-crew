package ui

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
)

// lostWhileWriting has a line with text whose connection ended while key wrote it to a field that cannot be read, and
// is there again.
func lostWhileWriting(t *testing.T, key, method string) *fleet {
	t.Helper()
	f := newFleet(t, "one")
	f.model.side.Prompts.Always = func() bool { return true }
	id := f.model.client.Focused()
	agent := func() {
		s := f.servers["one"]
		s.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: promptAgent})
		s.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) { return api.PromptOpened{Insert: true}, "" })
		for _, m := range []string{api.MethodPromptSend, api.MethodPromptInsert} {
			s.Answer(m, func(json.RawMessage) (any, string) { return nil, "" })
		}
	}
	agent()
	f.goTo("one")
	lost := f.servers["one"]
	lost.Answer(method, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
	f.send(keys("g", "o", key)...)
	f.settle()
	if w := f.model.prompt(); w == nil || !w.writing {
		t.Fatalf("the text is not on its way\n%s", f.screen())
	}
	lost.Close()
	f.pass(time.Minute)
	if f.servers["one"] == lost {
		t.Fatal("no new connection")
	}
	agent()
	f.settle()
	f.holdsText("after the loss", "go")
	f.quiet()
	return f
}

func (f *fleet) holdsText(what, want string) {
	f.t.Helper()
	w := f.model.prompt()
	if w == nil {
		f.t.Fatalf("%s: no line\n%s", what, f.screen())
	}
	if text, _ := w.editor.Snapshot(); text != want || w.writing {
		f.t.Errorf("%s: the line holds %q, writing %t, want %q", what, text, w.writing, want)
	}
}

// The agent may have the text already, so it gets it again only after a question.
func TestAlwaysOpenAsksBeforePastingAgain(t *testing.T) {
	for name, tc := range map[string]struct{ key, method, note string }{
		"send":  {"ctrl+enter", api.MethodPromptSend, "Not sent: the agent may have your text already."},
		"apply": {"ctrl+s", api.MethodPromptInsert, "Not applied: the agent may have your text already."},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f := lostWhileWriting(t, tc.key, tc.method)
				id := f.model.client.Focused()
				wrote := sent(id, "", "go")
				if name == "apply" {
					wrote = insertedPrompt(id, "go")
				}
				for range 2 { // declining does not settle it
					f.send(keys(tc.key)...)
					f.wants("one", opened(id))
					f.says(tc.note, "the agent can get it twice")
					f.send(keys("enter")...)
					f.wants("one")
					f.holdsText("declined", "go")
				}
				f.send(keys(tc.key)...)
				f.wants("one", opened(id))
				f.send(keys("left", "enter")...)
				f.wants("one", wrote)
				f.holdsText("pasted again", "")

				f.send(keys("n", tc.key)...)
				f.settle()
				if f.model.pop != nil {
					t.Error("it asks about the next text")
				}
				f.holdsText("the next text", "")
			})
		})
	}
}

// The doubt goes over an update of the client with the text.
func TestDoubtAboutATextIsHeld(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := lostWhileWriting(t, "ctrl+enter", api.MethodPromptSend)
		f.model.holdPrompts()
		f.model.prompts = nil
		f.model.restorePrompts()
		if len(f.model.prompts) != 1 || !f.model.prompts[0].doubted {
			t.Errorf("%d windows are back, or without the doubt", len(f.model.prompts))
		}
	})
}
