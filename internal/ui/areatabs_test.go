package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// workArea is a testArea with unsaved work that also notes when it leaves the screen.
type workArea struct {
	testArea
	work   Work
	stored int
	place  AreaShown
}

func (a *workArea) Unsaved() Work  { return a.work }
func (a *workArea) Store() tea.Cmd { a.stored++; return nil }

func (a *workArea) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case AreaShown:
		a.place = msg
	case AreaHidden:
		a.got = append(a.got, "hidden")
	}
	return a.testArea.Update(msg)
}

// each has every tab show an area of its own, and returns them in the order they were made.
func (f *fixture) each() *[]*workArea {
	made := &[]*workArea{}
	f.model.areas.make = func(_ *client.Client, t *state.Tab) Area {
		a := &workArea{testArea: testArea{title: kindTitle(t.Kind)}}
		*made = append(*made, a)
		return a
	}
	for _, sp := range f.client.Spaces() {
		f.server.SetFolder(sp.ID, api.GitFolder{Repos: 1})
	}
	f.settle()
	f.server.Requests()
	return made
}

func (f *fixture) opens(kind state.Kind) {
	f.t.Helper()
	f.model.client.Ordered(func() { f.model.openArea(kind) })
	f.settle()
}

func TestEveryKindOpensOneTab(t *testing.T) {
	f := start(t, 160, 12, onePane)
	made := f.each()
	stack := f.client.Stack()
	for i, kind := range []state.Kind{state.KindOverview, state.KindFiles, state.KindGit} {
		for range 2 {
			f.on("area:" + string(kind))
			f.settle()
			sp, tab := f.client.Tab()
			if tab.Kind != kind || tab.Stack != stack || len(sp.Tabs) != i+2 || len(*made) != i+1 {
				t.Fatalf("%s: tab %+v of %d, %d areas", kind, tab, len(sp.Tabs), len(*made))
			}
		}
	}
	// The list of actions opens the same ones.
	f.actions("files")
	f.press("enter")
	if sp, tab := f.client.Tab(); tab.Kind != state.KindFiles || len(sp.Tabs) != 4 {
		t.Errorf("tab %+v of %d", tab, len(sp.Tabs))
	}
}

func TestFilesOfTwoFoldersSideBySide(t *testing.T) {
	f := start(t, 160, 16, grouped)
	made := f.each()
	first, login := f.model.space().Tabs[0], f.model.space().Tabs[1]
	f.opens(state.KindFiles)
	sp, own := f.client.Tab()
	f.model.selectTab(login.ID)
	f.settle()
	f.opens(state.KindFiles)
	_, tree := f.client.Tab()
	if own.ID == tree.ID || tree.Group != login.Group || TabName(f.client, sp, own) != "Files" || TabName(f.client, f.model.space(), tree) != "Files · login" {
		t.Fatalf("tabs %q and %q", TabName(f.client, sp, own), TabName(f.client, f.model.space(), tree))
	}
	f.model.moveBeside(tree.ID, tree.Stack, api.Right)
	f.settle()
	f.model.selectTab(own.ID)
	f.settle()
	a, b := (*made)[0], (*made)[1]
	if len(*made) != 2 || a.place != (AreaShown{sp.ID, own.ID}) || b.place != (AreaShown{tree.Group, tree.ID}) {
		t.Fatalf("%d areas, of %+v and %+v", len(*made), a.place, b.place)
	}
	f.snapshot("areas_of_two_folders")

	// Each takes its own input, and a click gives it the keyboard.
	a.take()
	b.take()
	f.typeText("x")
	x, y := f.find("areabody:" + string(tree.ID))
	f.tap(x+2, y+1)
	f.settle()
	f.typeText("y")
	f.took(&a.testArea, "key x")
	f.took(&b.testArea, "click 2,1", "key y")

	// What is hidden is told so, and what comes back goes on.
	f.model.selectTab(own.ID)
	f.settle()
	f.model.selectTab(first.ID)
	f.settle()
	f.took(&a.testArea, "hidden")
	f.took(&b.testArea)
	f.model.selectTab(own.ID)
	f.settle()
	f.took(&a.testArea, "shown")
}

func TestFilesBesideATerminal(t *testing.T) {
	f := start(t, 120, 16, onePane)
	f.each()
	f.show(f.client.Focused(), cursorAt(2, 1), "a terminal", "$")
	f.opens(state.KindFiles)
	_, tab := f.client.Tab()
	f.model.moveBeside(tab.ID, tab.Stack, api.Right)
	f.settle()
	f.snapshot("files_beside")
}

func (f *fixture) closes(id state.ID) {
	f.model.closeTabID(id)
	f.settle()
}

// closingTabs is a user interface whose tabs are opened with some work and closed again.
type closingTabs struct {
	*fixture
	made *[]*workArea
}

func (f closingTabs) open(work Work) (*workArea, state.ID) {
	f.opens(state.KindFiles)
	a := (*f.made)[len(*f.made)-1]
	a.work = work
	_, tab := f.client.Tab()
	return a, tab.ID
}

func (f closingTabs) gone(id state.ID, want bool) {
	f.t.Helper()
	if _, tab := f.model.tab(id); (tab == nil) != want {
		f.t.Errorf("closed: %t, want %t", tab == nil, want)
	}
}

func startClosing(t *testing.T) closingTabs {
	f := start(t, wide, 20, onePane)
	return closingTabs{f, f.each()}
}

func TestClosingATabAsksOnlyForUnsavedWork(t *testing.T) {
	f := startClosing(t)
	_, id := f.open(WorkNone)
	f.closes(id)
	f.gone(id, true)

	_, id = f.open(WorkAtRisk)
	f.closes(id)
	f.asks("Close tab?")
	f.shows(true, "Unsaved changes will be lost.")
	f.press("esc")
	f.gone(id, false)
	f.closes(id)
	f.press("enter") // which agrees to it, so nothing asks again
	f.gone(id, true)
	if f.model.pop != nil || f.model.unsaved("") != WorkNone {
		t.Error("the work stays after it was given up")
	}

	// A draft on its way is waited for after the tab is gone.
	a, id := f.open(WorkPending)
	f.closes(id)
	f.shows(true, "kept as a draft")
	f.press("enter")
	f.gone(id, true)
	if a.stored == 0 || f.model.unsaved("") != WorkPending {
		t.Error("the draft is not waited for")
	}
	a.work = WorkStored
	f.settle()
	if f.model.unsaved("") != WorkNone || f.model.pop != nil {
		t.Error("the kept draft holds on")
	}
}

func TestClosingATabThatNeverAsks(t *testing.T) {
	f := startClosing(t)
	never := config.DefaultTabs()
	never.ConfirmClose = config.ConfirmNever
	f.model.side.Tabs = func() config.Tabs { return never }
	_, id := f.open(WorkStored)
	f.closes(id)
	f.gone(id, true)
	a, id := f.open(WorkAtRisk)
	f.closes(id)
	f.asks("Close tab?")
	f.gone(id, false)
	f.press("esc")
	a.work = WorkPending // and then refused
	f.closes(id)
	f.gone(id, true)
	a.work = WorkAtRisk
	f.settle()
	f.asks("Files was closed")
}

// closedElsewhere has a tab with git and a message in it closed by another client or a command, which asks nobody here.
func closedElsewhere(t *testing.T, group bool, work Work, close func(*state.Session, state.ID)) (*fixture, *[]*workArea, *state.Tab) {
	f := start(t, wide, 20, grouped)
	made := f.each()
	if group {
		f.model.selectTab(f.model.space().Tabs[1].ID)
		f.settle()
	}
	f.opens(state.KindGit)
	_, tab := f.client.Tab()
	(*made)[0].work = work
	f.server.Change(func(s *state.Session) { close(s, tab.ID) })
	f.settle()
	return f, made, tab
}

func closeTab(s *state.Session, id state.ID) { _ = s.CloseTab(id) }

func TestTabClosedElsewhereOpensAgain(t *testing.T) {
	for _, group := range []bool{false, true} {
		t.Run(fmt.Sprintf("in a worktree %t", group), func(t *testing.T) {
			f, made, tab := closedElsewhere(t, group, WorkAtRisk, closeTab)
			f.asks("Git was closed")
			f.press("enter")
			_, now := f.client.Tab()
			if len(*made) != 1 || now.Kind != state.KindGit || now.Group != tab.Group || (*made)[0].place.Tab != now.ID {
				t.Errorf("%d areas, now %+v", len(*made), now)
			}
			if f.model.unsaved(now.ID) != WorkAtRisk || len(f.model.areas.left) != 0 {
				t.Error("the work is not in the new tab")
			}
		})
	}
}

func TestSpaceClosedElsewhereOpensAgain(t *testing.T) {
	f, made, tab := closedElsewhere(t, false, WorkAtRisk, func(s *state.Session, id state.ID) {
		sp, _, _ := s.FindTab(id)
		_ = s.CloseSpace(sp.ID)
	})
	f.asks("Git was closed")
	f.press("enter")
	sp, now := f.client.Tab()
	if now.Kind != state.KindGit || now.ID == tab.ID || sp.Name != "work" || (*made)[0].place != (AreaShown{sp.ID, now.ID}) {
		t.Errorf("now %+v in %q, the area is of %+v", now, sp.Name, (*made)[0].place)
	}
}

func TestTabClosedElsewhereIsAskedAboutOnce(t *testing.T) {
	f, _, _ := closedElsewhere(t, false, WorkAtRisk, closeTab)
	f.press("esc") // decides nothing
	if f.model.pop != nil || f.model.unsaved("") != WorkAtRisk {
		t.Fatal("the work is lost without a word, or asked about again at once")
	}
	f.press("ctrl+b", "q")
	f.asks("Detach?")
	f.press("esc")
	f.model.selectTab(f.model.space().Tabs[0].ID)
	f.settle()
	f.opens(state.KindGit) // the tab for the same folder goes on with it
	if len(f.model.areas.left) != 0 || f.model.unsaved("") != WorkAtRisk {
		t.Error("the work is not back")
	}
	_, tab := f.client.Tab()
	f.server.Change(func(s *state.Session) { closeTab(s, tab.ID) })
	f.settle()
	f.press("tab", "enter")
	if f.model.unsaved("") != WorkNone || f.model.pop != nil {
		t.Error("discarding keeps it")
	}
}

func TestTabClosedElsewhereWithADraft(t *testing.T) {
	f, _, _ := closedElsewhere(t, false, WorkStored, closeTab)
	if f.model.pop != nil || !strings.Contains(f.model.hint.text, "kept as a draft") {
		t.Errorf("hint %q", f.model.hint.text)
	}
}

func TestClosingASpaceKeepsTheWorkOfItsTabs(t *testing.T) {
	f := start(t, wide, 20, grouped)
	made := f.each()
	f.opens(state.KindFiles)
	id := f.model.space().ID
	(*made)[0].work = WorkAtRisk
	if f.model.unsaved(f.space("docs").ID) != WorkNone {
		t.Error("another space has the work")
	}
	f.model.askCloseSpace(id)
	f.asks("Close space?")
	f.shows(true, "Unsaved changes will be lost.")
	f.press("esc")
	(*made)[0].work = WorkPending
	f.model.askCloseSpace(id)
	f.press("enter")
	if f.model.spaceByID(id) != nil || f.model.unsaved("") != WorkPending {
		t.Error("the draft is not waited for")
	}
	(*made)[0].work = WorkAtRisk // the server refused it
	f.settle()
	f.asks("Files was closed")
}

func TestOlderSessionHasNoSuchTabs(t *testing.T) {
	f := startSide(t, wide, 20, &Sidebar{Narrow: func() int { return 0 }}, onePane, proto.CapTabKinds)
	f.each()
	f.on("area:files")
	f.settle()
	f.asks(outdatedTitle)
	f.shows(true, "A Files tab needs")
	f.want()
}

// Tabs that are there when the interface starts show their content where they are.
func TestAreasOfASavedSession(t *testing.T) {
	f := start(t, 100, 20, besideFiles)
	made := f.each()
	var ids []state.ID
	f.server.Change(func(s *state.Session) {
		for _, kind := range []state.Kind{state.KindGit, state.KindFiles} {
			ids = append(ids, s.Spaces[0].Showing(kind, "").ID)
			_ = s.SelectTab("c1", ids[len(ids)-1])
		}
	})
	f.settle()
	if len(*made) != 2 {
		t.Fatalf("%d areas", len(*made))
	}
	for i, a := range *made {
		f.took(&a.testArea, "shown")
		if !slices.Contains(ids, a.place.Tab) {
			t.Errorf("area %d is of %+v", i, a.place)
		}
	}
	f.mustHave(true, "areabody:"+string(ids[0]), "areabody:"+string(ids[1]))
}

// A tab goes on with the next connection, with what is not saved.
func TestAreaOutlivesTheConnection(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := fleetWith(t, true, "one")
		f.goTo("one")
		area := f.opened()
		area.work = WorkAtRisk
		area.take()
		f.refuse["one"] = errors.New("no route")
		f.servers["one"].Close()
		f.settle()
		if !f.model.away() || f.model.unsaved("") != WorkAtRisk {
			t.Fatal("the work went with the connection")
		}
		delete(f.refuse, "one")
		f.pass(3 * time.Second)
		if f.model.away() || len(f.areas) != 1 || area.client != f.model.client.Client || f.model.pop != nil {
			t.Fatalf("%d areas", len(f.areas))
		}
		if a := f.model.activeArea(); a == nil || a.Area != Area(area) || !slices.Contains(area.take(), "shown") {
			t.Error("the tab does not show again")
		}
		f.send(does(func(m *Model) { m.showMachine(machines.Own, destination{}) }))
		f.settle()
		f.asks("Switch?")
	})
}

// What is about a terminal goes to the one used last in the space.
func TestTerminalActionsFromAnArea(t *testing.T) {
	f := start(t, wide, 20, onePane)
	made := f.each()
	pane := f.client.Focused()
	f.opens(state.KindFiles)
	f.requests()
	f.model.do("copy_mode")
	f.want(target2(api.MethodPaneFocus, pane), fmt.Sprintf(`pane.copy_mode {"pane":%q,"do":"start"}`, pane))
	f.press("esc")

	f.opens(state.KindFiles)
	f.requests()
	a := f.model.activeArea()
	choices := areaHost{f.model, a}.PathChoices(api.FilesAt{Space: a.tab, Path: "x"})
	if i := slices.IndexFunc(choices, func(c Choice) bool { return c.Label == "Insert path into shell" }); i < 0 {
		t.Errorf("choices %+v", choices)
	}
	f.model.insertPath(f.client.Terminal(), "/work/x")
	f.want(target2(api.MethodPaneFocus, pane), fmt.Sprintf(`pane.paste {"pane":%q,"text":"/work/x","path":true}`, pane))
	if f.client.Focused() != pane {
		t.Error("the terminal does not show")
	}

	f.opens(state.KindFiles)
	(*made)[0].take()
	f.server.Change(func(s *state.Session) { _ = s.ClosePane(pane) })
	f.settle()
	f.model.do("copy_mode")
	f.settle()
	if !strings.Contains(f.model.hint.text, "no terminal") {
		t.Errorf("hint %q", f.model.hint.text)
	}
}

func TestStatusLineIsAboutTheTab(t *testing.T) {
	f := start(t, 120, 12, onePane)
	f.each()
	f.model.home = "/home/ann"
	f.opens(state.KindFiles)
	f.stand(statusStands["dirty"])
	if row := f.statusRow(); !strings.Contains(row, "⎇ main") || !strings.Contains(row, "~/repos/shop-api") {
		t.Errorf("got %q", row)
	}
}

func TestGoToATabWithoutATerminal(t *testing.T) {
	f := start(t, wide, 20, grouped)
	f.each()
	f.opens(state.KindFiles)
	_, tab := f.client.Tab()
	f.model.selectTab(f.model.space().Tabs[0].ID)
	f.settle()
	f.model.do("goto")
	f.settle()
	f.typeText("files")
	f.settle()
	f.press("enter")
	if _, now := f.client.Tab(); now.ID != tab.ID {
		t.Errorf("shown is %+v", now)
	}
}
