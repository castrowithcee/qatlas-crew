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

func (a *listingArea) MenuEntries() []MenuEntry {
	return []MenuEntry{{Action: look.Action{Label: "Turn the view"}},
		{Action: look.Action{Label: "Rename", Desc: "The marked one"}, Msg: loadedMsg{"Files renamed"}}}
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

func TestSidebarActionIsFoundByItsWords(t *testing.T) {
	f, _ := claude(t, wide, 40)
	for _, words := range []string{"collapse", "expand", "hide", "show hide"} {
		if ids := f.actions(words); !slices.Contains(ids, "do:toggle_sidebar") {
			t.Errorf("%q finds only %q", words, ids)
		}
		f.press("esc")
	}
	for _, r := range config.Default().KeyRows() {
		if r.Name == "toggle_sidebar" && !keyRowMatches(r, []string{"hide"}, "") {
			t.Error("the table of keys does not find it by hide")
		}
	}
}

func TestEveryActionIsFound(t *testing.T) {
	f, id := claude(t, wide, 40)
	f.server.SetAgents(id, api.AgentIdle)
	f.settle()
	withSessions(f)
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
	if got := f.requests(); len(got) != 1 || !strings.HasPrefix(got[0], "stack.split ") {
		t.Errorf("requests %q", got)
	}
}

func TestSnippetFromActions(t *testing.T) {
	f, _, id := snipping(t, wide, 30, someSnippets)
	if f.actions("disk"); f.goList().chosen != snippetID+ownSource+"/disk" {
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
	f.model.addPrompt(id).editor = editor
	f.actions("disk")
	f.press("enter")
	if got := f.promptText(); got != "run df -h" {
		t.Errorf("the prompt is %q", got)
	}

	// Its values are asked for here too, and do no harm.
	window := f.model.prompt()
	f.actions("follow")
	f.press("enter")
	f.asks("follow log")
	f.send(tea.PasteMsg{Content: "my unit\x1b"})
	f.press("enter")
	if got := f.promptText(); got != "run df -hjournalctl -fu 'my unit'" || f.model.prompt() != window {
		t.Errorf("the prompt is %q", got)
	}
	f.actions("copy files") // for files, which there are none
	f.press("enter")
	if !f.model.hint.bad || f.model.pop != nil || f.model.prompt() != window {
		t.Errorf("hint %+v, open %T", f.model.hint, f.model.pop)
	}
	f.want()
}

func TestOwnCommandsInActions(t *testing.T) {
	f := startCommands(t)
	f.actions("lazygit") // what the description calls Git
	row := f.listed()[0]
	if row != "Git Your command · lazygit ctrl+b y" {
		t.Errorf("row %q", row)
	}
	f.press("esc")
	f.actions("run it")
	f.press("enter")
	f.want(`command.run {"pane":"` + string(f.paneIDs()[0]) + `","type":"shell","command":"run it","label":"run it"}`)
}

// An open prompt is not opened anew, which would lose its text.
func TestActionsOverAPrompt(t *testing.T) {
	f, _ := claude(t, wide, 40)
	f.press("ctrl+e")
	window := f.model.prompt()
	f.press("ctrl+b")
	if !f.lists() || slices.Contains(f.commandIDs(), "prompt") {
		t.Errorf("open %T", f.model.pop)
	}
	f.press("ctrl+b")
	if f.model.pop != nil || f.model.prompt() != window {
		t.Error("twice does not lead back to the text")
	}
	f.readKeys("format: 1\nkeys:\n  prefix: ctrl+a\n")
	f.press("ctrl+a", "x") // the key of the editor to select all
	if got := f.promptText(); f.model.pop != nil || got != "x" {
		t.Errorf("open %T, the prompt is %q", f.model.pop, got)
	}
}

func TestActionsMeanThePaneTheyOpenedOver(t *testing.T) {
	f := start(t, wide, 40, panes)
	ids := f.paneIDs()
	f.actions("close the pane")
	f.client.Act(api.MethodPaneFocus, api.Target{ID: ids[1]})
	f.settle()
	f.requests()
	f.press("enter")
	f.want(target2(api.MethodPaneFocus, ids[0]), target2(api.MethodPaneClose, ids[0]))

	first := f.client.Focused()
	f.actions("zoom")
	f.server.Change(func(s *state.Session) {
		if err := s.ClosePane(first); err != nil {
			t.Error(err)
		}
	})
	f.settle()
	f.requests()
	f.press("enter")
	f.want()
	if !f.model.hint.bad {
		t.Error("nothing says that the pane has gone")
	}
}

func TestActionsOfAnArea(t *testing.T) {
	f := start(t, wide, 24, onePane)
	f.readKeys(factoryBindings)
	area := &listingArea{testArea: testArea{title: "Files"}}
	f.offer(area)
	f.on("area:files")
	f.settle()
	area.take()

	area.typing = true
	f.press(":")
	f.took(&area.testArea, "key :")
	area.typing = false
	f.press(":")
	if ids := f.commandIDs(); !slices.Equal(ids[:3], []string{"area:Turn the view", "area:Rename", "do:split_vertical"}) {
		t.Errorf("starts with %q", ids[:3])
	}
	f.press("enter")
	f.took(&area.testArea, "key v")
	f.press(":", "down", "enter") // an entry of its menu
	if area.text != "Files renamed" {
		t.Errorf("the area shows %q", area.text)
	}

	// What was marked elsewhere meanwhile is not what the list was about.
	f.press(":")
	scope := f.goList().scope
	f.press("esc")
	f.on("tab:" + string(f.model.space().Tabs[0].ID))
	f.settle()
	f.model.carryOut(scope, func() (command, bool) { return scope.actions[0], true })
	f.took(&area.testArea)
}

func TestActionsScreens(t *testing.T) {
	f, _ := claude(t, wide, 30)
	f.readKeys(factoryBindings)
	f.actions("")
	f.snapshot("actions_wide")

	n := startNarrow(t, 40, 24, func(s *state.Session) { s.NewSpace("one", "") })
	n.readKeys(factoryBindings)
	n.actions("")
	n.snapshot("actions_narrow")
}

func TestActionsShowTheKeysInEffect(t *testing.T) {
	f := start(t, wide, 30, panes)
	ownKeys(t, f, "  prefix: ctrl+a\n  zoom: [ctrl+alt+z, prefix+y]\n  close_pane: prefix+x\n")
	for name, key := range map[string]string{"zoom the group": "ctrl+alt+z", "close the pane": "ctrl+a x", "split right": "to the right"} {
		f.actions(name)
		if row := f.listed()[0]; !strings.HasSuffix(row, key) {
			t.Errorf("%s: %q", name, row)
		}
		f.press("esc")
	}
}
