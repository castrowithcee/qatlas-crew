package ui

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// isLarge checks the size of the view with the keyboard, by what shows.
func (f *fixture) isLarge(want bool) {
	f.t.Helper()
	f.settle()
	l := f.model.layout()
	if got := l.covered && l.edge.Width == 0; got != want || f.model.large() != want {
		f.t.Errorf("full width: %t, want %t", got, want)
	}
}

func TestFullWidthAndBack(t *testing.T) {
	for _, name := range []string{"1", "2", "2_below", "4"} {
		f := startGroups(t, 160, 24, name)
		f.on("area:files")
		f.on("area:git")
		f.settle()
		f.server.Requests()
		at, stack := f.toolbar(), f.client.Stack()

		f.on("viewsize")
		f.isLarge(true)
		f.want() // no program gets another size
		if now := f.toolbar(); !slices.Equal(now, at) {
			t.Errorf("%s: the buttons went from %v to %v", name, at, now)
		}
		if body := f.docked("areabody:git"); body != (Rect{left, 2, 160 - left, 21}) {
			t.Errorf("%s: the view is at %+v", name, body)
		}
		for _, tab := range f.model.space().Tabs {
			f.mustHave(true, "tab:"+string(tab.ID))
			f.mustHave(false, "close:"+string(tab.ID))
		}
		f.snapshot("large_" + name)
		f.on("view:files")
		f.isLarge(true)
		f.on("area:git")
		f.isLarge(true)

		f.on("viewsize")
		f.isLarge(false)
		f.want()
		if now := f.toolbar(); f.shownKind() != state.KindGit || !slices.Equal(now, at) || f.client.Stack() != stack {
			t.Errorf("%s: %s has the keyboard, the buttons are at %v", name, f.shownKind(), now)
		}

		// Every tab leads back, also that of another group.
		for _, tab := range f.model.space().Tabs {
			f.on("area:git") // which is in front, so it closes
			f.on("area:git")
			f.on("viewsize")
			f.isLarge(true)
			f.on("tab:" + string(tab.ID))
			f.isLarge(false)
			f.isOpen(state.KindFiles, state.KindGit)
			if tabOf(f) != tab.ID || f.shownKind() != state.KindTerminal {
				t.Errorf("%s: %s shows, want %s", name, tabOf(f), tab.ID)
			}
		}
	}
}

func TestTheProgramsWrapOnlyForWhatShows(t *testing.T) {
	f, _, _ := withAreas(t, 160, 12)
	f.on("area:files")
	f.want(resize(89, 10))
	f.on("viewsize")
	f.want()
	f.on("viewclose:files") // to the terminal alone
	f.want(resize(134, 10))

	// It opens in full width again, for which the terminal behind it keeps its size.
	f.on("area:files")
	f.isLarge(true)
	f.want()
	f.on("area:git")
	f.isLarge(true)
	f.on("viewclose:git")
	f.on("viewclose:files")
	f.isLarge(false)
	f.want()

	f.on("area:files")
	f.press("esc")
	f.isLarge(false)
	f.want(resize(89, 10))
	f.model.do(actFullWidth)
	f.isLarge(true)
	f.on("viewsize")
	f.want()
	f.on("viewsize")
	f.send(tea.WindowSizeMsg{Width: 150, Height: 14})
	f.want(resize(82, 12))
	f.on("viewsize")
	f.want()
}

func TestAViewOpensInTheSizeItHadInTheSpace(t *testing.T) {
	file := filepath.Join(t.TempDir(), "client.json")
	f := startSide(t, 160, 14, savedSidebar(t, file), spacesNamed("api", "web"))
	f.offer(&testArea{title: "Files"}, &testArea{title: "Git"})
	in := func(f *fixture, name string) {
		t.Helper()
		f.model.openSpace(f.model.machine.now.ID, f.space(name).ID)
		f.settle()
	}
	opens := func(f *fixture, kind state.Kind, large bool) {
		t.Helper()
		f.on("area:" + string(kind))
		f.isLarge(large)
		f.on("viewclose:" + string(kind))
	}
	in(f, "api")
	f.on("area:git")
	f.on("viewsize")
	f.on("viewclose:git")
	opens(f, state.KindGit, true)
	opens(f, state.KindFiles, false)
	in(f, "web")
	opens(f, state.KindGit, false)
	in(f, "api")

	// Another space comes into sight with the terminal.
	f.on("area:git")
	in(f, "web")
	f.isLarge(false)
	if f.shownKind() != state.KindTerminal {
		t.Errorf("%s shows", f.shownKind())
	}
	f.isOpen(state.KindGit)
	f.on("viewclose:git")

	// The next client knows it.
	g := startSide(t, 160, 14, savedSidebar(t, file), spacesNamed("api", "web"))
	g.offer(&testArea{title: "Files"}, &testArea{title: "Git"})
	in(g, "web")
	opens(g, state.KindGit, false)
	in(g, "api")
	g.on("area:git")
	g.isLarge(true)
	g.on("viewsize")
	g.on("viewclose:git")
	opens(g, state.KindGit, false)
	if got := savedSidebar(t, file).Dock.Large; len(got) != 0 {
		t.Errorf("left are %v", got)
	}
}

func TestSizesOfGoneSpacesAreForgotten(t *testing.T) {
	file := filepath.Join(t.TempDir(), "client.json")
	f := startSide(t, 160, 14, savedSidebar(t, file), spacesNamed("api", "web"))
	api, web := f.space("api").ID, f.space("web").ID
	f.model.side.Dock.setLarge(api, state.KindGit, true)
	f.model.side.Dock.setLarge(web, state.KindGit, true)
	f.model.side.Dock.setLarge("devbox/"+api, state.KindGit, true) // of a machine that this client does not know
	f.model.side.save()
	f.server.Change(func(s *state.Session) { _ = s.CloseSpace(api) })
	f.settle()
	got := savedSidebar(t, file).Dock.Large
	if len(got) != 2 || got[api] != nil || got[web] == nil {
		t.Errorf("known are %v", got)
	}
}

// What comes up in a tab shows, with the view beside it.
func TestNewTabsShowInPlaceOfFullWidth(t *testing.T) {
	f := startGroups(t, 160, 20, "2")
	f.each()
	large := func() {
		t.Helper()
		f.opens(state.KindFiles)
		if !f.model.large() {
			f.on("viewsize")
		}
		f.isLarge(true)
	}
	for name, act := range map[string]func(){
		"file": func() {
			areaHost{f.model, f.model.activeArea()}.OpenFile(api.FilesAt{Root: "/work", Path: "main.go"}, FileSpot{})
		},
		"new tab": func() {
			f.on("new:")
			f.press("enter")
		},
		"split":  func() { f.model.do(actSplitRight) },
		"next":   func() { f.model.do(actNextTab) },
		"agent":  func() { f.model.goToPane(f.client.Focused()) },
		"group":  func() { f.model.do("focus_pane_left") },
		"cycle":  func() { f.model.do("cycle_area"); f.model.do("cycle_area") },
		"copy":   func() { f.model.do("copy_mode") },
		"screen": func() { f.model.do("fullscreen"); f.settle(); f.model.do("fullscreen") },
	} {
		large()
		act()
		f.isLarge(false)
		if f.shownKind() == state.KindFiles || !f.model.side.Dock.holds(state.KindFiles) {
			t.Errorf("%s: %s has the keyboard", name, f.shownKind())
		}
		f.press("esc")
	}
	large()
	f.on("new:")
	f.press("esc") // nothing has come
	f.isLarge(true)
	f.model.do("close_tab") // the view beside it takes its place
	f.isLarge(true)
	f.model.do("close_tab")
	f.model.do("close_tab")
	f.isLarge(false)
	f.isOpen()
}

func TestFullWidthWithoutRoomForBoth(t *testing.T) {
	f, _, _ := withAreas(t, 160, 12)
	f.on("area:files")
	f.on("viewsize")
	f.send(tea.WindowSizeMsg{Width: 80, Height: 12})
	f.settle()
	f.mustHave(false, f.ownSurface("viewsize"))
	f.mustHave(true, "areabody:files", "viewclose:files")
	f.model.do(actFullWidth)
	f.settle()
	f.mustHave(false, "areabody:files")
	f.model.do(actFullWidth)
	f.settle()
	f.mustHave(true, "areabody:files")

	// Closed there, it keeps the size it had with room.
	f.on("viewclose:files")
	f.send(tea.WindowSizeMsg{Width: 160, Height: 12})
	f.on("area:files")
	f.isLarge(false)

	n := startNarrow(t, 40, 20, onePane)
	n.offer(&testArea{title: "Files"})
	n.model.openArea(state.KindFiles)
	n.model.do(actFullWidth)
	n.settle()
	if n.model.large() || n.shownKind() != state.KindFiles {
		t.Error("the narrow view has a full width")
	}
}

func TestFullWidthInTheListOfActions(t *testing.T) {
	f, _, _ := withAreas(t, 160, 40)
	f.model.do(actFullWidth) // there is nothing to show
	f.isLarge(false)
	f.on("area:files")
	here := func(want string) {
		t.Helper()
		f.settle()
		var got []string
		for _, c := range f.model.listedCommands(f.model.commandScope(), nil) {
			if c.id == "do:"+actFullWidth {
				got = append(got, c.group+" "+c.name)
			}
		}
		if !slices.Equal(got, []string{"Here " + want}) {
			t.Errorf("listed are %q, want %q", got, want)
		}
	}
	here("Full width")
	f.on("viewsize")
	here("With terminal")
	f.press("ctrl+b")
	f.typeText("full wi")
	f.press("enter")
	f.isLarge(false)
	f.readKeys("format: 1\nkeys:\n  full_width: [ctrl+t, prefix+w]\n")
	f.press("esc", "ctrl+t")
	f.isLarge(true)
	f.press("ctrl+b", "w")
	f.isLarge(false)
}

// Every id is there on both machines.
func TestSizesAreKeptForEachMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "devbox")
		f.send(tea.WindowSizeMsg{Width: 160, Height: 24})
		f.settle()
		size := func() bool {
			t.Helper()
			f.opened()
			large := f.model.large()
			f.on("viewclose:files")
			f.settle()
			return large
		}
		f.opened()
		f.on("viewsize")
		f.on("viewclose:files")
		if !size() {
			t.Error("it opens small where it was closed in full width")
		}
		f.goTo("devbox")
		if size() {
			t.Error("another machine took over the size")
		}
		f.goTo("")
		if !size() || len(f.model.side.Dock.Large) != 1 {
			t.Errorf("back it knows %v", f.model.side.Dock.Large)
		}
		f.model.side.Dock.setLarge("gone/"+spaceID, state.KindGit, true)
		f.model.side.Dock.setLarge(state.ID(f.key("devbox", spaceID)), state.KindGit, true)
		f.lose("devbox", errors.New("no way"))
		if got := f.model.side.Dock.Large; len(got) != 2 || got[state.ID(f.key("devbox", spaceID))] == nil {
			t.Errorf("of the machines there are, one out of reach, it knows %v", got)
		}
	})
}

func TestDraggingInTheRowOverAViewDoesNothing(t *testing.T) {
	f := startGroups(t, 160, 20, "2")
	f.on("area:files")
	f.on("viewsize")
	f.settle()
	f.server.Requests()
	last := f.model.space().Tabs[2].ID
	x, y := f.find("tab:" + string(last))
	f.drag(x, y, [2]int{x - 9, y}, [2]int{x - 18, y})
	f.want()
	f.drag(x, y, [2]int{x, y + 5}, [2]int{x, y + 9})
	f.want()
	f.isLarge(true)
}

// The line that stays under an agent takes no room of its own while the agent does not show.
func TestTheLineOfThePromptStaysBehindAView(t *testing.T) {
	f := alwaysOpen(t, 160, 20, sideBySide)
	f.offer(&testArea{title: "Files"})
	f.on("area:files")
	f.settle()
	f.server.Requests()
	f.on("viewsize")
	f.want()
	f.on("viewsize")
	f.want()
}

func TestTheRowOverAViewScrolls(t *testing.T) {
	f := start(t, 120, 20, func(s *state.Session) {
		inGroups("2")(s)
		for range 20 {
			_, _ = s.NewTabIn(s.Spaces[0].Tabs[0].Stack, "", "")
		}
	})
	f.offer(&testArea{title: "Files"})
	f.on("area:files")
	f.on("viewsize")
	f.settle()
	tabs := f.model.space().Tabs
	first, last := "tab:"+string(tabs[0].ID), "tab:"+string(tabs[len(tabs)-1].ID)
	f.on("prev:") // to where the row begins
	for range tabs {
		f.on("prev:")
	}
	f.mustHave(true, first)
	f.mustHave(false, last)
	for range tabs {
		f.on("next:")
	}
	f.mustHave(false, first)
	f.isLarge(true)
	f.on(last)
	f.isLarge(false)
	if tabOf(f) != tabs[len(tabs)-1].ID {
		t.Errorf("%s shows", tabOf(f))
	}
}
