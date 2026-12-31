package ui

import (
	"slices"
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
)

func (f *fleet) resizes(width, height int) {
	f.t.Helper()
	f.send(tea.WindowSizeMsg{Width: width, Height: height})
	f.settle()
}

// inNarrowWindow is a fleet of a narrow terminal with the Files window, which the switcher has opened.
func inNarrowWindow(t *testing.T, width int, targets ...string) *fleet {
	t.Helper()
	f := newFleet(t, targets...)
	f.withHomes()
	f.resizes(width, 24)
	f.walks("do:" + actAllFiles)
	f.shown("", "/home/me")
	return f
}

// walks taps a line of the switcher, which it opens first.
func (f *fleet) walks(id string) {
	f.t.Helper()
	f.clickOn("switch")
	for i := 0; !f.fixture.has("sw:"+id) && i < 60; i++ {
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 5, Y: 8})
	}
	f.clickOn("sw:" + id)
}

// place chooses a line of the menu with the places.
func (f *fleet) place(label string) {
	f.t.Helper()
	f.clickOn("filesplaces")
	f.choose(label)
	f.settle()
}

func TestTheFilesWindowByTapping(t *testing.T) {
	for _, width := range []int{39, 64} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f := inNarrowWindow(t, width, "one", "two")
				f.agent("one", api.AgentBlocked)
				f.place("one")
				f.shown("one", "/home/me")
				f.goes("/srv/app")
				f.goes("/etc")
				f.snapshot("files_phone_" + strconv.Itoa(width))
				f.clickOn("filesplaces")
				f.wantEntries("this machine", "one", "two", "Home", "Downloads", wholeDisk, trashTitle, "etc", "app")
				f.snapshot("files_phone_places_" + strconv.Itoa(width))
				f.types("esc")

				f.place("Downloads")
				f.shown("one", "/home/me/Downloads")
				f.place(wholeDisk)
				f.shown("one", "/")
				f.place("Home")
				f.shown("one", "/home/me")
				f.place("app")
				f.shown("one", "/srv/app")
				f.place("two")
				f.shown("two", "/home/me")
				f.place(trashTitle)
				f.asks("Trash on two")
				f.types("esc")

				f.clickOn("filesnew")
				f.goes("/srv/web")
				before := f.tabFolders()
				f.clickOn("filesback")
				if f.model.inFiles() || !f.fixture.has("switch") {
					t.Fatalf("no way back to the space\n%s", f.screen())
				}
				f.walks("do:" + actAllFiles)
				f.shown("two", "/srv/web")
				if got := f.tabFolders(); !slices.Equal(got, before) || len(got) != 2 {
					t.Errorf("tabs %q, before %q", got, before)
				}
			})
		})
	}
}

func TestTurningThePhoneKeepsTheFilesWindow(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t)
		f.goes("/srv/app")
		f.clickOn("filesnew")
		f.goes("/srv/web")
		before := f.tabFolders()
		for _, width := range []int{39, wide, 64, 65} {
			f.resizes(width, 24)
			f.shown("one", "/srv/web")
			if got := f.tabFolders(); !slices.Equal(got, before) {
				t.Errorf("tabs %q at %d, before %q", got, width, before)
			}
			narrow := width <= 64
			if f.fixture.has("filesback") != narrow || f.fixture.has("place:back") == narrow {
				t.Errorf("the ways back at %d\n%s", width, f.screen())
			}
		}
	})
}

func TestWaysOutOfTheNarrowFilesWindow(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inNarrowWindow(t, 40)
		f.clickOn("switch")
		for _, id := range []string{"sw:menu:Pane", "sw:menu:Group"} {
			for range 30 {
				f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 5, Y: 8})
				if f.fixture.has(id) {
					t.Fatalf("%s is about what the window hides", id)
				}
			}
		}
		f.types("esc")
		_, tab := f.model.client.Tab()
		f.walks("tab:" + string(tab.ID))
		if f.model.inFiles() {
			t.Error("the window is over the tab")
		}
		f.walks("do:" + actAllFiles)
		f.walks("newtab")
		if f.model.inFiles() {
			t.Error("the window is over the new tab")
		}
		if f.model.machine.now.ID != machines.Own || f.model.terminal() == "" {
			t.Error("not back at the terminal")
		}
	})
}

func TestTheNarrowFilesWindowInFewCells(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inNarrowWindow(t, 40)
		for _, size := range [][2]int{{20, 8}, {12, 5}, {8, 3}, {3, 2}, {1, 1}} {
			f.resizes(size[0], size[1])
			_ = f.screen()
			if size[1] > 2 && !f.fixture.has("filesback") {
				t.Errorf("no way back at %v", size)
			}
		}
		f.send(does(func(m *Model) { m.do("fullscreen") }))
		f.resizes(40, 12)
		if !f.fixture.has("filesback") || !f.fixture.has("filesplaces") {
			t.Errorf("full screen hides the ways\n%s", f.screen())
		}
	})
}

func TestFavoritesByTapping(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.withHomes()
		f.model.side.Favorites.File = favoritesFile(t, "favorites:\n  - {host: one, path: ~/docs}\n")
		f.resizes(39, 24)
		f.walks("do:" + actAllFiles)
		f.place("docs · one")
		f.shown("one", "/home/me/docs")
	})
}
