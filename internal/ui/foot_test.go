package ui

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// mousing is a narrow view whose programs all take the mouse.
func mousing(t *testing.T, width, height int) *fixture {
	t.Helper()
	f := startNarrow(t, width, height, panes)
	for _, tile := range f.model.tiles(f.model.layout()) {
		f.show(tile.id, func(s *proto.Screen) { s.Mouse = proto.MouseMotion })
	}
	f.requests()
	return f
}

// mice are the events of the mouse that reached programs.
func (f *fixture) mice() []api.PaneMouse {
	f.t.Helper()
	var out []api.PaneMouse
	for _, r := range f.requests() {
		method, params, _ := strings.Cut(r, " ")
		if method != api.MethodPaneMouse {
			continue
		}
		var m api.PaneMouse
		if err := json.Unmarshal([]byte(params), &m); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, m)
	}
	return out
}

func (f *fixture) open() bool {
	_, ok := f.model.pop.(*switcher)
	return ok
}

func TestEveryCellOfTheButtonOpensTheSwitcher(t *testing.T) {
	f := mousing(t, 40, 12)
	for y := f.model.height - 2; y < f.model.height; y++ {
		for x := range f.model.width {
			f.tap(x, y)
			f.settle()
			if !f.open() {
				t.Fatalf("a tap at %d,%d does not open the switcher", x, y)
			}
			f.clock.advance(2 * DoubleClickWindow)
			f.tap(x, y)
			f.settle()
			if f.open() {
				t.Fatalf("a second tap at %d,%d does not close it", x, y)
			}
			f.clock.advance(2 * DoubleClickWindow)
		}
	}
	f.send(tea.MouseMotionMsg{X: 3, Y: f.model.height - 1},
		tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 3, Y: f.model.height - 2})
	if got := f.mice(); len(got) != 0 {
		t.Errorf("the programs got %+v", got)
	}
}

func TestADragDoesNotTakeTheMouseBelowTheTerminal(t *testing.T) {
	f := mousing(t, 40, 12)
	foot := f.model.height - 2
	drag := func(from, to int) []api.PaneMouse {
		f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: 3, Y: from},
			tea.MouseMotionMsg{Button: tea.MouseLeft, X: 5, Y: to},
			tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 5, Y: to})
		f.clock.advance(2 * DoubleClickWindow)
		return f.mice()
	}
	if got := drag(foot, 4); len(got) != 0 {
		t.Errorf("a drag from the button reached %+v", got)
	}
	f.model.pop = nil
	f.model.relayout()
	got := drag(4, foot+1)
	if len(got) != 2 || got[0].Action != api.MousePress {
		t.Fatalf("want a press and a release, got %+v", got)
	}
	if got[1].Action != api.MouseRelease || got[1].Col != got[0].Col || got[1].Row != got[0].Row {
		t.Errorf("the button is not let go where it was pressed: %+v", got)
	}
}

func TestTheButtonFollowsTheHeight(t *testing.T) {
	f := mousing(t, 40, 30)
	for _, height := range []int{20, 8, 5, 3, 2, 1, 16} {
		f.send(tea.WindowSizeMsg{Width: 40, Height: height})
		f.settle()
		rows := min(2, height)
		if got, want := buttonRect(f.model.layout().foot), (Rect{0, height - rows, 40, rows}); got != want {
			t.Errorf("at %d rows the button is at %+v, want %+v", height, got, want)
		}
		f.tap(39, height-1)
		f.settle()
		if !f.open() {
			t.Fatalf("no switcher at %d rows", height)
		}
		f.clock.advance(2 * DoubleClickWindow)
		f.tap(0, height-rows)
		f.settle()
		f.clock.advance(2 * DoubleClickWindow)
		if f.open() {
			t.Fatalf("the switcher stays at %d rows", height)
		}
	}
}

func TestTerminalLeadsBackFromAnArea(t *testing.T) {
	f := mousing(t, 40, 12)
	f.model.areas.list = []Area{&testArea{title: "Files", available: true}}
	f.line("area:1")
	f.on("back")
	f.settle()
	if f.model.shownArea() != nil {
		t.Error("still in the area")
	}
}

func TestNarrowLow(t *testing.T) {
	f := startNarrow(t, 40, 7, panes)
	f.server.SetGit(f.model.space().ID, api.Git{Branch: "feature/a-rather-long-branch-name", Files: 3})
	f.agent(f.model.space().Tabs[0], "claude", api.AgentBlocked)
	f.model.areas.list = []Area{&testArea{title: "Files", available: true}}
	f.settle()
	f.snapshot("narrow_low_terminal")
	f.on("switch")
	f.snapshot("narrow_low_switcher")
	f.press("esc")
	f.send(keys("ctrl+b", "a")...)
	f.send(loadedMsg{"Files loaded"})
	f.snapshot("narrow_low_area")
	f.send(tea.WindowSizeMsg{Width: 26, Height: 7})
	f.settle()
	f.snapshot("narrow_26_area")
}
