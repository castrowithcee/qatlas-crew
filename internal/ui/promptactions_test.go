package ui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// editFromActions finds "Edit prompt" in the list of actions with the keyboard alone and checks that what is typed then
// goes into the editor.
func (f *fixture) editFromActions(what string) {
	f.t.Helper()
	if ids := f.actions("edit prompt"); len(ids) == 0 || ids[0] != "prompt" {
		f.t.Fatalf("%s: finds %q", what, ids)
	}
	f.press("enter")
	f.settle()
	w := f.model.prompt()
	if w == nil || w.editor == nil {
		f.t.Fatalf("%s: the editor has no keyboard\n%s", what, f.screen())
	}
	before, _ := w.editor.Snapshot()
	f.typeText("~")
	if after, _ := w.editor.Snapshot(); after == before {
		f.t.Errorf("%s: what is typed goes elsewhere", what)
	}
}

func TestEditPromptFromActions(t *testing.T) {
	layouts := []string{config.PromptLine, config.PromptBelow, config.PromptSidebar, config.PromptFree, config.PromptLarge}
	for _, as := range layouts {
		t.Run(as, func(t *testing.T) {
			f := inSidebar(t, 160, 40, onePane)
			f.opensAs(as)
			f.editFromActions("the terminal has the keyboard")
			f.editFromActions("the editor has it")
			if len(f.model.prompts) != 1 {
				t.Errorf("%d editors", len(f.model.prompts))
			}
			f.model.giveKeys(f.model.prompt())
			f.model.leaveView()
			f.settle()
			f.editFromActions("the agent has it beside the editor")
			for _, kind := range []state.Kind{state.KindOverview, state.KindFiles, state.KindGit} {
				f.model.openArea(kind)
				f.settle()
				if f.model.viewWithKeys() != kind {
					t.Fatalf("%q has the keyboard, want %q", f.model.viewWithKeys(), kind)
				}
				f.editFromActions(string(kind) + " has it beside the editor")
				f.model.dropPrompt(f.model.prompt())
				f.model.openArea(kind)
				f.settle()
				f.editFromActions(string(kind) + " has it")
			}
		})
	}
}

func TestEditPromptFromActionsWithALineThatStays(t *testing.T) {
	f := alwaysOpen(t, 160, 40, onePane)
	f.offer(&testArea{title: "Files"})
	f.editFromActions("the line has the keyboard")
	f.editFromActions("the larger editor has it")
	f.model.openArea(state.KindFiles)
	f.settle()
	f.editFromActions("a view has it")
	f.model.handToAgent(f.model.prompt())
	f.settle()
	f.editFromActions("the agent has it")
}

func TestNoEditPromptWithoutAnAgent(t *testing.T) {
	f := inSidebar(t, 160, 40, onePane)
	f.server.Describe(api.Pane{ID: f.paneIDs()[0], Status: api.StatusRunning})
	f.settle()
	for _, in := range []string{"the terminal", "a view"} {
		if ids := f.actions("edit prompt"); slices.Contains(ids, "prompt") {
			t.Errorf("%s: finds %q", in, ids)
		}
		f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
		f.press("esc")
		f.model.openArea(state.KindFiles)
		f.settle()
	}
}
