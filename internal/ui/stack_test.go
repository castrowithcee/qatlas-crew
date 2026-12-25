package ui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// filler is a testArea that can ask for the whole column.
type filler struct {
	testArea
	whole bool
	only  state.ID // the space whole is about, "" for all
}

func (a *filler) NeedsColumn(sp state.ID) bool { return a.whole && (a.only == "" || a.only == sp) }
func (a *filler) Store() tea.Cmd               { return nil }

func (a *filler) Unsaved(state.ID) Work {
	if a.whole {
		return WorkAtRisk
	}
	return WorkNone
}

// stacked has Files and Git on top of each other beside the panes.
func stacked(t *testing.T) (*fixture, *filler, *testArea) {
	t.Helper()
	return stackedIn(t, onePane)
}

func stackedIn(t *testing.T, setup func(*state.Session)) (*fixture, *filler, *testArea) {
	t.Helper()
	files := &filler{testArea: testArea{title: "Files", available: true}}
	git := &testArea{title: "Git", available: true}
	f := start(t, wide, 24, setup)
	f.model.areas.list = []Area{files, git}
	f.send(wakeMsg{})
	f.on("area:1")
	f.on("beside")
	f.on("stack")
	f.settle()
	return f, files, git
}

func (f *fixture) onScreen(want ...int) {
	f.t.Helper()
	if got := f.model.visibleAreas(); !slices.Equal(got, want) {
		f.t.Errorf("areas on the screen %v, want %v", got, want)
	}
}

func TestStackedAreasTakeInputEach(t *testing.T) {
	f, files, git := stacked(t)
	f.onScreen(2, 1) // Git above Files
	f.took(&files.testArea, "shown")
	f.took(git, "shown")

	x, y := f.find("areabody2") // Git
	f.tap(x+3, y+2)
	f.send(keys("x")...)
	f.send(tea.PasteMsg{Content: "text"})
	f.took(git, "click 3,2", "key x", "paste text")
	f.took(&files.testArea)

	x, y = f.find("areabody")
	f.tap(x+1, y+1)
	f.send(keys("y")...)
	f.took(&files.testArea, "click 1,1", "key y")
	f.took(git)
	if c := f.model.View().Cursor; c == nil || c.X != x+1 || c.Y != y+1 {
		t.Errorf("the cursor is %v, want that of Files", c)
	}

	// The wheel goes to the area under the pointer.
	gx, gy := f.find("areabody2")
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: gx + 1, Y: gy + 1})
	f.took(&files.testArea)

	_, before := f.find("areasplit")
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: gx + 1, Y: before},
		tea.MouseMotionMsg{Button: tea.MouseLeft, X: gx + 1, Y: before + 3},
		tea.MouseReleaseMsg{Button: tea.MouseLeft, X: gx + 1, Y: before + 3})
	if _, after := f.find("areasplit"); after != before+3 {
		t.Errorf("the border is at %d, want %d", after, before+3)
	}
}

func TestStackGivesTheColumnAndReturns(t *testing.T) {
	f, files, git := stacked(t)
	files.take()
	git.take()

	files.whole = true
	f.send(wakeMsg{})
	f.onScreen(1)
	f.took(git)
	files.whole = false
	f.send(wakeMsg{})
	f.onScreen(2, 1)
	f.took(git, "shown")

	// Too low for two, and back. Neither is forgotten.
	f.send(tea.WindowSizeMsg{Width: wide, Height: 12})
	if n := len(f.model.visibleAreas()); n != 1 {
		t.Errorf("%d areas in a low terminal", n)
	}
	f.send(tea.WindowSizeMsg{Width: wide, Height: 24})
	f.onScreen(2, 1)

	// Full screen of the terminals hides both.
	files.take()
	git.take()
	f.model.toggleFull()
	f.send(wakeMsg{})
	f.onScreen()
	f.model.toggleFull()
	f.send(wakeMsg{})
	f.onScreen(2, 1)
	f.took(git, "shown")
	f.took(&files.testArea, "shown")
}

func TestStackCloses(t *testing.T) {
	f, _, _ := stacked(t)
	f.on("area:2") // a name closes its area
	f.onScreen(1)
	f.on("stack")
	f.onScreen(2, 1)
	f.on("stack")
	f.onScreen(1)
	f.on("stack")
	f.on("beside") // full width is one area
	f.onScreen(1)
	f.on("beside")
	f.onScreen(1)
}

func TestStackFollowsTheSpace(t *testing.T) {
	f, files, git := stackedIn(t, func(s *state.Session) {
		s.NewSpace("one", "")
		s.NewSpace("two", "")
	})
	one, two := f.space("one").ID, f.space("two").ID
	f.on("space:" + string(two))
	f.settle()
	files.take()
	git.take()

	// A file is open in the first space only.
	files.whole, files.only = true, one
	f.on("space:" + string(one))
	f.settle()
	f.onScreen(1)
	f.took(&files.testArea, "shown")
	f.took(git)
	f.on("space:" + string(two))
	f.settle()
	f.onScreen(2, 1)
	f.took(&files.testArea, "shown")
	f.took(git, "shown")

	git.available = false
	f.send(wakeMsg{})
	f.onScreen(1)
}

func TestStackInANarrowTerminal(t *testing.T) {
	f, _, _ := stacked(t)
	f.send(tea.WindowSizeMsg{Width: 40, Height: 24})
	if n := len(f.model.visibleAreas()); n != 1 {
		t.Errorf("%d areas in a narrow terminal", n)
	}
	f.send(tea.WindowSizeMsg{Width: wide, Height: 24})
	f.onScreen(2, 1)
}

func TestStackAsksForUnsavedWork(t *testing.T) {
	f, files, _ := stacked(t)
	files.whole = true
	f.send(wakeMsg{})
	f.on("stack")
	f.on("area:2") // hides the open file
	f.onScreen(2)
	f.press("ctrl+b", "q")
	f.asks("Detach?")
}

func TestHoverInTheOtherArea(t *testing.T) {
	f, _, _ := stacked(t)
	f.model.areas.list[1] = &hoverArea{testArea{title: "Git", available: true}}
	x, y := f.find("areabody2")
	f.pointAt(x+3, y+1)
	f.model.View()
	if h := f.model.hot; h.surface != "areabody2" || h.at.X != x+2 || h.at.Y != y+1 {
		t.Errorf("lit %+v", h)
	}
}
