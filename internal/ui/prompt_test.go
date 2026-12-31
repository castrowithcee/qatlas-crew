package ui

import (
	"encoding/json"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The agent of most tests here.
const promptAgent = "claude"

const promptText = "# Plan\n\nFix the **login** of `app`.\nGrüße 👋\n"

// opensAs is the prompt_layout setting of the user, "" for none.
func (f *fixture) opensAs(as string) {
	f.model.side.Prompts.Layout = nil
	if as != "" {
		f.model.side.Prompts.Layout = func() string { return as }
	}
}

// claude gives the first pane an agent and answers the requests about its prompt.
func claude(t *testing.T, width, height int) (*fixture, state.ID) {
	t.Helper()
	f := start(t, width, height, nil)
	f.opensAs(config.PromptBelow)
	id := f.paneIDs()[0]
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: promptAgent})
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return api.PromptOpened{Text: promptText, State: "s"}, ""
	})
	f.server.Answer(api.MethodPromptWrite, func(json.RawMessage) (any, string) { return api.PromptWritten{}, "" })
	f.server.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { return nil, "" })
	f.settle()
	f.server.Requests()
	return f, id
}

func (f *fixture) promptText() string {
	f.t.Helper()
	if f.model.prompt() == nil || f.model.prompt().editor == nil {
		f.t.Fatal("no prompt window")
	}
	text, _ := f.model.prompt().editor.Snapshot()
	return text
}

// screen is what shows, without styles.
func (f *fixture) screen() string {
	f.settle()
	c := newCanvas(f.model.width, f.model.height, f.model.method)
	f.model.draw(c)
	var out strings.Builder
	for _, line := range c.Lines {
		for _, cell := range line {
			out.WriteString(cell.Content)
		}
		out.WriteByte('\n')
	}
	return out.String()
}

// placed is where the window with the keyboard is.
func (f *fixture) placed() promptPlace {
	f.t.Helper()
	p, ok := f.model.placeOf(f.model.prompt())
	if !ok {
		f.t.Fatal("no prompt window")
	}
	return p
}

func (f *fixture) promptClick(g Gesture) { f.model.promptClick(f.placed(), g) }

func opened(id state.ID) string { return `prompt.open {"pane":"` + string(id) + `"}` }

func TestPromptKeyGoesToOtherPrograms(t *testing.T) {
	f := start(t, wide, 24, nil)
	f.send(keys("ctrl+e")...)
	got := f.requests()
	if len(got) != 1 || !strings.HasPrefix(got[0], "pane.key ") || f.model.prompt() != nil {
		t.Fatalf("requests %q", got)
	}
}

func TestPromptReadAndWrite(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.send(keys("ctrl+e")...)
	if f.model.prompt() == nil || f.model.prompt().editor != nil {
		t.Fatal("not reading")
	}
	f.settle()
	f.want(opened(id))
	if f.promptText() != promptText {
		t.Fatalf("text %q", f.promptText())
	}
	f.snapshot("prompt")

	f.press("enter") // a new line, nothing is written
	f.typeText("x")
	f.send(tea.PasteMsg{Content: "pasted"})
	f.want()
	text := f.promptText()
	f.press("ctrl+e")
	req, _ := json.Marshal(api.PromptWrite{Pane: id, State: "s", Text: text})
	f.want("prompt.write " + string(req))
	if f.model.prompt() != nil {
		t.Error("window still open")
	}
}

func TestPromptGoesOnWithLists(t *testing.T) {
	f, _ := claude(t, wide, 24)
	f.press("ctrl+e")
	want := func(what, text string) {
		t.Helper()
		if got := f.promptText(); got != text {
			t.Errorf("%s: %q, want %q", what, got, text)
		}
	}
	write := func(text string) {
		f.press("ctrl+a", "delete")
		f.typeText(text)
	}
	write("- one")
	f.press("enter")
	f.typeText("two")
	want("enter in a list", "- one\n- two")
	f.press("tab")
	want("tab", "- one\n\t- two")
	f.press("shift+tab")
	want("shift+tab", "- one\n- two")
	f.press("enter", "enter")
	want("enter on an empty item", "- one\n- two\n")

	write("1. one")
	f.press("enter")
	f.typeText("two")
	f.press("enter")
	f.typeText("three")
	want("enter in a numbered list", "1. one\n2. two\n3. three")
	f.press("up", "tab")
	want("tab in a numbered list", "1. one\n\t1. two\n2. three")
}

func TestPromptUnchanged(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.server.Answer(api.MethodPromptWrite, func(json.RawMessage) (any, string) {
		return api.PromptWritten{Unchanged: true}, ""
	})
	f.press("ctrl+e")
	f.press("ctrl+e")
	if got := f.requests(); len(got) != 2 || got[0] != opened(id) || f.model.prompt() != nil {
		t.Errorf("requests %q", got)
	}
}

func TestPromptNoAgentPassesTheKey(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.server.Refuse(api.MethodPromptOpen, api.CodeNoAgent)
	f.press("ctrl+e")
	got := f.requests()
	if len(got) != 2 || got[0] != opened(id) || !strings.HasPrefix(got[1], "pane.key ") {
		t.Fatalf("requests %q", got)
	}
	if f.model.prompt() != nil || f.model.pop != nil {
		t.Error("something is open")
	}
}

func TestPromptRefused(t *testing.T) {
	f, _ := claude(t, wide, 24)
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return "the field holds a collapsed block", api.CodePromptRefused
	})
	f.press("ctrl+e")
	if f.model.prompt() != nil || !strings.Contains(f.screen(), "Not possible: the field holds a collapsed block") {
		t.Errorf("screen\n%s", f.screen())
	}
}

func TestPromptWriteFails(t *testing.T) {
	f, _ := claude(t, 50, 30)
	const file = "/home/someone/.qatlas/crew/state/sessions/default/prompts/2026-01-02-030405-123456789.v1.md"
	f.server.Answer(api.MethodPromptWrite, func(json.RawMessage) (any, string) {
		return "the field has changed. Your text is kept in " + file, api.CodePromptRefused
	})
	f.press("ctrl+e")
	f.typeText("x")
	f.press("ctrl+e")
	if f.model.prompt() == nil || !f.model.prompt().modified() {
		t.Fatal("window or text lost")
	}
	joined := strings.Join(strings.Fields(strings.ReplaceAll(f.screen(), "│", "")), "")
	if !strings.Contains(joined, file) {
		t.Errorf("the path is cut\n%s", f.screen())
	}
	f.snapshot("prompt_failed_narrow")
}

func TestPromptUnsure(t *testing.T) {
	f, _ := claude(t, wide, 24)
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return api.PromptOpened{Text: "a b", State: "s", Unsure: 2}, ""
	})
	f.press("ctrl+e")
	if !strings.Contains(f.screen(), "read as a space in 2 place(s)") {
		t.Errorf("screen\n%s", f.screen())
	}
}

func TestPromptCancel(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.press("ctrl+e")
	f.press("esc")
	if f.model.prompt() != nil || f.model.pop != nil {
		t.Fatal("unchanged text asks")
	}
	f.press("ctrl+e")
	f.typeText("x")
	f.press("esc")
	if f.title() != "Discard changes?" {
		t.Fatalf("dialog %q", f.title())
	}
	f.press("enter") // keeps editing
	if f.model.prompt() == nil || f.model.pop != nil {
		t.Fatal("closed")
	}
	f.press("esc")
	f.on("choice:1")
	if f.model.prompt() != nil {
		t.Error("still open")
	}
	f.want(opened(id), opened(id))
}

func TestPromptPaneGone(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.server.Change(func(s *state.Session) { s.NewSpace("other", "") })
	f.model.side.Prompts.Dir = t.TempDir()
	f.press("ctrl+e")
	f.typeText("x")
	text := f.promptText()
	f.server.Change(func(s *state.Session) { _ = s.ClosePane(id) })
	f.settle()
	kept := f.model.side.Prompts.Kept
	if f.title() != "Pane closed" || len(f.model.prompts) != 0 || len(kept) != 1 || !strings.Contains(f.lines(), "is kept in") {
		t.Fatalf("kept %q\n%s", kept, f.screen())
	}
	if got, err := os.ReadFile(kept[0]); err != nil || string(got) != text {
		t.Errorf("%q, %v", got, err)
	}
	f.on("choice:1")
	f.settle()
	if !slices.Contains(f.local, text) || f.model.pop != nil {
		t.Errorf("copied %q", f.local)
	}
}

func TestPromptKeptWhenTheConnectionBreaks(t *testing.T) {
	f, _ := claude(t, wide, 24)
	prompts := f.model.side.Prompts
	prompts.Dir = t.TempDir() + "/prompts"
	f.press("ctrl+e")
	f.typeText("x")
	text := f.promptText()
	f.server.Close()
	testutil.WaitFor(t, deadline, "the end", func() bool {
		f.send(wakeMsg{})
		return f.model.done
	})
	if len(prompts.Kept) != 1 || prompts.Lost != nil {
		t.Fatalf("kept %q, lost %v", prompts.Kept, prompts.Lost)
	}
	got, err := os.ReadFile(prompts.Kept[0])
	if err != nil || string(got) != text {
		t.Fatalf("%q, %v", got, err)
	}
	if info, err := os.Stat(prompts.Kept[0]); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, %v", info.Mode(), err)
	}
}

func TestPromptCancelWhileReading(t *testing.T) {
	f, _ := claude(t, wide, 24)
	f.send(keys("ctrl+e")...)
	f.send(keys("esc")...)
	if f.model.prompt() == nil {
		t.Fatal("the window went away while the pane still takes no input")
	}
	f.settle()
	if f.model.prompt() != nil {
		t.Fatal("still open")
	}
}

func TestPromptMenus(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.rightClick("pane:" + string(id))
	if got := f.entries(); len(got) == 0 || got[0] != "Edit prompt" {
		t.Fatalf("menu %q", got)
	}
	f.choose("Edit prompt")
	f.settle()
	if f.promptText() != promptText {
		t.Fatal("not open")
	}
	f.press("esc")
	f.model.globalMenu(0, 0)
	f.wantEntries("Edit prompt", "Settings", "Actions", "Keys", "Go to", "Snippets", "Reload config", "Take the tour", "Doctor", "Leftover processes", "Detach")
	f.press("esc")

	for agent, entries := range map[string][]string{
		"":       {"Settings", "Actions", "Keys", "Go to", "Snippets", "Reload config", "Take the tour", "Doctor", "Leftover processes", "Detach"},
		"codex":  {"Edit prompt", "Settings", "Actions", "Keys", "Go to", "Snippets", "Reload config", "Take the tour", "Doctor", "Leftover processes", "Detach"},
		"gemini": {"Edit prompt", "Settings", "Actions", "Keys", "Go to", "Snippets", "Reload config", "Take the tour", "Doctor", "Leftover processes", "Detach"},
	} {
		f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: agent})
		f.settle()
		f.model.globalMenu(0, 0)
		f.wantEntries(entries...)
		f.press("esc")
	}
}

func TestPromptKeySetting(t *testing.T) {
	f, id := claude(t, wide, 24)
	key := "alt+p"
	f.model.side.Prompts = &Prompts{Key: func() string { return key }}
	f.send(tea.KeyPressMsg{Code: 'p', Mod: tea.ModAlt})
	f.settle()
	f.want(opened(id))
	f.press("esc")
	key = ""
	f.press("ctrl+e")
	if got := f.requests(); len(got) != 1 || !strings.HasPrefix(got[0], "pane.key ") {
		t.Errorf("requests %q", got)
	}
}

func TestPromptBusyPaneStaysQuiet(t *testing.T) {
	f := start(t, wide, 24, nil)
	f.server.Refuse(api.MethodPaneKey, api.CodePaneBusy)
	f.typeText("a")
	f.settle()
	if f.bells != 0 {
		t.Error("the bell rang")
	}
}

func TestPromptFailsAfterThePaneHasClosed(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.server.Change(func(s *state.Session) { s.NewSpace("other", "") })
	f.server.Answer(api.MethodPromptWrite, func(json.RawMessage) (any, string) {
		return "gone. Your text is kept in /tmp/x.v1.md", api.CodeNotFound
	})
	f.press("ctrl+e")
	f.typeText("x")
	f.send(keys("ctrl+e")...)
	f.server.Change(func(s *state.Session) { _ = s.ClosePane(id) })
	f.settle()
	f.settle()
	if f.title() != "Pane closed" || !strings.Contains(f.lines(), "/tmp/x.v1.md") {
		t.Fatalf("screen\n%s", f.screen())
	}
}

func TestPromptOfAnUnreadableField(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: "gemini"})
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return api.PromptOpened{Insert: true}, ""
	})
	f.server.Answer(api.MethodPromptInsert, func(json.RawMessage) (any, string) {
		return "a line break would send it. Copy the text instead", api.CodePromptRefused
	})
	f.press("ctrl+e")
	if f.promptText() != "" {
		t.Fatalf("text %q", f.promptText())
	}
	f.typeText("one")
	f.press("enter")
	f.typeText("two")
	f.snapshot("prompt_insert")
	f.server.Requests()
	f.press("ctrl+e")
	req, _ := json.Marshal(api.PromptInsert{Pane: id, Text: "one\ntwo"})
	f.want("prompt.insert " + string(req))
	if f.promptText() != "one\ntwo" || !strings.Contains(f.screen(), "Not pasted: a line break") {
		t.Fatalf("screen\n%s", f.screen())
	}
	if !strings.Contains(f.screen(), "Copy all") {
		t.Fatal("no way to copy")
	}
	f.promptClick(promptTarget(f, promptCopy))
	if f.model.clip != "one\ntwo" {
		t.Errorf("copied %q", f.model.clip)
	}
}

// promptTarget is a click on a button of the prompt window.
func promptTarget(f *fixture, id string) Gesture {
	f.t.Helper()
	targets := f.model.promptPage(f.placed()).targets
	for y := range f.model.height {
		for x := range f.model.width {
			mouse := tui.NewMouseMap(targets, true, nil)
			at := Gesture{Button: Left, X: x, Y: y}
			if got, ok := look.Clicked(mouse.Handle(tea.MouseClickMsg(mouseAt(at, x, y)))); ok && got == id {
				return at
			}
		}
	}
	f.t.Fatalf("no button %q", id)
	return Gesture{}
}

func TestPromptSaysWhatToDoAboutABlock(t *testing.T) {
	f, _ := claude(t, wide, 24)
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return api.PromptFolded, api.CodePromptRefused
	})
	f.press("ctrl+e")
	if s := f.screen(); strings.Contains(s, "Not possible") || !strings.Contains(s, "A folded text or an image") {
		t.Fatalf("screen\n%s", s)
	}
}

func TestPromptOfferedAfterAFailedRead(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return "the prompt holds a folded text", api.CodePromptRefused
	})
	f.server.Answer(api.MethodPromptInsert, func(json.RawMessage) (any, string) { return nil, "" })
	f.press("ctrl+e")
	f.press("enter")
	if f.promptText() != "" || !f.model.prompt().insert {
		t.Fatalf("screen\n%s", f.screen())
	}
	f.typeText("x")
	f.server.Requests()
	f.press("ctrl+e")
	req, _ := json.Marshal(api.PromptInsert{Pane: id, Text: "x"})
	f.want("prompt.insert " + string(req))
	if f.model.prompt() != nil {
		t.Error("window still open")
	}
}

// The key of the factory settings opens the prompt of an agent and goes to every other program.
func TestDefaultPromptKey(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.readKeys(factoryBindings)
	f.press("ctrl+g")
	f.want(opened(id))
	f.press("esc")
	f.server.Requests()
	typed := func(what string) {
		t.Helper()
		f.send(keys("ctrl+g")...)
		if got := f.requests(); len(got) != 1 || !strings.HasPrefix(got[0], "pane.key ") || f.model.prompt() != nil {
			t.Errorf("%s: requests %q", what, got)
		}
	}
	f.readKeys("format: 1\nprompt_key: \"\"\n")
	typed("switched off")
	f.readKeys(factoryBindings)
	for _, program := range []string{"", "vim"} {
		f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Title: program})
		f.settle()
		typed("in " + program)
	}
}

// The button is in the status line, or in the tab row without one.
func TestPromptButton(t *testing.T) {
	for _, line := range []bool{true, false} {
		f, id := claude(t, wide, 24)
		f.model.side.StatusLine = func() bool { return line }
		f.model.relayout()
		f.settle()
		f.server.Requests()
		f.mustHave(!line, "prompt")
		f.mustHave(line, "status:prompt")
		f.on(map[bool]string{true: "status:prompt", false: "prompt"}[line])
		f.settle()
		f.want(opened(id))
		if f.promptText() != promptText {
			t.Fatal("not open")
		}
	}
}

func TestPromptInTheSwitcher(t *testing.T) {
	f, _ := claude(t, 50, 40)
	if !slices.ContainsFunc(f.model.menuItems(), func(it switchItem) bool { return it.id == "prompt" }) {
		t.Error("the switcher has no line for the prompt")
	}
}
