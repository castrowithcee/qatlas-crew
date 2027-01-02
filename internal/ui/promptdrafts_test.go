package ui

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// wantDrafts checks for which panes a server takes this client to hold text.
func (f *fixture) wantDrafts(what string, want ...state.ID) {
	f.t.Helper()
	f.settle()
	wantDraftsOf(f.t, what, f.server, want...)
}

func wantDraftsOf(t *testing.T, what string, s *clienttest.Server, want ...state.ID) api.PromptDrafts {
	t.Helper()
	got := s.Drafts()
	if got == nil || got.Client == "" || !slices.Equal(got.Panes, want) {
		t.Fatalf("%s: told %+v, want %v", what, got, want)
	}
	return *got
}

func TestServerKnowsOfTextInALine(t *testing.T) {
	f := alwaysOpen(t, wide, 24, spacesNamed("api", "web"))
	f.goToSpace("api")
	id := f.model.client.Focused()
	f.wantDrafts("at first")
	f.typeText("go")
	f.wantDrafts("typed", id)
	f.send(tea.KeyPressMsg{Code: tea.KeyBackspace}, tea.KeyPressMsg{Code: tea.KeyBackspace})
	f.wantDrafts("deleted")
	f.typeText("go")
	f.goToSpace("web")
	f.wantDrafts("out of sight", id)
}

func TestServerKnowsOfTextInAWindow(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.wantDrafts("at first")
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
	f.press("ctrl+e")
	f.wantDrafts("while it is read", id)

	f, id = claude(t, wide, 24)
	f.press("ctrl+e")
	f.wantDrafts("with the text of the field", id)
	f.press("ctrl+s")
	f.wantDrafts("written")

	f, id = claude(t, wide, 24)
	f.model.insertPrompt(id) // without prompt.open
	f.wantDrafts("without text")
	f.typeText("x")
	f.wantDrafts("with text to paste", id)
	f.model.quit(nil)
	f.wantDrafts("at the end, as the text is in a file then")
}

func TestOlderServerIsNotToldOfText(t *testing.T) {
	f := alwaysOpen(t, wide, 24, sideBySide, proto.CapLargeTell)
	f.typeText("go")
	f.settle()
	if got := f.server.Drafts(); got != nil {
		t.Errorf("told %+v", got)
	}
}

// Each machine hears of its own text, and the next connection to it of all that is still there.
func TestServersKnowOfTextAfterANewConnection(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.goTo("one")
		id := f.writes("there").pane
		f.settle()
		lost := f.servers["one"]
		first := wantDraftsOf(t, "one", lost, id)
		wantDraftsOf(t, "here", f.servers[""])
		lost.Close()
		f.pass(time.Minute)
		if f.servers["one"] == lost {
			t.Fatal("no new connection")
		}
		f.settle()
		if next := wantDraftsOf(t, "one again", f.servers["one"], id); next.Client != first.Client {
			t.Errorf("the client is %q, and was %q", next.Client, first.Client)
		}
	})
}

// The client after an update takes the text over, with the name that the servers know it by.
func TestTextOverAnUpdate(t *testing.T) {
	f := alwaysOpen(t, wide, 24, sideBySide)
	f.model.side.Prompts.Dir = t.TempDir()
	id := f.model.client.Focused()
	f.typeText("go")
	f.settle()
	before := wantDraftsOf(t, "before", f.server, id)
	f.model.holdPrompts()
	f.model.prompts, f.model.drafts = nil, draftReports{}
	f.model.restorePrompts()
	f.send(tea.FocusMsg{})
	f.settle()
	after := wantDraftsOf(t, "after", f.server, id)
	if after.Client == before.Client || !slices.Equal(after.Before, []string{before.Client}) {
		t.Errorf("before %+v, after %+v", before, after)
	}
}
