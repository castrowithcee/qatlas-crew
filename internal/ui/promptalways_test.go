package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/clipboard"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// standing is a user interface with prompt_always_open on and agents in every pane.
type standing struct {
	*fixture
	always bool
	field  string // what the input field of every agent holds
}

func alwaysOpen(t *testing.T, width, height int, setup func(*state.Session), lacks ...string) *standing {
	t.Helper()
	f := &standing{fixture: startSide(t, width, height, &Sidebar{Narrow: func() int { return 0 }}, setup, lacks...), always: true}
	f.model.side.Prompts.Always = func() bool { return f.always }
	for _, sp := range f.client.Spaces() {
		for _, tab := range sp.Tabs {
			f.server.Describe(api.Pane{ID: tab.Pane.ID, Status: api.StatusRunning, Agent: promptAgent})
		}
	}
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return api.PromptOpened{Text: f.field, State: "s"}, ""
	})
	f.server.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { f.field = ""; return nil, "" })
	f.server.Answer(api.MethodPromptWrite, func(raw json.RawMessage) (any, string) {
		var p api.PromptWrite
		_ = json.Unmarshal(raw, &p)
		f.field = p.Text
		return api.PromptWritten{}, ""
	})
	f.settle()
	f.server.Requests()
	return f
}

// turn is the switch on the settings page.
func (f *standing) turn(on bool) {
	f.always = on
	f.model.relayout()
	f.settle()
}

func (f *standing) agentIs(id state.ID, agent, status string) {
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: agent, AgentStatus: status})
	f.settle()
}

func insets(id state.ID, cols, rows int) string {
	req, _ := json.Marshal(api.PaneInset{Pane: id, Cols: cols, Rows: rows})
	return "pane.inset " + string(req)
}

var agentKeyNames = map[api.KeyCode]string{api.KeyEscape: "esc", api.KeyEnter: "enter", api.KeyTab: "tab", api.KeyBackTab: "shift+tab",
	api.KeyUp: "up", api.KeyDown: "down", api.KeyLeft: "left", api.KeyRight: "right", api.KeyPageUp: "pgup", api.KeyPageDown: "pgdown"}

// toAgents is what the programs got: their keys, with what was not a press behind it, and anything else as it is.
func (f *standing) toAgents() []string {
	f.t.Helper()
	var out []string
	for _, r := range f.requests() {
		raw, ok := strings.CutPrefix(r, "pane.key ")
		if !ok {
			out = append(out, r)
			continue
		}
		var p api.PaneKey
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			f.t.Fatal(err)
		}
		name := agentKeyNames[p.Key.Code]
		if p.Key.Code == api.KeyRune {
			name = string(p.Key.Rune)
		}
		if p.Key.Mods&api.ModCtrl != 0 {
			name = "ctrl+" + name
		}
		out = append(out, name+map[api.KeyAction]string{api.KeyRepeat: " repeat", api.KeyRelease: " release"}[p.Key.Action])
	}
	return out
}

func (f *standing) wantAgents(what string, want ...string) {
	f.t.Helper()
	if got := f.toAgents(); !slices.Equal(got, want) {
		f.t.Errorf("%s: the agents got %q, want %q", what, got, want)
	}
}

func (f *standing) wantLine(what, text string) *promptWindow {
	f.t.Helper()
	w := f.model.prompt()
	if w == nil || !w.stays {
		f.t.Fatalf("%s: the line has not got the keyboard\n%s", what, f.screen())
	}
	if got := f.promptText(); got != text || f.placed().as != config.PromptLine {
		f.t.Errorf("%s: %q as %q, want %q as a line", what, got, f.placed().as, text)
	}
	return w
}

func TestNothingChangesWithoutAlwaysOpen(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	f.turn(false)
	f.server.Requests()
	id := f.paneIDs()[0]
	f.agentIs(id, promptAgent, api.AgentBlocked)
	f.agentIs(id, promptAgent, api.AgentIdle)
	if len(f.model.prompts) != 0 {
		t.Fatal("there is a window")
	}
	f.want()
	f.press("esc")
	f.wantAgents("without a line", "esc")
	if config.Default().PromptAlwaysOpen {
		t.Error("it is on from the start")
	}
}

func TestAlwaysOpenSendsAgainAndAgain(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	id := f.paneIDs()[0]
	f.wantLine("at first", "")
	f.snapshot("prompt_always")
	if got, _ := f.model.lineButtons(f.model.prompt()); strings.Contains(got, f.model.iconStyles().Icon(look.ActionIcon("Close"))) {
		t.Error("the line can be closed")
	}
	for _, text := range []string{"one", "two"} {
		f.typeText(text)
		f.press("enter")
		f.press("backspace")
		f.want() // enter sends nothing, and nothing is read before
		f.press("ctrl+enter")
		f.want(opened(id), sent(id, "s", text))
		f.wantLine("after "+text, "")
	}
	f.send(tea.PasteMsg{Content: "three\n"})
	f.settle()
	f.want()
	f.wantLine("a paste", "three\n")
	f.press("ctrl+s")
	f.want(opened(id), wrotePrompt(id, "three\n"))
	f.wantLine("applied", "")
}

// What is typed while a prompt is on its way is the next one.
func TestAlwaysOpenKeepsWhatIsTypedMeanwhile(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	id := f.paneIDs()[0]
	f.typeText("one")
	f.send(keys("ctrl+enter")...)
	f.typeText("tw")
	f.send(tea.PasteMsg{Content: "o"})
	f.send(keys("ctrl+enter")...)
	f.typeText("three")
	f.send(keys("ctrl+enter")...)
	f.typeText("x")
	f.want(opened(id), sent(id, "s", "one"), opened(id), sent(id, "s", "two"), opened(id), sent(id, "s", "three"))
	f.wantLine("the rest", "x")

	f.server.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { return "why", api.CodePromptRefused })
	f.send(keys("ctrl+enter", "y", "enter", "ctrl+enter")...)
	f.want(opened(id), sent(id, "s", "x"))
	if w := f.wantLine("after a failure", "xy\n"); w.note != "Not sent: why" {
		t.Errorf("the note is %q", w.note)
	}
}

func TestAlwaysOpenNeverOverwritesTheField(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	id := f.paneIDs()[0]
	f.field = "old"
	f.typeText("new")
	f.press("ctrl+enter")
	f.want(opened(id))
	if w := f.wantLine("the field is taken", "old\nnew"); !strings.Contains(w.note, "in front of yours") || !w.modified() {
		t.Errorf("the note is %q", w.note)
	}
	f.field = "older" // typed there meanwhile
	f.press("ctrl+enter")
	f.want(opened(id))
	f.wantLine("once more", "older\nnew")
	f.press("ctrl+enter")
	f.want(opened(id), sent(id, "s", "older\nnew"))
	f.wantLine("sent", "")

	f.field = "old"
	f.typeText("new")
	f.press("ctrl+s")
	f.want(opened(id))
	f.press("ctrl+a", "delete")
	f.typeText("mine")
	f.press("ctrl+s")
	f.want(opened(id), wrotePrompt(id, "mine"))
	f.press("enter") // in the empty line, for what is in the field now
	f.wantAgents("the applied text", "enter")
}

func TestAlwaysOpenWithAFieldThatCannotBeRead(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	id := f.paneIDs()[0]
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return "the prompt holds a folded text", api.CodePromptRefused
	})
	f.typeText("new")
	f.press("ctrl+enter")
	f.want(opened(id))
	if !strings.Contains(f.lines(), "Not sent: the prompt holds a folded text") {
		t.Fatalf("it is not said\n%s", f.screen())
	}
	f.press("enter") // keeps the text
	f.want()
	f.wantLine("kept", "new")
	f.press("ctrl+enter")
	f.on("choice:0")
	f.want(opened(id), sent(id, "", "new"))
	f.wantLine("pasted", "")

	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) { return api.PromptOpened{Insert: true}, "" })
	f.typeText("more")
	f.press("ctrl+enter")
	f.want(opened(id), sent(id, "", "more"))
	if w := f.wantLine("pasted at once", ""); !strings.Contains(f.screen(), "Send also sends what its own field holds") ||
		f.placed().box.Height != promptLineLeast || w.modified() {
		t.Errorf("screen\n%s", f.screen())
	}
}

func TestAlwaysOpenLeavesKeysToTheAgent(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	for _, key := range []string{"esc", "esc", "enter", "up", "down", "left", "right", "tab", "ctrl+c", "ctrl+r", "ctrl+z",
		"ctrl+s", "ctrl+f", "ctrl+a"} {
		f.press(key)
		f.wantAgents(key+" without text", key)
	}
	f.send(tea.KeyPressMsg{Code: tea.KeyPgUp}, tea.KeyPressMsg{Code: tea.KeyPgDown})
	f.wantAgents("pages", "pgup", "pgdown")
	f.press("ctrl+b", "ctrl+b")
	f.wantAgents("the prefix twice", "ctrl+b")
	f.send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if got := f.toAgents(); len(got) != 1 {
		t.Errorf("shift+tab: %q", got)
	}
	f.local, f.model.texts.read = nil, func() string { return "" }
	for _, key := range []string{"backspace", "delete", "ctrl+v"} { // the line's, also where they do nothing
		f.press(key)
	}
	f.press("backspace")
	f.wantAgents("what writes and deletes", "ctrl+v", "ctrl+v release") // there was no text to paste

	f.press("a", "left", "up", "tab")
	f.press("esc", "esc", "ctrl+c")
	f.wantAgents("with text", "esc", "esc", "ctrl+c")
	f.press("ctrl+a", "ctrl+c")
	f.wantAgents("with a selection")
	if len(f.local) != 1 {
		t.Errorf("copied %q", f.local)
	}
	if text := f.promptText(); !strings.Contains(text, "a") {
		t.Errorf("the text is %q", text)
	}
	f.press("delete")
	f.press("ctrl+z")
	f.wantAgents("bringing the text back")
	if text := f.promptText(); !strings.Contains(text, "a") {
		t.Errorf("the text is not back: %q", text)
	}
}

// A key goes on where it was pressed, however the text changes meanwhile.
func TestAlwaysOpenHeldKeys(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	press := func(code rune, repeats int) {
		f.send(tea.KeyPressMsg{Code: code})
		for range repeats {
			f.send(tea.KeyPressMsg{Code: code, IsRepeat: true})
		}
		f.send(tea.KeyReleaseMsg{Code: code})
	}
	press(tea.KeyEscape, 2)
	f.wantAgents("a held key", "esc", "esc repeat", "esc repeat", "esc release")
	f.typeText("ab")
	press(tea.KeyEscape, 1)
	f.wantAgents("with text", "esc", "esc repeat", "esc release")
	press(tea.KeyBackspace, 5)
	f.wantAgents("deleting the text")
	f.typeText("x")
	f.send(keys("ctrl+enter")...)
	f.settle()
	f.server.Requests()
	f.send(tea.KeyPressMsg{Code: tea.KeyEnter, IsRepeat: true}, tea.KeyReleaseMsg{Code: tea.KeyEnter})
	f.wantAgents("sending")
	f.wantLine("sending", "")
	f.typeText("x")
	press(tea.KeyEnter, 2)
	f.wantAgents("new lines")
	f.wantLine("new lines", "x\n\n\n")
}

func TestAlwaysOpenAndAQuestion(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	id := f.paneIDs()[0]
	f.typeText("beg")
	f.agentIs(id, promptAgent, api.AgentBlocked)
	f.typeText("un1")
	f.wantAgents("typing on")
	f.wantLine("a question", "begun1")
	f.press("backspace")
	f.snapshot("prompt_always_asked")

	f.press("ctrl+e")
	f.press("1", "enter")
	f.wantAgents("given with the key", "1", "enter")
	f.press("ctrl+e")
	f.wantLine("taken back", "begun")
	f.press("ctrl+e")
	f.agentIs(id, promptAgent, api.AgentWorking)
	f.wantLine("answered", "begun")
	f.agentIs(id, promptAgent, api.AgentBlocked)
	f.wantLine("the next question", "begun")

	at := f.tile(id).inner
	f.tap(at.X+1, at.Y+1)
	f.server.Requests()
	f.press("2")
	f.wantAgents("given with a click", "2")
	f.agentIs(id, promptAgent, api.AgentWorking)
	f.wantLine("answered after a click", "begun")

	// What the user gave to the agent before it asked stays there.
	at = f.tile(id).inner
	f.tap(at.X+1, at.Y+1)
	f.agentIs(id, promptAgent, api.AgentBlocked)
	f.agentIs(id, promptAgent, api.AgentIdle)
	f.server.Requests()
	f.press("x")
	f.wantAgents("after a click", "x")
	f.press("ctrl+e")
	f.wantLine("back", "begun")
}

// A Windows console reports a held key as further presses.
func TestAlwaysOpenGivesTheKeyboardOnceForAHeldKey(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	f.agentIs(f.paneIDs()[0], promptAgent, api.AgentBlocked)
	hold, up := downKey('E', 18, 5, stateLeftCtrl), upKey('E', 18, 5, stateLeftCtrl)
	f.console(hold, hold, hold)
	if f.model.prompt() != nil {
		t.Error("the held key takes the keyboard back")
	}
	f.console(up, hold, hold, up)
	f.wantLine("pressed again", "")
}

func TestAlwaysOpenAsksAgainAfterAnotherAgent(t *testing.T) {
	f := alwaysOpen(t, 230, 40, sideBySide)
	ids, first := f.paneIDs(), f.client.Focused()
	f.agentIs(first, promptAgent, api.AgentBlocked)
	f.press("ctrl+e")
	if f.model.prompt() != nil {
		t.Fatal("the agent has not got the keyboard")
	}
	f.model.focusPane(other(ids, first))
	f.settle()
	f.model.focusPane(first)
	f.settle()
	f.wantLine("back at the question", "")
}

// Without a text, the menu of a question works from the line, and only what writes stays in it.
func TestAlwaysOpenAnswersFromTheEmptyLine(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	f.agentIs(f.paneIDs()[0], promptAgent, api.AgentBlocked)
	f.press("down", "enter")
	f.wantAgents("the menu", "down", "enter")
	f.typeText("y")
	f.wantAgents("a letter")
	f.wantLine("a letter", "y")
}

// The question comes between the text and enter: the text is in the field, and not in the line as well.
func TestAlwaysOpenMeetsAQuestion(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	f.server.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { return "it asks", api.CodePromptUnsent })
	f.typeText("text")
	f.press("ctrl+enter")
	if w := f.wantLine("unsent", ""); w.note != "Not sent: it asks" || w.modified() || w.placed {
		t.Errorf("the note is %q", w.note)
	}
	f.typeText("x")
	if w := f.wantLine("going on", "x"); w.note != "" {
		t.Error("the note stays for good")
	}
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) { return "it waits", api.CodePromptRefused })
	f.server.Describe(api.Pane{ID: f.paneIDs()[0], Status: api.StatusRunning, Agent: promptAgent, AgentStatus: api.AgentBlocked})
	f.settle()
	f.press("ctrl+enter")
	if w := f.wantLine("a question", "x"); w.note != "Not sent: it waits" || f.model.pop != nil {
		t.Errorf("the note is %q", w.note)
	}
}

func TestAlwaysOpenFollowsItsAgent(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	id := f.paneIDs()[0]
	f.agentIs(id, "", "")
	if len(f.model.prompts) != 0 {
		t.Fatal("the line stays without an agent")
	}
	f.want(insets(id, 0, 0))
	f.press("x")
	f.wantAgents("the shell", "x")

	f.agentIs(id, promptAgent, api.AgentIdle)
	f.want(insets(id, 0, 3))
	f.typeText("begun")
	f.agentIs(id, "", "")
	f.want(insets(id, 0, 0))
	f.press("x")
	f.wantAgents("the shell beside a text", "x")
	if len(f.model.prompts) != 1 || !f.model.changedPrompts() {
		t.Fatal("the text is gone")
	}
	f.agentIs(id, promptAgent, api.AgentIdle)
	f.wantLine("the next agent", "begun")
	f.want(insets(id, 0, 3))
}

func TestAlwaysOpenBetweenTwoAgents(t *testing.T) {
	f := alwaysOpen(t, 230, 40, sideBySide)
	ids := f.paneIDs()
	f.typeText("first")
	f.model.focusPane(other(ids, f.client.Focused()))
	f.settle()
	f.wantLine("the other one", "")
	f.typeText("second")
	at := f.tile(f.client.Focused()).inner
	f.tap(at.X+1, at.Y+1)
	f.press("x")
	if f.model.prompt() != nil {
		t.Error("a click does not give the keyboard to the agent")
	}
	f.model.focusPane(other(ids, f.client.Focused()))
	f.settle()
	f.wantLine("back at the first", "first")
	f.model.focusPane(other(ids, f.client.Focused()))
	f.settle()
	f.wantLine("coming back", "second")
	f.server.Requests()
	f.press("ctrl+enter")
	f.want(opened(f.client.Focused()), sent(f.client.Focused(), "s", "second"))
}

func other(ids []state.ID, than state.ID) state.ID {
	return ids[slices.IndexFunc(ids, func(id state.ID) bool { return id != than })]
}

func TestAlwaysOpenIsSwitched(t *testing.T) {
	f := alwaysOpen(t, 230, 40, sideBySide)
	id := f.client.Focused()
	f.typeText("begun")
	f.turn(false)
	if len(f.model.prompts) != 1 || f.promptText() != "begun" {
		t.Fatalf("%d windows are open", len(f.model.prompts))
	}
	f.want(insets(f.paneIDs()[0], 0, 0), insets(f.paneIDs()[1], 0, 0))
	promptTarget(f.fixture, promptCancel) // it is a usual line again
	f.field = "old"
	f.press("ctrl+enter")
	f.want(opened(id)) // it still has to look
	if f.promptText() != "old\nbegun" {
		t.Errorf("the text is %q", f.promptText())
	}
	f.press("ctrl+enter")
	f.want(opened(id), sent(id, "s", "old\nbegun"))
	if len(f.model.prompts) != 0 {
		t.Error("it stays after sending")
	}

	// A window that is open becomes one that stays.
	f.field = "held"
	f.press("ctrl+e")
	f.server.Requests()
	f.turn(true)
	f.wantLine("switched on", "held")
	f.typeText("!")
	f.server.Requests()
	f.press("ctrl+enter")
	f.want(opened(id), sent(id, "s", "held!"))
	f.wantLine("sent", "")
	if len(f.model.prompts) != 2 {
		t.Errorf("%d windows are open", len(f.model.prompts))
	}
}

func TestAlwaysOpenAndTheLargerLayouts(t *testing.T) {
	f := alwaysOpen(t, 200, 40, onePane)
	id := f.paneIDs()[0]
	is := func(what, as string) {
		t.Helper()
		if got := f.placed().as; got != as {
			t.Errorf("%s: it is %q, want %q", what, got, as)
		}
	}
	f.typeText("a")
	f.press("ctrl+e")
	is("the key", config.PromptBelow)
	f.press("enter", "b", "ctrl+e")
	f.wantLine("the key again", "a\nb")
	f.press("ctrl+e")
	f.moveWindow(config.PromptBeside)
	f.press("ctrl+e", "ctrl+e")
	is("the last choice", config.PromptBeside)
	f.want(insets(id, 87, 3), insets(id, 0, 3), insets(id, 87, 3))
	f.press("esc")
	if f.title() != "Discard changes?" {
		t.Fatalf("no question\n%s", f.screen())
	}
	f.on("choice:1")
	f.settle()
	f.wantLine("closed", "")
	f.press("ctrl+e", "esc")
	f.wantLine("closed without text", "")
	f.press("ctrl+e", "x")
	f.server.Requests()
	f.press("ctrl+enter")
	f.want(opened(id), sent(id, "s", "x"), insets(id, 0, 3))
	f.wantLine("sent from there", "")
	if !f.model.promptButton() {
		t.Error("no button to edit the prompt")
	}
	f.model.openPrompt(id, nil)
	is("the button", config.PromptBeside)
}

// The way to the agent without a mouse.
func TestAlwaysOpenHandsOverTheKeyboard(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	f.press("ctrl+space")
	f.typeText("type in the agent")
	f.press("enter")
	f.server.Requests()
	f.press("x")
	f.wantAgents("handed over", "x")
	f.press("ctrl+space")
	if strings.Contains(f.lines(), "Type in the agent") {
		t.Error("it is offered where the agent has the keyboard")
	}
	f.press("esc")
	f.press("ctrl+e")
	f.wantLine("and back", "")
	if look.ActionIcon("Type in the agent") == "" {
		t.Error("no icon")
	}
}

func TestAlwaysOpenKeepsTheSizeOfItsAgent(t *testing.T) {
	f := alwaysOpen(t, wide, 24, onePane)
	id := f.paneIDs()[0]
	f.turn(false)
	f.want(insets(id, 0, 0))
	f.turn(true)
	f.want(insets(id, 0, 3))
	f.typeText(strings.Repeat("word ", 40))
	f.wantRows("grown", 3)
	f.press("ctrl+e", "ctrl+e")
	f.want()

	// An older server is not told, and nothing else is different.
	old := alwaysOpen(t, wide, 24, onePane, "pane.inset-rows")
	old.turn(false)
	old.turn(true)
	old.want()
	old.wantLine("an older server", "")
}

func TestAlwaysOpenWithoutRoom(t *testing.T) {
	f := alwaysOpen(t, 60, 20, panes)
	tall := f.client.Focused()
	f.wantLine("with room", "")
	f.server.Requests()
	f.send(tea.WindowSizeMsg{Width: 60, Height: 9})
	f.settle()
	f.server.Requests()
	small := f.client.Focused()
	if f.model.prompt() != nil {
		t.Fatalf("a line in a small terminal\n%s", f.screen())
	}
	f.press("x")
	f.wantAgents("without a line", "x")
	f.press("ctrl+e")
	if w := f.model.prompt(); w == nil || !f.placed().covers {
		t.Errorf("nothing opens\n%s", f.screen())
	}
	f.press("ctrl+e")
	if f.model.prompt() != nil {
		t.Error("it does not close")
	}
	f.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	f.settle()
	f.wantLine("with room again", "")
	if small != tall {
		t.Error("the focus moved")
	}
}

func TestAlwaysOpenInTheNarrowView(t *testing.T) {
	f := startSide(t, 50, 30, &Sidebar{}, spacesNamed("api"))
	f.model.side.Prompts.Always = func() bool { return true }
	f.describe(f.client.Focused())
	f.settle()
	f.wantRows("narrow", 1)
	f.snapshot("prompt_always_narrow")
	f.typeText("x")
	f.clickButton(promptMove + config.PromptLarge)
	if p := f.placed(); !p.covers {
		t.Errorf("large is at %+v", p.box)
	}
	f.press("ctrl+e")
	f.wantRows("and back", 1)
}

// An empty line is no work that could be lost.
func TestAlwaysOpenEmptyLinesAreNoWork(t *testing.T) {
	f := alwaysOpen(t, wide, 24, spacesNamed("api", "web"))
	prompts := f.model.side.Prompts
	prompts.Dir = t.TempDir()
	f.goToSpace("api")
	f.press("x", "backspace") // it had a text
	if f.model.changedPrompts() || f.model.promptNote(f.client.Focused()) != nil || strings.Contains(f.screen(), "✎") {
		t.Errorf("an empty line counts\n%s", f.screen())
	}
	f.typeText("kept")
	f.goToSpace("web")
	if !strings.Contains(f.screen(), "✎ api") {
		t.Errorf("a text does not count\n%s", f.screen())
	}
	f.model.detach()
	f.send(wakeMsg{})
	if !f.model.done || len(prompts.Kept) != 1 {
		t.Fatalf("ended %t, kept %q", f.model.done, prompts.Kept)
	}
	if text, err := os.ReadFile(prompts.Kept[0]); err != nil || string(text) != "kept" {
		t.Errorf("%q, %v", text, err)
	}
}

// The panes of all machines have the same IDs.
func TestAlwaysOpenOnTwoMachines(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.model.side.Prompts.Always = func() bool { return true }
		for _, s := range f.servers {
			s.Describe(api.Pane{ID: f.model.client.Focused(), Status: api.StatusRunning, Agent: promptAgent})
			s.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) { return api.PromptOpened{State: "s"}, "" })
			s.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { return nil, "" })
		}
		f.settle()
		id := f.model.client.Focused()
		f.wants("", insets(id, 0, 3))
		f.send(keys("h")...)
		f.goTo("one")
		if w := f.model.prompt(); w == nil || !w.empty() {
			t.Fatal("no line of its own, or the text came along")
		}
		f.settle()
		f.quiet()
		f.send(keys("t", "ctrl+enter")...)
		f.wants("one", opened(id), sent(id, "s", "t"))
		f.goTo("")
		if text, _ := f.model.prompt().editor.Snapshot(); text != "h" {
			t.Errorf("the text here is %q", text)
		}
	})
}

func TestAlwaysOpenSetting(t *testing.T) {
	f, path := startSettings(t, wide, 24, "format: 1\n")
	f.model.side.Prompts.Always = func() bool { return config.ReadFile(path).Config.PromptAlwaysOpen }
	id := f.client.Focused()
	f.describe(id)
	f.settle()
	f.server.Requests()
	f.press("ctrl+b", "s")
	f.section("Prompt editor")
	f.snapshot("settings_prompt")
	toggle := fmt.Sprintf("setting:%d", len(settingsItemsOf(f, "Prompt editor"))-1)
	f.on(toggle)
	f.want("config.reload", insets(id, 0, 3))
	f.wantFile(path, "format: 1\nprompt_always_open: true\n")
	if len(f.model.prompts) != 1 {
		t.Error("no line")
	}
	f.on(toggle)
	f.want("config.reload", insets(id, 0, 0))
	if len(f.model.prompts) != 0 {
		t.Error("the line stays")
	}
}

func settingsItemsOf(f *fixture, name string) []settingsItem {
	i := slices.IndexFunc(settingsSections, func(s settingsSection) bool { return s.name == name })
	return settingsSections[i].items(f.model, f.page())
}

// An image goes to the agent, a text to the line.
func TestAlwaysOpenPastesImagesInTheAgent(t *testing.T) {
	f := startAway(t, "ctrl+v")
	f.model.side.Prompts.Always = func() bool { return true }
	f.describe(f.client.Focused())
	f.settle()
	f.server.Requests()
	f.holds(somePNG, nil)
	f.send(tea.KeyPressMsg(ctrlV), tea.KeyReleaseMsg(ctrlV))
	f.wantInShort("an image", "pane.paste_image "+somePNG)
	f.send(tea.PasteMsg{})
	f.wantInShort("an empty paste", "pane.paste_image "+somePNG)
	f.holds("", clipboard.ErrNoImage)
	f.model.texts.read = func() string { return "text" }
	f.send(tea.KeyPressMsg(ctrlV), tea.KeyReleaseMsg(ctrlV))
	f.settle()
	f.wantInShort("a text", "")
	if got := f.promptText(); got != "text" {
		t.Errorf("the line holds %q", got)
	}
}
