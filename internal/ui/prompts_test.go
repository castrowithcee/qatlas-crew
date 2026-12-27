package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// agents gives every pane of the session an agent.
func agents(t *testing.T, width, height int, setup func(*state.Session)) *fixture {
	t.Helper()
	f := start(t, width, height, setup)
	f.opensAs(config.PromptBelow)
	for _, sp := range f.client.Spaces() {
		for _, tab := range sp.Tabs {
			for _, id := range tab.PaneIDs() {
				f.describe(id)
			}
		}
	}
	f.server.Answer(api.MethodPromptWrite, func(json.RawMessage) (any, string) { return api.PromptWritten{}, "" })
	f.settle()
	f.server.Requests()
	return f
}

func sideBySide(s *state.Session) {
	sp, _ := s.FindSpace(s.NewSpace("one", ""))
	_, _ = s.SplitPane(sp.Tabs[0].PaneIDs()[0], state.Right, 0)
}

func (f *fixture) goToSpace(name string) state.ID {
	f.t.Helper()
	f.on("space:" + string(f.space(name).ID))
	f.settle()
	if f.model.pop != nil {
		f.t.Fatalf("going to %s asks something\n%s", name, f.screen())
	}
	return f.client.Focused()
}

func rewritten(id state.ID, text string) string {
	req, _ := json.Marshal(api.PromptWrite{Pane: id, State: "s", Text: text})
	return "prompt.write " + string(req)
}

func TestPromptsInTwoSpaces(t *testing.T) {
	f := agents(t, wide, 24, spacesNamed("api", "web"))
	long := strings.Repeat("line\n", 40) + "last"
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return api.PromptOpened{Text: long, State: "s"}, ""
	})
	first := f.goToSpace("api")
	f.press("ctrl+e")
	f.typeText("!")
	f.press("up", "up", "ctrl+f")
	f.typeText("last")
	p := f.placed()
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: p.box.X + 2, Y: p.box.Y + 2})
	before := f.screen()

	second := f.goToSpace("web")
	if f.model.prompt() != nil {
		t.Fatal("the window came along")
	}
	f.typeText("x")
	if got := f.requests(); !slices.Contains(got, typed(second, "x")) {
		t.Errorf("the program got %q", got)
	}
	f.press("ctrl+e")
	f.typeText("?")
	f.goToSpace("api")
	// The row of the other space says that a prompt is started there.
	before = strings.Replace(before, "· web  ", "· ✎ web", 1)
	if got := f.screen(); got != before {
		t.Errorf("after coming back\n%s\nbefore\n%s", got, before)
	}

	f.server.Requests()
	f.press("ctrl+s")
	f.want(rewritten(first, long+"!"))
	f.goToSpace("web")
	f.server.Requests()
	f.press("ctrl+s")
	f.want(rewritten(second, long+"?"))
	if len(f.model.prompts) != 0 {
		t.Errorf("%d windows are open", len(f.model.prompts))
	}
}

// Whatever shows by the time the server answers, the answer is for the window that asked.
func TestPromptAnswersReachTheirWindow(t *testing.T) {
	f := agents(t, wide, 24, spacesNamed("api", "web"))
	f.goToSpace("api")
	f.send(keys("ctrl+e")...)
	w := f.model.prompts[0]
	f.goToSpace("web")
	if w.editor == nil || f.model.prompt() != nil {
		t.Fatal("the text did not arrive, or in the wrong place")
	}

	f.goToSpace("api")
	f.server.Answer(api.MethodPromptWrite, func(json.RawMessage) (any, string) { return "why", api.CodePromptRefused })
	f.send(keys("x", "ctrl+s")...)
	f.goToSpace("web")
	f.press("ctrl+e")
	if other := f.model.prompt(); w.note != "Not written: why" || other == nil || other == w || other.note != "" {
		t.Errorf("noted %q", w.note)
	}
	f.goToSpace("api")
	f.server.Answer(api.MethodPromptWrite, func(json.RawMessage) (any, string) { return nil, "" })
	f.send(keys("ctrl+s")...)
	f.goToSpace("web")
	if len(f.model.prompts) != 1 || f.model.prompts[0] == w {
		t.Error("the wrong window has closed")
	}
}

// Why a prompt cannot be read is said where it was asked for.
func TestPromptRefusedWhileElsewhere(t *testing.T) {
	f := agents(t, wide, 24, spacesNamed("api", "web"))
	w := f.model.addPrompt(f.goToSpace("api"))
	f.goToSpace("web")
	f.model.failedPrompt(w, nil, errors.New("why"))
	f.settle()
	if f.model.pop != nil {
		t.Fatal("a question about another space")
	}
	f.on("space:" + string(f.space("api").ID))
	f.settle()
	if f.title() != "Edit prompt" || len(f.model.prompts) != 0 {
		t.Errorf("screen\n%s", f.screen())
	}
}

func TestTheRestWorksBesideAPrompt(t *testing.T) {
	f, files, _ := withAreas(t, wide, 24)
	id := f.paneIDs()[0]
	f.describe(id)
	f.settle()
	f.press("ctrl+e")
	f.typeText("!")
	w := f.model.prompt()
	still := func(what string) {
		t.Helper()
		if text, _ := w.editor.Snapshot(); text != "one\ntwo!" || !slices.Contains(f.model.prompts, w) {
			t.Errorf("%s: the text is %q", what, text)
		}
	}
	f.on("area:1")
	files.take()
	f.typeText("x")
	if len(files.take()) == 0 || f.model.prompt() != nil {
		t.Error("the area does not get what is typed")
	}
	f.on("area:1")
	still("an area")
	if f.model.prompt() != w {
		t.Fatalf("the window is not back\n%s", f.screen())
	}
	f.rightClick("pane:" + string(id))
	if len(f.entries()) == 0 {
		t.Error("no menu of the pane")
	}
	f.press("esc")
	f.press("ctrl+space")
	if !f.lists() {
		t.Error("no list of actions")
	}
	f.press("esc")
	still("menus")
	f.server.Requests()
	f.on("new")
	f.press("enter")
	if got := f.requests(); len(got) == 0 || !strings.HasPrefix(got[0], "tab.create ") || f.model.prompt() != nil {
		t.Errorf("requests %q\n%s", got, f.screen())
	}
	still("a new tab")
}

func TestFocusBetweenPromptAndAgent(t *testing.T) {
	f := agents(t, 230, 40, sideBySide)
	ids := f.paneIDs()
	click := func(r Rect) { f.tap(r.X+5, r.Y+3); f.settle(); f.server.Requests() }
	goesTo := func(what, want string) {
		t.Helper()
		f.typeText("x")
		if got := f.requests(); want == "" && len(got) != 0 || want != "" && !slices.Contains(got, want) {
			t.Errorf("%s: the programs got %q", what, got)
		}
	}
	click(f.tile(ids[0]).inner)
	f.press("ctrl+e")
	first := f.model.prompt()
	click(f.tile(ids[1]).inner)
	goesTo("the other terminal", typed(ids[1], "x"))
	f.press("ctrl+e")
	second := f.model.prompt()
	if first == second || len(f.model.promptPlaces()) != 2 {
		t.Fatalf("not two windows\n%s", f.screen())
	}
	f.server.Requests()
	goesTo("the second window", "")
	click(f.tile(ids[1]).inner)
	goesTo("its agent", typed(ids[1], "x"))
	f.press("ctrl+e") // back
	f.server.Requests()
	goesTo("the second window again", "")
	if text, _ := second.editor.Snapshot(); text != "one\ntwoxx" {
		t.Errorf("the second text is %q", text)
	}

	// What is typed right behind a click is not for the pane that has the focus until then.
	box, _ := f.model.placeOf(first)
	f.tap(box.box.X+5, box.box.Y+3)
	f.typeText("y")
	f.send(tea.PasteMsg{Content: "z"})
	f.settle()
	if text, _ := first.editor.Snapshot(); !strings.Contains(text, "yz") {
		t.Errorf("the first text is %q", text)
	}
	f.want(target2(api.MethodPaneFocus, ids[0]))

	// The output of the agent can be read without giving up the keyboard.
	at := f.tile(ids[0]).inner
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: at.X + 1, Y: at.Y + 1})
	if f.model.prompt() != first {
		t.Error("the wheel takes the keyboard")
	}
}

func TestPromptBesideLeavesTheOtherTerminal(t *testing.T) {
	f := agents(t, 230, 40, sideBySide)
	id := f.paneIDs()[0]
	f.on("pane:" + string(id))
	f.press("ctrl+e")
	f.server.Requests()
	f.moveWindow(config.PromptBeside)
	f.want(inset(id, 51))
	f.moveWindow(config.PromptLarge)
	f.want(inset(id, 0))
	f.moveWindow(config.PromptBeside)
	f.press("esc")
	f.want(inset(id, 51), inset(id, 0))

	old := startSide(t, 230, 40, &Sidebar{Narrow: func() int { return 0 }}, sideBySide, "pane.inset")
	old.describe(old.paneIDs()[0])
	old.settle()
	old.on("pane:" + string(old.paneIDs()[0]))
	old.press("ctrl+e")
	if fits := old.placed().fits; slices.Contains(fits, config.PromptBeside) {
		t.Errorf("an older server is offered %q", fits)
	}
}

// Where its terminal is too small, the window has the room of all while it is used.
func TestPromptOfASmallTerminal(t *testing.T) {
	f := agents(t, 60, 20, sideBySide)
	ids := f.paneIDs()
	f.on("pane:" + string(ids[0]))
	f.press("ctrl+e")
	if p := f.placed(); p.box != f.model.layout().panes || !slices.Equal(p.fits, []string{config.PromptLine, config.PromptLarge}) {
		t.Errorf("it is at %+v", p)
	}
	f.model.focusPane(ids[1])
	f.settle()
	f.typeText("x")
	if got := f.requests(); !slices.Contains(got, typed(ids[1], "x")) {
		t.Errorf("the other terminal does not get what is typed: %q", got)
	}
}

func TestPromptInTheNarrowView(t *testing.T) {
	f := startSide(t, 50, 30, &Sidebar{}, spacesNamed("api", "web"))
	f.opensAs(config.PromptLarge)
	f.describe(f.client.Focused())
	f.settle()
	f.press("ctrl+e")
	f.typeText("!")
	if p := f.placed(); p.box != (Rect{0, 0, 50, 28}) {
		t.Errorf("it is at %+v", p.box)
	}
	f.on("switch")
	if _, ok := f.model.pop.(*switcher); !ok {
		t.Fatalf("the switcher does not open\n%s", f.screen())
	}
	f.press("esc")
	if f.promptText() != "one\ntwo!" {
		t.Errorf("the text is %q", f.promptText())
	}
}

func TestCopyModeShowsTheTerminalBelowALargePrompt(t *testing.T) {
	f := agents(t, wide, 24, onePane)
	f.press("ctrl+e")
	f.moveWindow(config.PromptLarge)
	f.model.startCopy()
	f.settle()
	if len(f.model.promptPlaces()) != 0 || len(f.model.tiles(f.model.layout())) != 1 {
		t.Error("the terminal does not show")
	}
	f.press("q")
	if f.model.prompt() == nil {
		t.Error("the window is not back")
	}
}

func TestAllChangedPromptsAreKeptAtTheEnd(t *testing.T) {
	f := agents(t, wide, 24, spacesNamed("api", "web", "docs"))
	prompts := f.model.side.Prompts
	prompts.Dir = t.TempDir()
	for _, name := range []string{"api", "web", "docs"} {
		f.goToSpace(name)
		f.press("ctrl+e")
		if name != "docs" {
			f.typeText(" " + name)
		}
	}
	f.model.detach()
	f.send(wakeMsg{})
	if !f.model.done || prompts.Lost != nil || len(prompts.Kept) != 2 {
		t.Fatalf("ended %t, kept %q, lost %v", f.model.done, prompts.Kept, prompts.Lost)
	}
	for i, name := range []string{"api", "web"} {
		if text, err := os.ReadFile(prompts.Kept[i]); err != nil || string(text) != "one\ntwo "+name {
			t.Errorf("%s: %q, %v", name, text, err)
		}
	}
}

// Panes that close by themselves, or by another client, leave their texts in files and nothing in the way.
func TestPromptPanesCloseWhileElsewhere(t *testing.T) {
	f := agents(t, wide, 24, func(s *state.Session) {
		sp, _ := s.FindSpace(s.NewSpace("api", ""))
		_, _ = s.SplitPane(sp.Tabs[0].PaneIDs()[0], state.Right, 0)
		s.NewSpace("web", "")
	})
	prompts := f.model.side.Prompts
	prompts.Dir = t.TempDir()
	ids := f.space("api").Tabs[0].PaneIDs()
	f.goToSpace("api")
	for i, id := range ids {
		f.model.openPrompt(id, nil)
		f.settle()
		f.typeText(strconv.Itoa(i))
	}
	other := f.goToSpace("web")
	f.server.Change(func(s *state.Session) { _ = s.CloseTab(f.space("api").Tabs[0].ID) })
	f.settle()
	if f.title() != "Pane closed" || len(prompts.Kept) != 2 || len(f.model.prompts) != 0 {
		t.Fatalf("kept %q\n%s", prompts.Kept, f.screen())
	}
	all := strings.ReplaceAll(f.lines(), "\n", "")
	for i, file := range prompts.Kept {
		if !strings.Contains(all, file) {
			t.Errorf("%s is not named in %q", file, all)
		}
		if text, err := os.ReadFile(file); err != nil || string(text) != "one\ntwo"+strconv.Itoa(i) {
			t.Errorf("%q, %v", text, err)
		}
	}
	f.press("esc")
	f.server.Requests()
	f.typeText("x")
	if got := f.requests(); !slices.Contains(got, typed(other, "x")) {
		t.Errorf("the program got %q", got)
	}
}

// Without a file the text stays reachable and is tried again at the end.
func TestPromptThatCannotBeKept(t *testing.T) {
	f := agents(t, wide, 24, spacesNamed("api", "web"))
	id := f.goToSpace("api")
	f.press("ctrl+e")
	f.typeText("!")
	f.goToSpace("web")
	f.server.Change(func(s *state.Session) { _ = s.ClosePane(id) })
	f.settle()
	f.press("enter")
	if !slices.Contains(f.local, "one\ntwo!") || len(f.model.prompts) != 1 || f.model.prompts[0].kept {
		t.Errorf("copied %q", f.local)
	}
}

func TestPromptStaysWhenItsAgentEnds(t *testing.T) {
	f := agents(t, wide, 24, onePane)
	id := f.paneIDs()[0]
	f.press("ctrl+e")
	f.typeText("!")
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning})
	f.server.Answer(api.MethodPromptWrite, func(json.RawMessage) (any, string) { return "no agent", api.CodeNoAgent })
	f.settle()
	f.press("ctrl+s")
	if w := f.model.prompt(); w == nil || w.note != "Not written: no agent" || f.promptText() != "one\ntwo!" {
		t.Errorf("screen\n%s", f.screen())
	}
}

// Every way to close what has a changed prompt asks once, whatever the setting says.
func TestClosingAPromptAsks(t *testing.T) {
	ways := map[string]func(*fixture, state.ID, state.ID){
		"tab":    func(f *fixture, tab, _ state.ID) { f.model.closeTabID(tab) },
		"click":  func(f *fixture, tab, _ state.ID) { f.on("close:" + string(tab)) },
		"pane":   func(f *fixture, _, pane state.ID) { f.model.closePaneID(pane) },
		"action": func(f *fixture, _, _ state.ID) { f.model.closeTab() },
		"menu": func(f *fixture, tab, _ state.ID) {
			f.rightClick("tab:" + string(tab))
			f.choose("Close")
		},
		"space": func(f *fixture, _, _ state.ID) { f.model.askCloseSpace(f.space("api").ID) },
	}
	for _, when := range []string{config.ConfirmNever, config.ConfirmRunning} {
		for name, close := range ways {
			t.Run(when+" "+name, func(t *testing.T) {
				f := startClose(t, when, api.CloseCheck{}, "")
				id := f.client.Focused()
				f.describe(id)
				f.settle()
				_, tab := f.model.paneByID(id)
				sp := f.client.Spaces()[0]
				f.server.Change(func(s *state.Session) { _ = s.RenameSpace(sp.ID, "api") })
				f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
					return api.PromptOpened{State: "s"}, ""
				})
				f.press("ctrl+e")
				f.typeText("!")
				f.server.Requests()
				close(f, tab.ID, id)
				f.settle()
				d, asked := f.model.pop.(*dialog)
				if !asked || !slices.Contains(d.lines, "An unsent prompt will be kept in a file.") {
					t.Fatalf("screen\n%s", f.screen())
				}
				f.press("esc")
				for _, sent := range f.requests() {
					if strings.Contains(sent, ".close {") {
						t.Errorf("closed without consent: %q", sent)
					}
				}
				if f.model.pop != nil || len(f.model.prompts) != 1 {
					t.Error("a second question, or the text is gone")
				}
			})
		}
	}
}

func TestClosingAGroupOrAMachineNamesPrompts(t *testing.T) {
	f := agents(t, wide, 24, grouped)
	group := f.client.Spaces()[0].Groups[0].ID
	var id state.ID
	for _, tab := range f.client.Spaces()[0].Tabs {
		if tab.Group == group {
			id = tab.PaneIDs()[0]
		}
	}
	w := f.model.addPrompt(id)
	w.editor = plainEditor(t)
	f.model.promptPaste(w, "x")
	f.model.askCloseGroup(group)
	f.settle()
	if !strings.Contains(f.lines(), "An unsent prompt will be kept in a file.") {
		t.Errorf("%s", f.lines())
	}
	f.model.pop = nil
	f.model.askRemove(api.GitAt{}, group, api.WorktreeCheck{}, "")
	f.settle()
	if d, ok := f.model.pop.(*dialog); !ok || d.buttons[0] != "Cancel" ||
		!slices.Contains(d.lines, "An unsent prompt will be kept in a file.") {
		t.Errorf("removing its worktree: %s", f.screen())
	}
	if got := f.model.lostWith(w.home.id); !slices.Contains(got, "An unsent prompt will be kept in a file.") {
		t.Errorf("switching its machine off says %q", got)
	}
}

func TestPromptSignInTheSidebar(t *testing.T) {
	f := agents(t, wide, 24, spacesNamed("api", "web"))
	f.goToSpace("api")
	f.press("ctrl+e")
	f.goToSpace("web")
	if strings.Contains(f.screen(), "✎ api") {
		t.Error("an unchanged prompt is marked")
	}
	f.goToSpace("api")
	f.typeText("!")
	f.goToSpace("web")
	if !strings.Contains(f.screen(), "✎ api") {
		t.Errorf("screen\n%s", f.screen())
	}
	f.on("agentstab")
	f.settle()
	if !strings.Contains(f.screen(), "✎ api") {
		t.Errorf("screen\n%s", f.screen())
	}
}

// writes opens a window with text for the focused pane.
func (f *fleet) writes(text string) *promptWindow {
	f.t.Helper()
	w := f.model.addPrompt(f.model.client.Focused())
	w.insert, w.editor = true, plainEditor(f.t)
	f.model.relayout()
	f.send(keys(strings.Split(text, "")...)...)
	if got, _ := w.editor.Snapshot(); got != text {
		f.t.Fatalf("the text is %q, want %q", got, text)
	}
	return w
}

// The panes of all machines have the same IDs.
func TestPromptsOfTwoMachines(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		here := f.writes("here")
		f.goTo("one")
		if f.model.pop != nil || f.model.prompt() != nil {
			t.Fatal("the window came along")
		}
		f.writes("there")
		insert := func(text string) string { return fmt.Sprintf(`prompt.insert {"pane":%q,"text":%q}`, here.pane, text) }
		f.quiet()

		// The answer arrives while the other machine shows.
		f.send(keys("ctrl+s")...)
		f.goTo("")
		if len(f.model.prompts) != 1 || f.model.prompt() != here {
			t.Fatalf("%d windows are open", len(f.model.prompts))
		}
		f.wants("one", insert("there"))
		f.send(keys("ctrl+s")...)
		f.wants("", insert("here"))
		if len(f.model.prompts) != 0 {
			t.Error("the window is still open")
		}
	})
}

// A machine that is lost behind another one never answers.
func TestPromptOfALostMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.goTo("one")
		w := f.writes("text")
		release := make(chan struct{})
		defer close(release)
		f.servers["one"].Answer(api.MethodPromptInsert, func(json.RawMessage) (any, string) { <-release; return nil, "" })
		f.send(keys("ctrl+s")...)
		f.goTo("")
		if !w.writing {
			t.Fatal("there was an answer")
		}
		f.refuse["one"] = errors.New("no way")
		f.servers["one"].Close()
		f.settle()
		if text, _ := w.editor.Snapshot(); w.writing || w.asked != nil || !strings.HasPrefix(w.note, "Not pasted: ") || text != "text" {
			t.Errorf("writing %t, note %q, text %q", w.writing, w.note, text)
		}
	})
}

func TestPromptIsKeptWhenItsMachineGoes(t *testing.T) {
	for name, shows := range map[string]string{"shown": "one", "behind": ""} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f := newFleet(t, "one")
				here := f.writes("here")
				f.goTo("one")
				f.writes("there")
				f.goTo(shows)
				if _, err := remote.SetEnabled(f.layout, "one", false); err != nil {
					t.Fatal(err)
				}
				f.pass(2 * time.Second)
				kept := f.model.side.Prompts.Kept
				if f.model.machine.now.ID != machines.Own || len(kept) != 1 {
					t.Fatalf("%q shows, kept %q", f.model.machine.now.Name, kept)
				}
				if text, err := os.ReadFile(kept[0]); err != nil || string(text) != "there" {
					t.Errorf("kept %q, %v", text, err)
				}
				f.sees("Your prompt text is kept in", true)
				if !slices.Equal(f.model.prompts, []*promptWindow{here}) {
					t.Error("the other window is gone")
				}
			})
		})
	}
}

// The connection to a machine breaks with a changed prompt there and one here, and the client ends.
func TestPromptsOfABrokenConnectionAreKept(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.writes("here")
		f.goTo("one")
		f.writes("there")
		f.refuse["one"] = errors.New("no way")
		f.servers["one"].Close()
		f.settle()
		if len(f.model.prompts) != 2 {
			t.Fatalf("%d windows are open", len(f.model.prompts))
		}
		f.model.quit(nil)
		var got []string
		for _, file := range f.model.side.Prompts.Kept {
			text, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, string(text))
		}
		if !slices.Equal(got, []string{"here", "there"}) {
			t.Errorf("kept %q", got)
		}
	})
}

// Another client with a larger terminal can have the say in the size of the tab.
func TestPromptStaysOnTheScreenOfALargerTab(t *testing.T) {
	f := agents(t, wide, 24, onePane)
	f.press("ctrl+e")
	f.server.Requests()
	f.server.Change(func(s *state.Session) {
		_ = s.Join("other", 200, 60)
		_ = s.Front("other")
		_ = s.Touch("other")
	})
	f.settle()
	area := f.model.layout().panes
	for _, as := range []string{config.PromptBelow, config.PromptLarge, config.PromptBeside} {
		f.moveWindow(as)
		if b := f.placed().box; b.X+b.Width > area.X+area.Width || b.Y+b.Height > area.Y+area.Height {
			t.Errorf("%s: the window at %+v leaves %+v", as, b, area)
		}
	}
	if _, tab := f.client.Tab(); tab.Cols != 200 {
		t.Fatalf("the tab has %d columns", tab.Cols)
	}
	f.want(inset(f.paneIDs()[0], 160))
	if got := f.tile(f.paneIDs()[0]).inner.Width; got != 40 {
		t.Errorf("%d columns are left for the program", got)
	}
}
