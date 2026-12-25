package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

var ctrlSpace = tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}

// listingArea is a testArea that names actions.
type listingArea struct {
	testArea
	typing bool
}

func (a *listingArea) Actions() []look.Action {
	return []look.Action{{Key: "v", Label: "Turn the view", Desc: "The other way round"}}
}

func (a *listingArea) Typing() bool { return a.typing }

// actions opens the list and types words into it.
func (f *fixture) actions(words string) []string {
	f.t.Helper()
	f.send(ctrlSpace)
	if words != "" {
		f.send(tea.PasteMsg{Content: words})
	}
	return f.commandIDs()
}

func (f *fixture) commandIDs() (out []string) {
	f.t.Helper()
	for _, r := range f.goList().layout(f.model).rows {
		if r.id != "" && !r.tail {
			out = append(out, r.id)
		}
	}
	return out
}

func TestEveryActionIsFound(t *testing.T) {
	f, id := claude(t, wide, 40)
	f.server.SetAgents(id, api.AgentIdle)
	f.settle()
	for _, a := range config.Actions {
		ids := f.actions(a.Help)
		want := "do:" + a.Name
		if a.Indexed {
			want += ":1"
		}
		if !slices.Contains(ids, want) {
			t.Errorf("%q does not find %s: %q", a.Help, want, ids)
		}
		if a.Desc == "" {
			t.Errorf("%s has no description", a.Name)
		}
		f.press("esc")
	}
}

func TestActionsListOrder(t *testing.T) {
	f, _ := claude(t, wide, 40)
	ids := f.actions("")
	if len(ids) < 2 || ids[0] != "prompt" || ids[1] != "do:split_vertical" {
		t.Errorf("starts with %q", ids)
	}
	if slices.ContainsFunc(ids, func(id string) bool { return strings.HasPrefix(id, "do:switch_") }) {
		t.Errorf("numbers show before anything is typed: %q", ids)
	}
	f.press("esc")
	if ids := f.actions("sr"); len(ids) == 0 || ids[0] != "do:split_vertical" {
		t.Errorf("sr finds %q", ids)
	}
	f.requests()
	f.press("enter")
	if got := f.requests(); len(got) != 1 || !strings.HasPrefix(got[0], "pane.split ") {
		t.Errorf("requests %q", got)
	}
}

func TestActionsKeyTwiceReachesTheProgram(t *testing.T) {
	f := start(t, wide, 24, onePane)
	f.send(ctrlSpace)
	f.goList()
	f.send(ctrlSpace)
	if got := f.requests(); f.model.pop != nil || len(got) != 1 || !strings.HasPrefix(got[0], "pane.key ") {
		t.Errorf("open %T, requests %q", f.model.pop, got)
	}
}

func TestSnippetFromActions(t *testing.T) {
	f, _, id := snipping(t, wide, 30, someSnippets)
	if f.actions("disk"); f.goList().chosen != snippetID+"disk" {
		t.Fatalf("chosen %q", f.goList().chosen)
	}
	f.press("enter")
	f.want(`pane.paste {"pane":"` + string(id) + `","text":"df -h","need_bracketed":true}`)

	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: promptAgent, Program: "bash"})
	f.settle()
	editor, err := newPromptEditor("run ")
	if err != nil {
		t.Fatal(err)
	}
	f.model.prompt = newPromptWindow(id)
	f.model.prompt.editor = editor
	f.actions("disk")
	f.press("enter")
	if got := f.promptText(); got != "run df -h" {
		t.Errorf("the prompt is %q", got)
	}
}

func TestActionsOfAnArea(t *testing.T) {
	f := start(t, wide, 24, onePane)
	area := &listingArea{testArea: testArea{title: "Files", available: true}}
	f.model.areas.list = []Area{area}
	f.send(wakeMsg{})
	f.model.openArea(1)
	f.settle()
	area.take()

	area.typing = true
	f.press(":")
	f.took(&area.testArea, "key :")
	area.typing = false
	f.press(":")
	if ids := f.commandIDs(); ids[0] != "area:0:Turn the view" {
		t.Errorf("starts with %q", ids[:3])
	}
	f.press("enter")
	f.took(&area.testArea, "key v")
}

func TestActionsScreens(t *testing.T) {
	f, _ := claude(t, wide, 30)
	f.actions("")
	f.snapshot("actions_wide")

	n := startNarrow(t, 40, 24, func(s *state.Session) { s.NewSpace("one", "") })
	n.actions("")
	n.snapshot("actions_narrow")
}
