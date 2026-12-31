package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// toured is the wide view with Files and Git on offer.
func toured(t *testing.T, width, height int) *fixture {
	t.Helper()
	f := start(t, width, height, crowded)
	f.offer(&testArea{title: "Files"}, &testArea{title: "Git"})
	f.settle()
	return f
}

// around is the rectangle around the surfaces with these IDs, or prefixes ending in ":".
func (f *fixture) around(ids ...string) (at Rect) {
	f.t.Helper()
	for _, s := range f.model.router.surfaces {
		if !slices.ContainsFunc(ids, func(id string) bool {
			return s.ID == id || strings.HasSuffix(id, ":") && strings.HasPrefix(s.ID, id)
		}) {
			continue
		}
		if at.Width == 0 {
			at = s.Rect
		} else {
			at = union(at, s.Rect)
		}
	}
	if at.Width == 0 {
		f.t.Fatalf("no surface of %q", ids)
	}
	return at
}

var tourPlaces = []struct {
	title string
	ids   []string
}{
	{"Everything about Crew", []string{"menu"}},
	{"Your work", []string{"spacestab", "agentstab"}},
	{"Tabs", []string{"row:"}},
	{"Overview, Files and Git", []string{"area:overview", "area:files", "area:git"}},
	{"All files", []string{"files"}},
	{"Search for anything", []string{"actions"}},
}

// stands checks that the tour is at the stop with that number and marks its real place, clear of its window.
func (f *fixture) stands(stop int, count string) {
	f.t.Helper()
	f.settle()
	w := f.model.tourWindow(f.model.router.surfaces)
	want := tourPlaces[stop]
	if !w.found || w.stop.title != want.title || w.count != count {
		f.t.Fatalf("at %q %s, want %q %s", w.stop.title, w.count, want.title, count)
	}
	if at := f.around(want.ids...); w.stop.hole != at {
		f.t.Errorf("%s marks %+v, its place is %+v", want.title, w.stop.hole, at)
	}
	b, h := w.box, w.stop.hole
	if b.X < 0 || b.Y < 0 || b.X+b.Width > f.model.width || b.Y+b.Height > f.model.height {
		f.t.Errorf("%s: the window %+v leaves the screen", want.title, b)
	}
	if b.X < h.X+h.Width && h.X < b.X+b.Width && b.Y < h.Y+h.Height && h.Y < b.Y+b.Height {
		f.t.Errorf("%s: the window %+v covers %+v", want.title, b, h)
	}
	screen := uv.NewScreenBuffer(f.model.width, f.model.height)
	screen.Method = f.model.method
	uv.NewStyledString(f.model.View().Content).Draw(screen, screen.Bounds())
	if cell := screen.CellAt(h.X, h.Y); cell == nil || cell.Style.Attrs&uv.AttrReverse == 0 {
		f.t.Errorf("%s: its place does not stand out without colors: %v", want.title, cell)
	}
}

func TestTourByMouse(t *testing.T) {
	f := toured(t, wide, 24)
	f.model.startTour()
	f.stands(0, "1 of 6")
	f.mustHave(false, "tour:back")
	f.snapshot("tour")
	for i := 1; i < len(tourPlaces); i++ {
		f.on("tour:next")
		f.stands(i, string(rune('1'+i))+" of 6")
	}
	f.on("tour:back")
	f.stands(4, "5 of 6")
	f.on("tour:next")
	f.requests()
	f.tap(f.around("menu").X, 0) // the shield keeps the mouse off the menu
	f.asks("")
	f.on("tour:next")
	if f.model.tour.on {
		t.Error("Done does not end the tour")
	}
	f.model.startTour()
	f.on("tour:skip")
	if f.model.tour.on || f.has("tourshield") {
		t.Error("Skip does not end the tour")
	}
}

func TestTourByKeys(t *testing.T) {
	f := toured(t, wide, 24)
	f.requests()
	f.model.startTour()
	f.press("left")
	f.stands(0, "1 of 6")
	f.press("right")
	f.press("enter")
	f.stands(2, "3 of 6")
	f.press("left")
	f.stands(1, "2 of 6")
	f.press("ctrl+space")
	f.typeText("x")
	f.send(tea.PasteMsg{Content: "text"})
	f.asks("")
	if got := f.requests(); len(got) != 0 {
		t.Errorf("keys reach the program: %q", got)
	}
	f.press("esc")
	if f.model.tour.on {
		t.Error("esc does not end the tour")
	}
}

func TestTourEndsFullScreenAndOpensTheSidebar(t *testing.T) {
	f := toured(t, wide, 24)
	f.settle()
	before := f.text()
	f.model.startTour()
	f.press("esc")
	f.settle()
	if got := f.text(); got != before {
		t.Errorf("the screen after the tour:\n%s\nbefore:\n%s", got, before)
	}
	f.model.toggleSide()
	f.model.toggleFull()
	f.model.startTour()
	f.stands(0, "1 of 6")
	if f.model.full || f.model.side.Hidden {
		t.Errorf("full %t, collapsed %t", f.model.full, f.model.side.Hidden)
	}
	if folded := f.model.side.Folded; folded == nil || !*folded {
		t.Error("the saved choice of the sidebar changed")
	}
}

func TestTourSkipsWhatIsNotThere(t *testing.T) {
	f := start(t, wide, 24, crowded) // no views on offer
	f.model.startTour()
	f.stands(0, "1 of 5")
	f.press("right", "right")
	f.stands(2, "3 of 5")
	f.press("right")
	f.stands(4, "4 of 5")
	f.press("left")
	f.stands(2, "3 of 5")
}

func TestTourWithoutMouseCapture(t *testing.T) {
	f := toured(t, wide, 24)
	withMouse(f, func(m *config.Mouse) { m.Capture = false })
	f.model.startTour()
	f.stands(1, "1 of 3") // no button of the menu row shows
	f.press("right")
	f.stands(2, "2 of 3")
	f.press("right")
	f.stands(3, "3 of 3")
	f.press("enter")
	if f.model.tour.on {
		t.Error("the tour goes on")
	}
}

func TestTourFollowsTheSize(t *testing.T) {
	f := toured(t, wide, 24)
	f.model.startTour()
	f.press("right", "right", "right", "right", "right")
	for _, size := range [][2]int{{140, 40}, {60, 12}, {44, 10}, {wide, 24}} {
		f.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		f.settle()
		// In little width parts drop out, the count follows and the stop stays.
		w := f.model.tourWindow(f.model.router.surfaces)
		if w.stop.title != "Search for anything" || w.stop.hole != f.around("actions") || !w.last {
			t.Errorf("at %v: %q %s %+v", size, w.stop.title, w.count, w.stop.hole)
		}
	}
}

func TestTourInASmallWindow(t *testing.T) {
	f := toured(t, 44, 10)
	f.model.startTour()
	for i := range tourPlaces {
		if i == 4 {
			continue
		}
		w := f.model.tourWindow(f.model.router.surfaces)
		if b := w.box; b.X+b.Width > 44 || b.Y+b.Height > 10 || len(w.buttons) < 2 {
			t.Errorf("%s: window %+v with %d buttons", w.stop.title, b, len(w.buttons))
		}
		f.press("right")
		f.settle()
	}
}

func TestTourInTheNarrowView(t *testing.T) {
	f := startNarrow(t, 40, 20, crowded)
	f.model.startTour()
	f.settle()
	w := f.model.tourWindow(f.model.router.surfaces)
	if w.stop.title != "Everything in one place" || w.count != "1 of 1" || w.stop.hole != f.around("switch") {
		t.Errorf("at %q %s %+v", w.stop.title, w.count, w.stop.hole)
	}
	f.mustHave(false, "tour:back")
	f.snapshot("tour_narrow")
	f.on("tour:next")
	if f.model.tour.on {
		t.Error("Done does not end the tour")
	}
}

func TestTourGivesWayToAQuestion(t *testing.T) {
	f := toured(t, wide, 24)
	f.model.startTour()
	f.press("right")
	f.model.show(&dialog{title: "Sure?", buttons: []string{"OK"}})
	f.mustHave(false, "tourshield")
	f.shows(false, "Your work")
	f.press("enter")
	f.asks("")
	f.stands(1, "2 of 6")
}

func TestTourStarts(t *testing.T) {
	for name, begin := range map[string]func(t *testing.T) *fixture{
		"welcome": func(t *testing.T) *fixture {
			f, _ := greeted(t, wide, 24, true, answer(integrationList()))
			f.on("choice:1")
			return f
		},
		"menu": func(t *testing.T) *fixture {
			f := toured(t, wide, 24)
			f.on("menu")
			f.settle()
			f.choose("Take the tour")
			return f
		},
		"actions": func(t *testing.T) *fixture {
			f := toured(t, wide, 24)
			f.press("ctrl+space")
			f.typeText("take the tour")
			f.press("enter")
			return f
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := begin(t)
			f.settle()
			if !f.model.tour.on || f.model.pop != nil {
				t.Fatalf("tour %t, window %T", f.model.tour.on, f.model.pop)
			}
			f.shows(true, "Everything about Crew")
		})
	}
}

func TestTourWithOpenViews(t *testing.T) {
	f := toured(t, wide, 24)
	f.model.openArea(state.KindGit)
	f.settle()
	f.model.startTour()
	f.press("right", "right", "right")
	f.settle()
	w := f.model.tourWindow(f.model.router.surfaces)
	if w.stop.title != "Overview, Files and Git" || w.stop.hole != f.around("view:git", "viewclose:git", "area:") {
		t.Errorf("at %q %s %+v", w.stop.title, w.count, w.stop.hole)
	}
	if f.model.viewWithKeys() != state.KindGit {
		t.Error("the view lost the keyboard")
	}
}
