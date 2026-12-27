package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const markedText = "docker run --rm --name a-name-longer-than-the-pane-is-wide alpine\nls -l"

// marked is a pane with text selected in it, which was copied already.
func marked(t *testing.T) (*fixture, string, state.ID) {
	t.Helper()
	f, path, id := snipping(t, 60, 40, someSnippets)
	f.server.Show(id, clienttest.Screen(60, 38, "some output"))
	testutil.WaitFor(t, deadline, "the screen", func() bool {
		f.send(wakeMsg{})
		return f.client.Screen(id) != nil
	})
	f.mark(id)
	f.wantCopies(markedText)
	return f, path, id
}

func (f *fixture) mark(id state.ID) {
	f.t.Helper()
	f.server.Selected(markedText)
	x, y := f.find("pane:" + string(id))
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y},
		tea.MouseMotionMsg{Button: tea.MouseLeft, X: x + 9, Y: y},
		tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x + 9, Y: y})
	f.settle()
	f.requests()
	if f.model.mark.pane != id || f.model.mark.dragging {
		f.t.Fatalf("not marked: %+v", f.model.mark)
	}
}

func (f *fixture) wantForm(text, kind string) {
	f.t.Helper()
	f.settle()
	if got := f.form(); got.body() != text || got.kind != kind {
		f.t.Errorf("the form holds %q as %s, want %q as %s", got.body(), got.kind, text, kind)
	}
	f.wantCopies()
}

func TestSaveSelectionAsSnippet(t *testing.T) {
	for name, open := range map[string]func(*fixture, state.ID){
		"right click": func(f *fixture, id state.ID) {
			f.rightClick("pane:" + string(id))
			f.choose("Save as snippet")
		},
		"long press": func(f *fixture, id state.ID) {
			f.longPress("pane:" + string(id))
			f.choose("Save as snippet")
		},
		"list of actions": func(f *fixture, _ state.ID) {
			f.press("ctrl+b")
			f.put("save as")
			f.press("enter")
		},
		"own key": func(f *fixture, _ state.ID) {
			cfg, probs := config.Parse("config.yaml", []byte("format: 1\nkeys:\n  save_snippet: ctrl+t\n"))
			if len(probs) > 0 {
				f.t.Fatal(probs)
			}
			f.model.side.Prompts = &Prompts{Keys: cfg.Keymap}
			f.press("ctrl+t")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, path, id := marked(t)
			f.server.Selected("drawn there since")
			open(f, id)
			f.wantForm(markedText, snippets.KindCommand)
			if f.model.mark.pane != "" || !slices.Contains(f.requests(), target2(api.MethodPaneSelectClear, id)) {
				t.Error("the text is still marked")
			}
			f.put("mine")
			f.press("ctrl+s")
			if got := saved(t, path, "mine").Command; strings.TrimRight(got, "\n") != markedText {
				t.Errorf("saved %q", got)
			}
		})
	}
}

func TestSaveSelectionKeptWithoutCopying(t *testing.T) {
	f, _, id := marked(t)
	withMouse(f, func(m *config.Mouse) { m.CopyOnSelect = false })
	f.mark(id)
	f.wantCopies()
	f.rightClick("pane:" + string(id))
	f.choose("Save as snippet")
	f.wantForm(markedText, snippets.KindCommand)
}

func TestSaveSelectionOfAnAgentIsText(t *testing.T) {
	f, _, id := marked(t)
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: promptAgent, Program: promptAgent})
	f.settle()
	f.rightClick("pane:" + string(id))
	f.choose("Save as snippet")
	f.wantForm(markedText, snippets.KindText)
}

func TestSaveSnippetWithoutSelection(t *testing.T) {
	f, _, id := marked(t)
	f.on("pane:" + string(id)) // drops what is marked
	f.settle()
	f.requests()
	f.rightClick("pane:" + string(id))
	f.choose("Save as snippet")
	f.wantForm("", snippets.KindCommand)
	if got := f.requests(); slices.Contains(got, target2(api.MethodPaneSelection, id)) {
		t.Errorf("it read a selection: %v", got)
	}
	f.press("esc")
	if f.model.pop != nil {
		t.Errorf("cancel leads to %T", f.model.pop)
	}
}

func TestMenuKeepsTheSelection(t *testing.T) {
	f, _, id := marked(t)
	f.longPress("pane:" + string(id))
	if len(f.entries()) == 0 || f.model.mark.pane != id {
		t.Error("the menu dropped it")
	}
	f.press("esc")
	if f.model.mark.pane != "" {
		t.Error("closing the menu keeps it")
	}
	f.mark(id)
	f.press("ctrl+b", "ctrl+b") // the second one is for the program
	if f.model.mark.pane != "" {
		t.Error("a key for the program keeps it")
	}
}

func TestSaveSelectionByMouseAlone(t *testing.T) {
	f, _, id := marked(t)
	f.model.side.Narrow = func() int { return 80 }
	f.model.relayout()
	f.mark(id)
	f.wantCopies(markedText)
	f.sub("Pane", "Save as snippet")
	f.wantForm(markedText, snippets.KindCommand)
}

func TestSaveSelectionBeforeItsTextIsKnown(t *testing.T) {
	f, _, id := marked(t)
	f.model.mark.text = nil
	f.model.saveSelection(id)
	f.typeText("n") // the form has the keys already
	f.wantForm(markedText, snippets.KindCommand)
	if got := f.form().name.String(); got != "n" {
		t.Errorf("the name is %q", got)
	}
}
