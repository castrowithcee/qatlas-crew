package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// lined is an agent with output whose prompt opens with the factory layout, its text being text.
func lined(t *testing.T, text string) (*fixture, state.ID) {
	t.Helper()
	f, id := writing(t, wide, 24, 0, onePane)
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return api.PromptOpened{Text: text, State: "s"}, ""
	})
	f.server.Answer(api.MethodPromptWrite, func(json.RawMessage) (any, string) { return api.PromptWritten{}, "" })
	f.server.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { return nil, "" })
	f.opensAs("") // the factory layout
	f.press("ctrl+e")
	f.server.Requests()
	return f, id
}

func (f *fixture) wantRows(what string, rows int) {
	f.t.Helper()
	p := f.placed()
	if p.as != config.PromptLine || p.box.Height != rows+2 || p.box.Y+p.box.Height != p.room.Y+p.room.Height {
		f.t.Errorf("%s: %q at %+v in %+v, want %d rows at the bottom", what, p.as, p.box, p.room, rows)
	}
}

func wrotePrompt(id state.ID, text string) string {
	req, _ := json.Marshal(api.PromptWrite{Pane: id, State: "s", Text: text})
	return "prompt.write " + string(req)
}

func TestPromptLineGrowsAndScrolls(t *testing.T) {
	f, id := lined(t, "")
	f.wantRows("empty", 1)
	if !strings.Contains(f.screen(), "Write to claude") {
		t.Errorf("no hint\n%s", f.screen())
	}
	f.snapshot("prompt_line_1")
	before := f.client.Screen(id)
	f.typeText(strings.Repeat("word ", 30))
	f.wantRows("wrapped", 3)
	f.snapshot("prompt_line_3")
	for range 30 * len("word ") {
		f.press("backspace")
	}
	f.wantRows("deleted", 1)
	for i := 1; i <= 9; i++ {
		if i > 1 {
			f.press("enter")
		}
		f.typeText(fmt.Sprintf("line %d", i))
		f.wantRows(fmt.Sprintf("%d lines", i), min(i, 8))
	}
	if screen := f.screen(); strings.Contains(screen, "line 1") || !strings.Contains(screen, "line 9") {
		t.Errorf("it does not scroll\n%s", screen)
	}
	f.snapshot("prompt_line_8")
	if at := f.tile(id); at.skip == 0 {
		t.Error("the last output does not show above the line")
	}
	f.want() // no size for the program, nothing written
	if after := f.client.Screen(id); after.Rows != before.Rows || after.Cols != before.Cols {
		t.Errorf("the screen of the program changed to %dx%d", after.Cols, after.Rows)
	}
}

func TestPromptLineKeys(t *testing.T) {
	f, id := lined(t, "one")
	f.press("enter")
	f.typeText("two")
	f.press("left", "enter")
	if got := f.promptText(); got != "one\ntw\no" {
		t.Fatalf("enter: %q", got)
	}
	f.want()
	f.press("ctrl+enter")
	f.want(sent(id, "s", "one\ntw\no"))
	if f.model.prompt() != nil {
		t.Error("the line stays after sending")
	}

	f, id = lined(t, "one")
	f.press("ctrl+s")
	f.want(wrotePrompt(id, "one"))

	f, id = lined(t, "- one")
	f.press("enter")
	if got := f.promptText(); got != "- one\n- " {
		t.Errorf("enter in a list: %q", got)
	}
	f.clickButton(promptSend)
	f.settle()
	f.want(sent(id, "s", "- one\n- "))
}

func TestPromptLineNeverSendsPastedText(t *testing.T) {
	f, _ := lined(t, "")
	for _, piece := range []string{"one\ntwo\n", "three\r\n", "four\r", "\n"} {
		f.send(tea.PasteMsg{Content: piece})
		f.settle()
	}
	f.want()
	if got := f.promptText(); !strings.HasPrefix(got, "one\ntwo\nthree\n") || f.model.prompt() == nil {
		t.Errorf("the text is %q", got)
	}
}

// Drawing the line does not split what is typed into steps of one character.
func TestPromptLineUndoesWords(t *testing.T) {
	for _, always := range []bool{false, true} {
		f, _ := lined(t, "")
		if always {
			f.press("esc")
			f.model.side.Prompts.Always = func() bool { return true }
			f.model.relayout()
			f.settle()
		}
		for _, r := range "one two" {
			f.typeText(string(r))
			f.screen()
		}
		f.press("ctrl+z")
		if got := strings.TrimSpace(f.promptText()); got != "one" {
			t.Errorf("always %t: undo left %q", always, got)
		}
	}
}

func TestPromptLineSearchKeepsEnter(t *testing.T) {
	f, _ := lined(t, "one one")
	f.press("ctrl+f")
	f.typeText("one")
	f.press("enter")
	f.want()
	if f.model.prompt() == nil {
		t.Error("enter of the search sent the text")
	}
}

func TestPromptLineAndTheOtherLayouts(t *testing.T) {
	f, id := lined(t, "one\ntwo")
	f.press("left")
	keeps := func(what string) {
		t.Helper()
		if line, column := f.model.prompt().editor.Position(); line != 2 || column != 3 || f.promptText() != "one\ntwo" {
			t.Errorf("%s: %q, cursor at %d,%d", what, f.promptText(), line, column)
		}
	}
	choose := func(label string) {
		t.Helper()
		f.clickButton(promptLayoutList)
		menu, ok := f.model.pop.(*contextMenu)
		if !ok {
			t.Fatalf("no menu\n%s", f.screen())
		}
		i := slices.IndexFunc(menu.entries, func(e entry) bool { return e.label == label })
		if i < 0 {
			t.Fatalf("no %q in the menu", label)
		}
		menu.choose(f.model, i)
		f.settle()
	}
	for _, as := range []string{config.PromptBelow, config.PromptBeside, config.PromptFree, config.PromptLarge} {
		choose(strings.ToUpper(as[:1]) + as[1:])
		if f.placed().as != as {
			t.Fatalf("it is %q, want %q", f.placed().as, as)
		}
		keeps(as)
		f.press("enter")
		if got := f.promptText(); got != "one\ntw\no" {
			t.Errorf("%s: enter: %q", as, got)
		}
		f.press("ctrl+z")
		f.moveWindow(config.PromptLine)
		f.wantRows("back from "+as, 2)
		keeps("back from " + as)
	}
	if got := f.requests(); slices.ContainsFunc(got, func(r string) bool { return !strings.HasPrefix(r, "pane.inset ") }) {
		t.Errorf("requests %q", got)
	}
	f.clickButton(promptSend)
	f.settle()
	f.want(sent(id, "s", "one\ntwo"))
}

func TestPromptLineCloses(t *testing.T) {
	f, _ := lined(t, "one")
	f.clickButton(promptCancel)
	if f.model.prompt() != nil {
		t.Error("close left the line")
	}
}

func TestPromptLineInTheNarrowView(t *testing.T) {
	f := startSide(t, 50, 30, &Sidebar{}, spacesNamed("api"))
	f.describe(f.client.Focused())
	f.settle()
	f.press("ctrl+e")
	f.wantRows("narrow", 2)
	if p := f.placed(); p.box.Width != 50 || p.box.Y+p.box.Height != 28 {
		t.Errorf("not above the button: %+v", p.box)
	}
	f.snapshot("prompt_line_narrow")
	f.clickButton(promptMove + config.PromptLarge)
	if p := f.placed(); p.box != (Rect{0, 0, 50, 28}) {
		t.Errorf("large is at %+v", p.box)
	}
	f.moveWindow(config.PromptLine)
	f.wantRows("and back", 2)
}

func TestPromptLayoutSettingAndDefault(t *testing.T) {
	for text, want := range map[string]string{
		"format: 1\n": config.PromptLine, "format: 1\nprompt_layout: below\n": config.PromptBelow,
		"format: 1\nprompt_layout: large\n": config.PromptLarge,
	} {
		if cfg, probs := config.Parse("config.yaml", []byte(text)); len(probs) != 0 || cfg.PromptLayout != want {
			t.Errorf("%q: %q %v, want %q", text, cfg.PromptLayout, probs, want)
		}
	}
}
