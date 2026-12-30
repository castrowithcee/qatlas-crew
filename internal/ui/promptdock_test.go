package ui

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// inSidebar gives every pane an agent, whose field holds its ID, and has prompts open as a view of the second sidebar.
func inSidebar(t *testing.T, width, height int, setup func(*state.Session)) *fixture {
	t.Helper()
	f := agents(t, width, height, setup)
	f.serveSidebar()
	return f
}

func (f *fixture) serveSidebar() {
	f.offer(&testArea{title: "Overview"}, &testArea{title: "Files"}, &testArea{title: "Git"})
	f.opensAs(config.PromptSidebar)
	f.server.Answer(api.MethodPromptOpen, func(raw json.RawMessage) (any, string) {
		var p api.PromptOpen
		_ = json.Unmarshal(raw, &p)
		return api.PromptOpened{Text: "of " + string(p.Pane), State: "s"}, ""
	})
	f.server.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { return nil, "" })
	f.settle()
	f.server.Requests()
}

// isView checks that the prompt is a view in front and whether it has the keyboard.
func (f *fixture) isView(what string, keys bool) {
	f.t.Helper()
	f.settle()
	if !f.model.viewShows(kindPrompt) || (f.model.viewWithKeys() == kindPrompt) != keys || (f.model.prompt() != nil) != keys {
		f.t.Errorf("%s: the view shows: %t, %q has the keyboard, want it: %t\n%s", what, f.model.viewShows(kindPrompt),
			f.model.viewWithKeys(), keys, f.screen())
	}
}

// shownText is the text in the view, "" without a window.
func (f *fixture) shownText() string {
	f.t.Helper()
	f.settle()
	for _, p := range f.model.promptPlaces() {
		if p.as == config.PromptSidebar && p.w.editor != nil {
			text, _ := p.w.editor.Snapshot()
			return text
		}
	}
	return ""
}

func (f *fixture) goTo(id state.ID) {
	f.t.Helper()
	f.model.goToPane(id)
	f.settle()
	if f.client.Focused() != id {
		f.t.Fatalf("%s has the focus", f.client.Focused())
	}
}

// promptsPut are the requests that put text into an agent, as "method pane text".
func (f *fixture) promptsPut() (out []string) {
	f.t.Helper()
	for _, r := range f.requests() {
		method, raw, _ := strings.Cut(r, " ")
		var p struct{ Pane, Text string }
		if strings.HasPrefix(method, "prompt.") && method != api.MethodPromptOpen && json.Unmarshal([]byte(raw), &p) == nil {
			out = append(out, method+" "+p.Pane+" "+p.Text)
		}
	}
	return out
}

func (f *fixture) agentsGot(what string, want ...string) {
	f.t.Helper()
	if got := f.promptsPut(); !slices.Equal(got, want) {
		f.t.Errorf("%s: sent %q, want %q", what, got, want)
	}
}

var ctrlEnter = tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModCtrl}

func TestPromptAsAViewOfTheSidebar(t *testing.T) {
	f := inSidebar(t, 160, 30, onePane)
	id := f.paneIDs()[0]
	f.press("ctrl+e")
	// The text depends on where it wraps, so its pane becomes narrower only then.
	f.want(opened(id), resize(89, 27))
	f.isView("opened", true)
	f.mustHave(true, "view:prompt", "viewclose:prompt", "area:overview", "area:files", "area:git")
	f.mustHave(false, "viewsize:prompt", "area:prompt")
	if f.tile(id).prompt != nil || f.tile(id).inner.Height != 27 {
		t.Error("the terminal has less room")
	}

	f.typeText("!")
	f.press("enter")
	f.typeText("more")
	f.want()
	f.press("ctrl+s")
	f.want(rewritten(id, "of "+string(id)+"!\nmore"))
	f.isView("applied", false) // it stays, and the agent has the keyboard
	f.typeText("x")
	f.want(typed(id, "x"))

	f.press("ctrl+e")
	f.isView("opened again", true)
	f.server.Requests()
	f.send(ctrlEnter)
	f.agentsGot("ctrl+enter", "prompt.send "+string(id)+" of "+string(id))
	f.isView("sent", false)

	// A click into the view opens it too.
	at := f.docked("areabody:prompt")
	f.tap(at.X+2, at.Y+4)
	f.isView("a click", true)
	f.typeText("y")
	if got := f.shownText(); got != "of "+string(id)+"y" {
		t.Errorf("text %q", got)
	}
}

func TestTheViewFollowsTheAgent(t *testing.T) {
	f := inSidebar(t, 200, 30, spacesNamed("api", "web"))
	first := f.goToSpace("api")
	f.press("ctrl+e")
	f.typeText(" one")
	second := f.goToSpace("web")
	f.isView("another agent", false)
	if got := f.shownText(); got != "" || !strings.Contains(f.screen(), "to edit its prompt") {
		t.Errorf("the view shows %q\n%s", got, f.screen())
	}
	f.server.Requests()
	f.typeText("x")
	f.want(typed(second, "x"))
	f.press("ctrl+e")
	f.typeText(" two")

	for range 2 {
		f.goToSpace("api")
		f.isView("back at the first", false) // the terminal keeps the keyboard
		if got := f.shownText(); got != "of "+string(first)+" one" {
			t.Errorf("the first text is %q", got)
		}
		f.server.Requests()
		f.typeText("x")
		f.want(typed(first, "x"))
		f.goToSpace("web")
		if got := f.shownText(); got != "of "+string(second)+" two" {
			t.Errorf("the second text is %q", got)
		}
	}
	f.server.Requests()
	f.clickInView(promptSend)
	f.agentsGot("the button", "prompt.send "+string(second)+" of "+string(second)+" two")
	f.goToSpace("api")
	f.press("ctrl+e")
	f.server.Requests()
	f.send(ctrlEnter)
	f.agentsGot("the key", "prompt.send "+string(first)+" of "+string(first)+" one")
	if len(f.model.prompts) != 0 {
		t.Errorf("%d windows are left", len(f.model.prompts))
	}
}

// clickInView clicks a button of the view, which need not have the keyboard.
func (f *fixture) clickInView(id string) {
	f.t.Helper()
	f.settle()
	for _, p := range f.model.promptPlaces() {
		for _, target := range f.model.promptPage(p).targets {
			if r := Rect(target.Rect); strings.HasSuffix(target.Item, id) {
				f.tap(r.X+1, r.Y)
				f.settle()
				return
			}
		}
	}
	f.t.Fatalf("no button %q\n%s", id, f.screen())
}

// What the server answers late is about the agent that was asked, whatever shows by then.
func TestLateAnswersStayWithTheirAgent(t *testing.T) {
	f := inSidebar(t, 200, 30, spacesNamed("api", "web"))
	second := f.goToSpace("web")
	first := f.goToSpace("api")
	f.server.Requests()
	f.send(keys("ctrl+e")...) // no answer yet
	f.model.goToPane(second)
	f.settle()
	f.isView("read meanwhile", false)
	if got := f.shownText(); got != "" {
		t.Errorf("the second agent has %q", got)
	}
	f.goTo(first)
	if got := f.shownText(); got != "of "+string(first) {
		t.Errorf("the first agent has %q", got)
	}

	// A send under way, then another agent with a text of its own.
	f.press("ctrl+e")
	f.server.Requests()
	f.send(ctrlEnter)
	f.model.goToPane(second)
	f.agentsGot("sent before the change", "prompt.send "+string(first)+" of "+string(first))
	f.press("ctrl+e")
	f.typeText("!")
	f.isView("the second", true)

	// Why a text was not written stays with it, and a change under way does not hand the key to the other text.
	f.server.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { return "why", api.CodePromptRefused })
	f.server.Requests()
	f.model.goToPane(first)
	f.send(ctrlEnter)
	f.agentsGot("typed behind the change")
	f.goTo(second)
	f.press("ctrl+e")
	f.send(ctrlEnter)
	f.model.goToPane(first)
	f.settle()
	if f.model.promptOf(second).note != "Not sent: why" || strings.Contains(f.screen(), "Not sent") {
		t.Errorf("screen\n%s", f.screen())
	}
}

// A question about a text goes with it, else its answer would send what does not show.
func TestQuestionsOfTheViewGoWithTheirAgent(t *testing.T) {
	f := inSidebar(t, 200, 30, spacesNamed("api", "web"))
	second := f.goToSpace("web")
	first := f.goToSpace("api")
	f.press("ctrl+e")
	w := f.model.prompt()
	f.typeText("!")
	w.late = true // as one from before an update, whose field is read before the text is written
	f.model.askPaste(w, true, "really?")
	f.model.relayout()
	f.settle()
	if f.title() != "Edit prompt" {
		t.Fatalf("no question\n%s", f.screen())
	}
	f.server.Requests()
	f.client.Act(api.MethodPaneFocus, api.Target{ID: second}) // as a script does
	f.settle()
	if f.model.pop != nil {
		t.Errorf("the question is still there\n%s", f.screen())
	}
	f.agentsGot("nothing")

	f.goTo(first)
	f.press("ctrl+e")
	f.press("esc")
	if f.title() != "Discard changes?" {
		t.Fatalf("no question\n%s", f.screen())
	}
	f.client.Act(api.MethodPaneFocus, api.Target{ID: second})
	f.settle()
	if text, _ := w.editor.Snapshot(); f.model.pop != nil || text != "of "+string(first)+"!" {
		t.Errorf("text %q\n%s", text, f.screen())
	}
}

func TestClosingTheView(t *testing.T) {
	close := map[string]func(*fixture){
		"the sign": func(f *fixture) { f.on("viewclose:prompt") },
		"esc":      func(f *fixture) { f.press("esc") },
		"Cancel":   func(f *fixture) { f.clickButton(promptCancel) },
		"the menu": func(f *fixture) { f.rightClick("view:prompt"); f.choose("Close") },
		"the key":  func(f *fixture) { f.model.do("close_tab") },
	}
	for name, do := range close {
		t.Run(name, func(t *testing.T) {
			f := inSidebar(t, 160, 30, onePane)
			id := f.paneIDs()[0]
			f.press("ctrl+e")
			do(f)
			f.settle()
			f.isOpen()
			if len(f.model.prompts) != 0 || f.shownKind() != state.KindTerminal || f.model.pop != nil {
				t.Fatalf("not closed\n%s", f.screen())
			}

			f.on("area:files")
			f.model.toTerminal()
			f.settle()
			f.press("ctrl+e")
			f.typeText("!")
			do(f)
			f.settle()
			if f.title() != "Discard changes?" {
				t.Fatalf("it does not ask\n%s", f.screen())
			}
			f.press("enter")
			f.isView("kept", true)
			if got := f.shownText(); got != "of "+string(id)+"!" {
				t.Errorf("text %q", got)
			}
			do(f)
			f.settle()
			f.press("right", "enter")
			f.isOpen(state.KindFiles)
			f.server.Requests()
			f.typeText("x")
			f.want(typed(id, "x"))
		})
	}
}

// What was begun for others stays under their terminals, with the keyboard there.
func TestClosingTheViewKeepsTheOtherTexts(t *testing.T) {
	f := inSidebar(t, 200, 30, spacesNamed("api", "web"))
	first := f.goToSpace("api")
	f.press("ctrl+e")
	f.typeText("!")
	f.goToSpace("web")
	f.press("ctrl+e")
	f.on("viewclose:prompt")
	f.settle()
	f.isOpen()
	f.goToSpace("api")
	places := f.model.promptPlaces()
	if len(places) != 1 || places[0].as != config.PromptLine || !strings.Contains(f.screen(), "of "+string(first)+"!") {
		t.Fatalf("screen\n%s", f.screen())
	}
	f.server.Requests()
	f.typeText("x")
	f.want(typed(first, "x"))
}

func TestMovingTheView(t *testing.T) {
	f := inSidebar(t, 200, 40, onePane)
	f.describe(f.paneIDs()[0])
	f.on("area:files")
	f.model.toTerminal()
	f.settle()
	room := f.model.room
	f.press("ctrl+e")
	f.typeText("!")
	f.isView("opened", true)
	files, prompt := f.docked("areabody:files"), f.docked("areabody:prompt")
	if prompt.X != files.X || prompt.Y <= files.Y || prompt.Height <= promptRows-1 {
		t.Errorf("opened: files at %+v, the prompt at %+v", files, prompt)
	}
	if f.model.room != room {
		t.Error("the terminals have another size")
	}
	f.snapshot("prompt_sidebar_files")

	f.rightClick("view:prompt")
	if got := f.entries(); slices.Contains(got, "Full width") || !slices.Contains(got, "Below") || slices.Contains(got, "Sidebar") {
		t.Errorf("entries %q", got)
	}
	f.choose("Move left")
	f.settle()
	files, prompt = f.docked("areabody:files"), f.docked("areabody:prompt")
	if prompt.Y != files.Y || prompt.X >= files.X {
		t.Errorf("beside: files at %+v, the prompt at %+v", files, prompt)
	}
	f.isView("beside", true)
	if got := f.shownText(); got != "one\ntwo!" {
		t.Errorf("text %q", got)
	}
}

func TestDraggingTheView(t *testing.T) {
	f := inSidebar(t, 200, 40, onePane)
	f.on("area:files")
	f.press("esc", "ctrl+e")
	f.typeText("!")
	f.model.joinViews(kindPrompt)
	f.settle()
	f.isView("as tabs", true)
	f.on("view:files")
	f.settle()
	if f.shownText() != "" || f.model.prompt() != nil {
		t.Error("the text shows behind the files")
	}
	f.press("esc", "ctrl+e")
	f.isView("in front again", true)

	// Drag it out of the tabs and the whole sidebar wider.
	x, y := f.find("view:prompt")
	at := f.docked("areabody:prompt")
	f.drag(x, y, [2]int{at.X + at.Width/2, at.Y + at.Height/2}, [2]int{at.X + at.Width/2, at.Y + at.Height - 2})
	f.settle()
	if files, prompt := f.docked("areabody:files"), f.docked("areabody:prompt"); prompt.X != files.X || prompt.Y <= files.Y {
		t.Errorf("dragged: files at %+v, the prompt at %+v", files, prompt)
	}
	edge, wide := f.docked("dockedge"), f.docked("areabody:prompt").Width
	f.drag(edge.X, edge.Y+5, [2]int{edge.X - 10, edge.Y + 5})
	f.settle()
	if got := f.docked("areabody:prompt").Width; got != wide+10 {
		t.Errorf("%d columns, had %d", got, wide)
	}
	for _, side := range []DockSide{DockLeft, DockTop, DockBottom, DockRight} {
		f.model.putDock(side, kindPrompt)
		f.isView("at the "+string(side), true)
	}
	if got := f.shownText(); !strings.HasSuffix(got, "!") {
		t.Errorf("text %q", got)
	}
}

func TestLayoutsFromTheView(t *testing.T) {
	f := inSidebar(t, 200, 40, onePane)
	f.press("ctrl+e")
	f.typeText("!")
	for _, as := range []string{config.PromptBelow, config.PromptFree, config.PromptLarge, config.PromptLine} {
		f.moveWindow(as)
		if got := f.placed().as; got != as || f.model.side.Dock.holds(kindPrompt) || !strings.HasSuffix(f.promptText(), "!") {
			t.Fatalf("%s: %q\n%s", as, got, f.screen())
		}
		if as == config.PromptLine {
			f.clickButton(promptLayoutList)
			f.choose("Sidebar")
			f.settle()
		} else {
			f.moveWindow(config.PromptSidebar)
		}
		f.isView("back from "+as, true)
		if f.model.promptLayout() != config.PromptSidebar || !strings.HasSuffix(f.shownText(), "!") {
			t.Errorf("%s: %q, text %q", as, f.model.promptLayout(), f.shownText())
		}
	}
	// The other actions of the window.
	f.clickButton(promptUndo)
	if got := f.shownText(); strings.HasSuffix(got, "!") {
		t.Errorf("undo: %q", got)
	}
	f.clickButton(promptRedo)
	f.clickButton(promptCopy)
	f.wantCopies(f.shownText())
	f.clickButton(promptSearch)
	f.typeText("o")
	if !strings.Contains(f.screen(), "Replace with…") {
		t.Errorf("no search\n%s", f.screen())
	}
}

// Without room for the sidebar a line stands for it, and the choice of the user stays.
func TestALineStandsForTheSidebar(t *testing.T) {
	narrow := func(f *fixture, on bool) {
		f.model.side.Narrow = func() int { return map[bool]int{true: 64}[on] }
		f.send(tea.WindowSizeMsg{Width: map[bool]int{true: 60, false: 160}[on], Height: 30})
	}
	for name, small := range map[string]func(f *fixture, on bool){
		"narrow":      narrow,
		"full screen": func(f *fixture, on bool) { f.model.toggleFull() },
		"no room": func(f *fixture, on bool) {
			f.send(tea.WindowSizeMsg{Width: map[bool]int{true: 90, false: 160}[on], Height: 30})
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := inSidebar(t, 160, 30, onePane)
			id := f.paneIDs()[0]
			line := func(what string, keys bool) {
				t.Helper()
				f.settle()
				places := f.model.promptPlaces()
				if len(places) != 1 || places[0].as != config.PromptLine || (f.model.prompt() != nil) != keys {
					t.Fatalf("%s: %+v, wants the keyboard: %t\n%s", what, places, keys, f.screen())
				}
				if f.model.promptLayout() != config.PromptSidebar {
					t.Errorf("%s: the choice is %q", what, f.model.promptLayout())
				}
			}
			small(f, true)
			f.press("ctrl+e")
			line("opened", true)
			f.typeText("!")
			small(f, false)
			f.isView("room again", true)
			f.typeText("?")
			small(f, true)
			line("no room again", true)
			f.typeText(".")
			small(f, false)
			f.model.toTerminal()
			f.isView("the agent has the keyboard", false)
			small(f, true)
			line("with it", false)
			f.server.Requests()
			f.typeText("x")
			f.want(typed(id, "x"))
			small(f, false)
			f.isView("at the end", false)
			if got := f.shownText(); got != "of "+string(id)+"!?." {
				t.Errorf("text %q", got)
			}
		})
	}
}

func TestLargeInTheNarrowViewKeepsTheChoice(t *testing.T) {
	f := inSidebar(t, 60, 30, onePane)
	f.model.side.Narrow = func() int { return 64 }
	f.send(tea.WindowSizeMsg{Width: 60, Height: 30})
	f.press("ctrl+e")
	f.moveWindow(config.PromptLarge)
	if p := f.placed(); !p.covers {
		t.Errorf("not large\n%s", f.screen())
	}
	f.moveWindow(config.PromptLine)
	if p := f.placed(); p.as != config.PromptLine || f.model.promptLayout() != config.PromptSidebar {
		t.Errorf("%q, the choice is %q", p.as, f.model.promptLayout())
	}
}

// Nothing the user types goes to an editor that does not show.
func TestCollapsingTheSidebarWithAPrompt(t *testing.T) {
	f := inSidebar(t, 160, 30, onePane)
	id := f.paneIDs()[0]
	f.press("ctrl+e")
	f.typeText("!")
	f.on("dockfold")
	f.isFolded(true)
	f.mustHave(true, "area:overview", "area:files", "area:git")
	f.mustHave(false, "area:prompt")
	f.server.Requests()
	f.typeText("x")
	f.send(tea.PasteMsg{Content: "y"})
	f.send(ctrlEnter)
	if got := f.requests(); len(got) != 3 || got[0] != typed(id, "x") || strings.Contains(strings.Join(got, ""), "prompt.") {
		t.Errorf("requests %q", got)
	}
	if len(f.model.promptPlaces()) != 0 {
		t.Errorf("it shows\n%s", f.screen())
	}
	f.press("ctrl+e")
	f.isFolded(false)
	f.isView("the key", true)
	if got := f.shownText(); got != "of "+string(id)+"!" {
		t.Errorf("text %q", got)
	}
	f.model.do("toggle_second_sidebar")
	f.isFolded(true)
	f.model.do("toggle_second_sidebar")
	f.isView("the action", true)
}

func TestFullWidthLeavesThePromptOut(t *testing.T) {
	f := inSidebar(t, 200, 40, onePane)
	f.press("ctrl+e")
	f.typeText("!")
	f.model.do(actFullWidth)
	f.settle()
	f.isLarge(false)
	f.isView("full width of the prompt", true)
	f.on("area:files")
	f.model.do(actFullWidth)
	f.settle()
	f.isLarge(true)
	if f.model.prompt() != nil || len(f.model.promptPlaces()) != 0 {
		t.Error("the prompt is there")
	}
	f.on("view:prompt")
	f.isLarge(false)
	f.isView("its tab in full width", true)
	// From the terminal full width takes a view that has one.
	f.model.toTerminal()
	f.settle()
	f.model.do(actFullWidth)
	f.settle()
	f.isLarge(true)
	if f.shownKind() != state.KindFiles {
		t.Errorf("%q in full width", f.shownKind())
	}
}

func TestTheViewWithoutAnAgent(t *testing.T) {
	f := inSidebar(t, 160, 30, onePane)
	id := f.paneIDs()[0]
	f.press("ctrl+e")
	f.typeText("!")
	// The agent ends, its text stays.
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning})
	f.settle()
	if got := f.shownText(); got != "of "+string(id)+"!" {
		t.Errorf("text %q", got)
	}
	f.model.dropPrompt(f.model.prompt())
	f.model.dockPrompt()
	f.model.relayout()
	f.isView("without a window", false)
	f.snapshot("prompt_sidebar_none")
	f.server.Requests()
	at := f.docked("areabody:prompt")
	f.tap(at.X+2, at.Y+4)
	f.want()
	f.typeText("x")
	f.want(typed(id, "x"))

	// It ends while a text is on its way.
	f.describe(id)
	f.settle()
	f.press("ctrl+e")
	f.typeText("!")
	f.server.Answer(api.MethodPromptSend, func(json.RawMessage) (any, string) { return "no agent", api.CodeNoAgent })
	f.send(ctrlEnter)
	f.isView("refused", true)
	if f.model.prompt().note == "" {
		t.Error("it does not say so")
	}
}

func TestAPaneThatClosesUnderTheView(t *testing.T) {
	f := inSidebar(t, 200, 30, sideBySide)
	f.model.side.Prompts.Dir = t.TempDir()
	ids := f.paneIDs()
	f.goTo(ids[0])
	f.press("ctrl+e")
	f.typeText("!")
	f.client.Act(api.MethodPaneClose, api.Target{ID: ids[0]})
	f.settle()
	if f.title() != "Pane closed" || len(f.model.side.Prompts.Kept) != 1 {
		t.Fatalf("screen\n%s", f.screen())
	}
	f.press("enter")
	f.isView("the other agent", false)
}

// The line that stays under every agent moves into the view while that shows, and back.
func TestTheStandingLineAndTheView(t *testing.T) {
	f := alwaysOpen(t, 200, 30, spacesNamed("api", "web"))
	f.serveSidebar()
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) { return api.PromptOpened{State: "s"}, "" })
	first := f.goToSpace("api")
	f.typeText("one")
	f.wantLine("at first", "one")
	f.press("ctrl+e")
	f.isView("larger", true)
	f.typeText("!")

	second := f.goToSpace("web")
	f.isView("the other agent", false)
	f.server.Requests()
	f.typeText("x")
	f.want(typed(second, "x"))
	f.press("ctrl+e")
	f.typeText("two")
	f.server.Requests()
	f.send(ctrlEnter)
	f.agentsGot("the second", "prompt.send "+string(second)+" two")
	f.isView("sent", true) // for the next one

	f.goToSpace("api")
	if got := f.shownText(); got != "one!" {
		t.Errorf("the first text is %q", got)
	}
	f.press("ctrl+e", "ctrl+e")
	f.wantLine("smaller", "one!")
	f.isOpen()
	f.press("ctrl+e")
	f.on("dockfold")
	f.wantLine("collapsed", "one!")
	f.press("ctrl+e")
	f.isView("again", true)
	f.press("esc")
	f.press("right", "enter")
	f.wantLine("closed", "")
	f.isOpen()
	f.typeText("three")
	f.server.Requests()
	f.send(ctrlEnter)
	f.agentsGot("the first", "prompt.send "+string(first)+" three")
}

func TestTheViewIsRemembered(t *testing.T) {
	file := filepath.Join(t.TempDir(), "client.json")
	saved := savedSidebar(t, file)
	f := startSide(t, 200, 40, saved, onePane)
	f.serveSidebar()
	f.describe(f.paneIDs()[0])
	f.settle()
	f.on("area:files")
	f.press("esc", "ctrl+e")
	f.isView("opened", true)
	columns := f.model.side.Dock.Columns

	again := savedSidebar(t, file)
	if fmt.Sprint(again.Dock.Columns) != fmt.Sprint(columns) || !again.Dock.holds(kindPrompt) {
		t.Fatalf("saved %+v, was %+v", again.Dock.Columns, columns)
	}
	f = startSide(t, 200, 40, again, onePane)
	f.serveSidebar()
	id := f.paneIDs()[0]
	f.describe(id)
	f.isView("the next client", false)
	f.server.Requests()
	f.typeText("x")
	f.want(typed(id, "x"))
	f.press("ctrl+e")
	f.isView("the key", true)
}

func TestSidebarViewScreens(t *testing.T) {
	for name, c := range map[string]struct {
		width, height int
		setup         func(*state.Session)
	}{"big": {150, 40, onePane}, "small": {100, 20, onePane}, "split": {230, 40, panes}} {
		t.Run(name, func(t *testing.T) {
			f := inSidebar(t, c.width, c.height, c.setup)
			f.describe(f.paneIDs()[0]) // with a text that is the same in every run
			f.settle()
			f.press("ctrl+e")
			for _, id := range f.paneIDs() {
				f.writeRows(id, 0)
			}
			f.isView("opened", true)
			f.snapshot("prompt_sidebar_" + name)
		})
	}
	f := inSidebar(t, 150, 40, onePane)
	f.press("ctrl+e")
	f.press("ctrl+s")
	f.isView("done", false)
	f.snapshot("prompt_sidebar_done")
}

// However low or narrow the view gets, the text that takes the keys shows.
func TestALowViewShowsItsText(t *testing.T) {
	f := inSidebar(t, 160, 40, onePane)
	f.press("ctrl+e")
	f.press("ctrl+a", "delete")
	f.typeText("abc")
	f.model.prompt().note = strings.Repeat("why ", 60)
	f.model.putDock(DockBottom, kindPrompt)
	for height := 40; height > 3; height-- {
		f.send(tea.WindowSizeMsg{Width: 160, Height: height})
		if f.settle(); f.model.prompt() != nil && f.model.viewShows(kindPrompt) && !strings.Contains(f.screen(), "abc") {
			t.Fatalf("%d rows\n%s", height, f.screen())
		}
	}
	for width := 160; width > 0; width-- {
		f.send(tea.WindowSizeMsg{Width: width, Height: 30})
		f.model.View()
	}
}

// Where a view covers the terminals for want of room, the tab of the prompt leads to the line that stands for it.
func TestTheTabOfThePromptWithoutRoom(t *testing.T) {
	f := inSidebar(t, 160, 30, onePane)
	f.press("ctrl+e")
	f.on("area:files")
	f.send(tea.WindowSizeMsg{Width: 90, Height: 30})
	f.settle()
	if f.shownKind() != state.KindFiles || len(f.model.promptPlaces()) != 0 {
		t.Fatalf("screen\n%s", f.screen())
	}
	f.on("view:prompt")
	f.settle()
	if p := f.placed(); p.as != config.PromptLine || f.shownKind() != state.KindTerminal {
		t.Errorf("%q\n%s", p.as, f.screen())
	}
}

func TestTheKeyboardGoesThroughTheView(t *testing.T) {
	f := inSidebar(t, 200, 40, sideBySide)
	ids := f.paneIDs()
	f.goTo(ids[1])
	f.press("ctrl+e")
	f.on("area:files")
	f.settle()
	f.model.shiftView(state.KindFiles, dropUp)
	f.model.toTerminal()
	f.settle()
	if files, prompt := f.docked("areabody:files"), f.docked("areabody:prompt"); files.Y >= prompt.Y {
		t.Fatalf("files at %+v, the prompt at %+v", files, prompt)
	}
	is := func(what string, want state.Kind) {
		t.Helper()
		f.settle()
		if f.shownKind() != want {
			t.Errorf("%s: %q has the keyboard, want %q", what, f.shownKind(), want)
		}
	}
	f.model.do("focus_pane_right")
	is("right", state.KindFiles)
	f.model.do("focus_pane_down")
	is("down", kindPrompt)
	f.model.do("focus_pane_up")
	is("up", state.KindFiles)
	f.model.do("focus_pane_left")
	is("left", state.KindTerminal)

	// An agent without a text here has nothing to give the keyboard to.
	f.goTo(ids[0])
	f.on("view:files")
	f.model.do("focus_pane_down")
	is("down without a window", state.KindFiles)

	// From the menu of another pane the view waits for its focus.
	f.server.Requests()
	f.model.openPrompt(ids[1], nil)
	f.typeText("!")
	f.isView("another pane", true)
	if got := f.shownText(); got != "of "+string(ids[1])+"!" {
		t.Errorf("text %q", got)
	}
	f.model.do("close_pane")
	f.settle()
	if f.model.pop == nil || !strings.Contains(f.screen(), "unsent prompt") {
		t.Errorf("the pane does not close\n%s", f.screen())
	}
}

// A field that cannot be read: new text goes into the view as well, and closing while it is read closes that too.
func TestTheViewWithoutTheField(t *testing.T) {
	f := inSidebar(t, 160, 30, onePane)
	id := f.paneIDs()[0]
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) { return "why", api.CodePromptRefused })
	f.press("ctrl+e")
	if f.title() != "Edit prompt" {
		t.Fatalf("screen\n%s", f.screen())
	}
	f.press("enter")
	f.isView("new text", true)
	f.typeText("new")
	f.server.Requests()
	f.press("ctrl+s")
	f.want(fmt.Sprintf(`prompt.insert {"pane":%q,"text":"new"}`, id))

	f.on("viewclose:prompt")
	f.settle()
	f.describe(id)
	f.settle()
	f.send(keys("ctrl+e", "esc")...)
	f.settle()
	f.isOpen()
	if len(f.model.prompts) != 0 {
		t.Errorf("screen\n%s", f.screen())
	}
}

// A client before an update may have held a window in a layout that is gone.
func TestHeldPromptOfTheEarlierLayoutGoesToTheSidebar(t *testing.T) {
	f := inSidebar(t, 200, 40, onePane)
	f.model.side.Prompts.Dir = t.TempDir()
	at, id := homeOf(f.model.machine.now), f.client.Focused()
	held := heldPrompt{Machine: at.id, Target: at.target, SSHConfig: at.sshConfig, Session: at.session, Pane: id,
		Text: "kept", Line: 1, Column: 5, As: "beside"}
	if err := writeHeld(f.model.side.Prompts.Dir, []heldPrompt{held}); err != nil {
		t.Fatal(err)
	}
	f.model.restorePrompts()
	f.model.relayout()
	if got := f.shownText(); got != "kept" || f.model.prompts[0].as != config.PromptSidebar {
		t.Errorf("%q in %q\n%s", got, f.model.prompts[0].as, f.screen())
	}
}

// The Files window covers the view, which gets nothing of what is typed there and is as it was afterwards.
func TestTheFilesWindowOverTheView(t *testing.T) {
	f := inSidebar(t, 200, 40, onePane)
	f.offer(&testKeeper{testArea: testArea{title: "Files"}})
	f.press("ctrl+e")
	f.typeText("!")
	text := f.promptText()
	f.model.do("all_files")
	f.settle()
	if !f.model.inFiles() || f.model.prompt() != nil {
		t.Fatalf("the prompt has the keyboard in the Files window\n%s", f.screen())
	}
	f.typeText("x")
	f.model.closeFiles()
	f.settle()
	f.isView("back", true)
	if got := f.promptText(); got != text {
		t.Errorf("the text became %q, want %q", got, text)
	}
}
