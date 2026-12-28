package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// docked is where the parts of the second sidebar are, by the IDs of their surfaces.
func (f *fixture) docked(id string) Rect {
	f.t.Helper()
	for _, s := range f.model.router.surfaces {
		if s.ID == id {
			return s.Rect
		}
	}
	f.t.Fatalf("no surface %s", id)
	return Rect{}
}

func (f *fixture) toolbar() (out []Rect) {
	f.t.Helper()
	for _, id := range []string{"area:overview", "area:files", "area:git", "full", "actions"} {
		out = append(out, f.docked(id))
	}
	return out
}

func (f *fixture) isOpen(want ...state.Kind) {
	f.t.Helper()
	var got []state.Kind
	for _, column := range f.model.side.Dock.Columns {
		for _, g := range column {
			got = append(got, g.Views...)
		}
	}
	if !slices.Equal(got, want) {
		f.t.Errorf("open are %v, want %v", got, want)
	}
}

func TestButtonsOpenViewsAndNoTabs(t *testing.T) {
	f := start(t, 160, 20, onePane)
	made := f.each()
	at := f.toolbar()
	all := []state.Kind{state.KindOverview, state.KindFiles, state.KindGit}
	for i, kind := range all {
		f.on("area:" + string(kind))
		f.want(map[bool][]string{true: {resize(89, 18)}}[i == 0]...)
		f.isOpen(all[:i+1]...)
		if f.shownKind() != kind || len(*made) != i+1 {
			t.Errorf("%s shows of %d views", f.shownKind(), len(*made))
		}
		if now := f.toolbar(); !slices.Equal(now, at) {
			t.Errorf("the buttons went from %v to %v", at, now)
		}
	}
	edge, body := f.docked("dockedge"), f.docked("areabody:git")
	if want := (Rect{160 - 44, 2, 44, 17}); body != want || edge != (Rect{115, 1, 1, 18}) {
		t.Errorf("the view is at %+v, want %+v, the line at %+v", body, want, edge)
	}
	f.snapshot("dock_160")

	// A tab brings its view to the front, a click on the button of that one closes it.
	f.on("view:overview")
	f.took(&(*made)[2].testArea, "shown", "hidden")
	f.on("area:overview")
	f.isOpen(state.KindFiles, state.KindGit)
	if f.shownKind() != state.KindFiles {
		t.Errorf("%s follows", f.shownKind())
	}
	f.on("viewclose:files")
	f.on("viewclose:git")
	f.isOpen()
	if f.shownKind() != state.KindTerminal || len(f.model.layout().dock) != 0 {
		t.Error("something is left of the sidebar")
	}
	f.want(resize(134, 18))
	if now := f.toolbar(); !slices.Equal(now, at) || len(f.model.space().Tabs) != 1 || len(*made) != 3 {
		t.Errorf("the buttons are at %v, %d tabs, %d views", now, len(f.model.space().Tabs), len(*made))
	}
}

// No button moves with the sidebar, whatever room the groups and their tabs leave.
func TestToolbarStaysWithTheSecondSidebar(t *testing.T) {
	for name := range groupsOf {
		for _, width := range []int{80, 97, 104, 120, 133, 150, 200} {
			f := startGroups(t, width, 30, name)
			at := func() (out []Surface) {
				for _, s := range f.model.router.surfaces {
					if s.Rect.Y == 0 && f.model.targets[s.ID].stack == "" && f.model.targets[s.ID].kind != onBorder &&
						slices.Contains([]targetKind{onArea, onFull, onStatus, onMenu}, f.model.targets[s.ID].kind) {
						out = append(out, s)
					}
				}
				return out
			}
			before := at()
			for range 2 {
				f.on("area:files")
				f.settle()
				if now := at(); !slices.Equal(now, before) {
					t.Errorf("%s in %d: %+v, before %+v", name, width, now, before)
				}
				if f.model.do(actFullWidth); f.model.fitsBoth() {
					f.isLarge(true)
				}
				if now := at(); !slices.Equal(now, before) {
					t.Errorf("%s in %d in full width: %+v, before %+v", name, width, now, before)
				}
			}
		}
	}
}

func TestSecondSidebarByDragging(t *testing.T) {
	f, _, _ := withAreas(t, 160, 12)
	f.on("area:files")
	f.settle()
	width := func(want int) {
		t.Helper()
		f.settle()
		if got := f.model.dockWidth(); got != want || f.model.room.Cols != 160-left-want {
			t.Errorf("%d columns beside %d, want %d", got, f.model.room.Cols, want)
		}
	}
	width(45)
	f.drag(115, 5, [2]int{105, 5}, [2]int{100, 5})
	width(60)
	f.drag(100, 5, [2]int{30, 5}, [2]int{0, 5})
	width(160 - left - dockBeside)
	f.drag(66, 5, [2]int{150, 5}, [2]int{159, 5})
	width(dockLeast)
	f.tap(130, 5)
	f.tap(130, 5)
	width(45)
	if room := PaneRoom(160, 12, f.model.side.Sidebar); room.Cols != f.model.room.Cols {
		t.Errorf("a client starts with %+v, has %+v", room, f.model.room)
	}
}

// Without room for both the terminals keep theirs, and the view with the keyboard shows in their place.
func TestSecondSidebarWithoutRoom(t *testing.T) {
	f, files, _ := withAreas(t, 80, 12)
	pane := f.client.Focused()
	f.show(pane, cursorAt(2, 1), "a terminal", "$")
	f.on("area:files")
	f.want()
	f.took(files, "shown")
	if at := f.docked("areabody:files"); at != (Rect{left, 2, 80 - left, 9}) {
		t.Errorf("the view is at %+v", at)
	}
	f.snapshot("dock_covers")
	f.press("esc")
	f.shows(true, "a terminal")
	f.took(files, "key esc")
	f.mustHave(false, "areabody:files")
	f.on("area:files")
	f.took(files, "shown")
	f.on("tab:" + string(tabOf(f)))
	f.shows(true, "a terminal")

	// With more room it stands beside them.
	f.send(tea.WindowSizeMsg{Width: 97, Height: 12})
	f.settle()
	f.mustHave(true, "areabody:files", "dockedge")
	if f.model.room.Cols != 41 {
		t.Errorf("told %+v", f.model.room)
	}
}

func tabOf(f *fixture) state.ID {
	_, tab := f.client.Tab()
	return tab.ID
}

func TestKeyboardBetweenTerminalAndSecondSidebar(t *testing.T) {
	f, files, git := withAreas(t, 200, 20)
	pane := f.client.Focused()
	typed := func(want ...string) {
		t.Helper()
		f.typeText("x")
		f.want(want...)
	}
	f.on("area:files")
	f.on("area:git")
	f.requests()
	files.take()
	git.take()
	typed()
	f.took(git, "key x")
	f.press("esc")
	git.take()
	typed(typedInto(pane))

	f.model.do("focus_pane_right")
	typed()
	f.took(git, "key x")
	f.model.do("focus_pane_left")
	typed(typedInto(pane))
	f.model.do("focus_pane_right")
	f.model.do("last_pane")
	typed(typedInto(pane))

	// The mouse takes it back, also without a click.
	for _, back := range []func(){
		func() { f.tap(f.docked("pane:"+string(pane)).X+1, 3) },
		func() { f.on("tab:" + string(tabOf(f))) },
		func() { f.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: left + 2, Y: 3}) },
	} {
		f.tap(f.docked("areabody:git").X+1, 5)
		f.requests()
		if f.shownKind() != state.KindGit {
			t.Fatal("a click does not give the view the keyboard")
		}
		back()
		f.requests()
		typed(typedInto(pane))
	}

	// Closing goes to the view, not to the tab beside it.
	f.model.do("focus_pane_right")
	f.model.do("close_pane")
	f.want()
	f.isOpen(state.KindFiles)
	f.model.do("close_tab")
	f.want(resize(174, 18))
	f.isOpen()
	typed(typedInto(pane))
}

func typedInto(pane state.ID) string { return typed(pane, "x") }

func TestSecondSidebarFollowsTheFolder(t *testing.T) {
	f := start(t, 160, 20, grouped)
	made := f.each()
	sp, tabs := f.model.space(), f.model.space().Tabs
	f.on("area:git")
	own := (*made)[0]
	own.work = WorkAtRisk
	if own.place != (AreaShown{sp.ID, sp.ID}) {
		t.Errorf("it is about %+v", own.place)
	}
	f.model.selectTab(tabs[1].ID)
	f.settle()
	if len(*made) != 2 || (*made)[1].place != (AreaShown{tabs[1].Group, tabs[1].Group}) {
		t.Fatalf("%d views, the last one of %+v", len(*made), (*made)[1].place)
	}
	f.model.openSpace(f.model.machine.now.ID, f.space("docs").ID)
	f.settle()
	if docs := f.space("docs").ID; len(*made) != 3 || (*made)[2].place != (AreaShown{docs, docs}) {
		t.Fatalf("%d views, the last one of %+v", len(*made), (*made)[2].place)
	}
	own.take()
	f.model.selectTab(tabs[0].ID)
	f.settle()
	f.took(&own.testArea, "shown")
	if len(*made) != 3 || own.work != WorkAtRisk {
		t.Error("the view of before is not back")
	}

	// A worktree that goes takes its view along, not without a word if there is work.
	(*made)[1].work = WorkAtRisk
	f.server.Change(func(s *state.Session) { _ = s.RemoveGroup(sp.ID, tabs[1].Group) })
	f.settle()
	f.asks("Git was closed")
	f.press("tab", "enter")
	if f.model.pop != nil || f.model.unsaved("") != WorkAtRisk || len(f.model.areas.tabs) != 2 {
		t.Errorf("%d views are left", len(f.model.areas.tabs))
	}
}

func TestWorkInAViewOutlivesClosing(t *testing.T) {
	f := start(t, wide+40, 20, grouped)
	made := f.each()
	f.on("area:git")
	f.settle()
	(*made)[0].work = WorkAtRisk
	f.on("viewclose:git")
	if f.model.pop != nil || !strings.Contains(f.model.hint.text, "Unsaved changes in Git are kept") {
		t.Errorf("hint %q", f.model.hint.text)
	}
	f.press("ctrl+b", "q")
	f.asks("Detach?")
	f.press("esc")
	f.model.askCloseSpace(f.model.space().ID)
	f.shows(true, "Unsaved changes will be lost.")
	f.press("esc")
	f.on("area:git")
	if a := f.model.activeArea(); a.Area != Area((*made)[0]) || len(*made) != 1 {
		t.Error("the work is not back")
	}
	f.model.askCloseSpace(f.model.space().ID)
	f.press("enter")
	f.settle()
	if f.model.pop != nil || f.model.unsaved("") != WorkNone {
		t.Error("asked again about what was given up")
	}
}

// Tabs of earlier versions and of commands go on beside the second sidebar.
func TestTabsOfAreasStay(t *testing.T) {
	f := start(t, 160, 20, onePane)
	made := f.each()
	f.opensTab(state.KindFiles)
	tab := tabOf(f)
	f.on("area:files")
	f.settle()
	if len(*made) != 2 || (*made)[0].place.Tab != tab || (*made)[1].place.Tab != f.model.space().ID || tabOf(f) != tab {
		t.Fatalf("%d areas", len(*made))
	}
	f.snapshot("dock_beside_a_tab")
	(*made)[0].take()
	(*made)[1].take()
	f.typeText("x")
	f.press("esc")
	f.typeText("y")
	f.took(&(*made)[1].testArea, "key x", "key esc")
	f.took(&(*made)[0].testArea, "key y")
	f.closes(tab)
	if f.shownKind() != state.KindTerminal {
		t.Errorf("%s shows", f.shownKind())
	}
	f.isOpen(state.KindFiles)
}

func TestFileFromTheSecondSidebarTakesTheKeyboard(t *testing.T) {
	f := start(t, 160, 20, onePane)
	f.each()
	for range 2 { // the second time its tab is the active one already
		f.opens(state.KindFiles)
		areaHost{f.model, f.model.activeArea()}.OpenFile(api.FilesAt{Root: "/work", Path: "main.go"}, FileSpot{})
		f.settle()
		if f.shownKind() != state.KindFile || len(f.model.space().Tabs) != 2 {
			t.Errorf("%q has the keyboard", f.shownKind())
		}
		f.isOpen(state.KindFiles)
	}
}

// Every client has a second sidebar of its own.
func TestClientsHaveTheirOwnSecondSidebar(t *testing.T) {
	a, _, _ := withAreas(t, 160, 12)
	b, _, _ := withAreas(t, 160, 12)
	a.on("area:files")
	a.want(resize(89, 10))
	b.on("area:git")
	b.on("dockedge")
	b.drag(115, 5, [2]int{105, 5}, [2]int{100, 5})
	a.isOpen(state.KindFiles)
	b.isOpen(state.KindGit)
	if a.model.dockWidth() == b.model.dockWidth() || len(a.model.space().Tabs) != 1 || len(b.model.space().Tabs) != 1 {
		t.Errorf("%d and %d columns", a.model.dockWidth(), b.model.dockWidth())
	}
}

func TestFullScreenHidesTheSecondSidebar(t *testing.T) {
	f, files, _ := withAreas(t, 160, 12)
	pane := f.client.Focused()
	f.on("area:files")
	f.model.do("fullscreen")
	f.requests()
	f.took(files, "shown")
	if len(f.model.layout().dock) != 0 || f.model.room.Cols != 160 {
		t.Errorf("told %+v", f.model.room)
	}
	f.typeText("x")
	f.want(typedInto(pane))
	f.model.do("fullscreen")
	f.settle()
	f.mustHave(true, "areabody:files")
	if f.shownKind() != state.KindTerminal {
		t.Error("the view took the keyboard")
	}
}

// What the narrow view shows stays in sight once there is more room.
func TestViewOfTheNarrowViewGoesOnBeside(t *testing.T) {
	f := startNarrow(t, 40, 20, onePane)
	files := &testArea{title: "Files"}
	f.offer(files)
	f.model.openArea(state.KindFiles)
	f.settle()
	f.isOpen()
	f.shows(true, "‹ Terminal")
	if n := len(f.model.space().Tabs); n != 1 {
		t.Errorf("%d tabs", n)
	}
	f.send(tea.WindowSizeMsg{Width: 160, Height: 20})
	f.settle()
	f.isOpen(state.KindFiles)
	if f.shownKind() != state.KindFiles {
		t.Error("the files are gone")
	}
}
