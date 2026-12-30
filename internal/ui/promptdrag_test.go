package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func (f *fixture) press1(x, y int) {
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
}

func (f *fixture) dragTo(x, y int) {
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y})
}

func (f *fixture) letGo(x, y int) {
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
}

func (f *fixture) clickButton(id string) {
	f.t.Helper()
	at := promptTarget(f, id)
	f.press1(at.X, at.Y)
	f.letGo(at.X, at.Y)
}

func TestPromptButtonsAboveTheText(t *testing.T) {
	f, _ := writing(t, 150, 40, 0, onePane)
	f.press("ctrl+e")
	f.typeText("!")
	f.clickButton(promptUndo)
	if got := f.promptText(); got != "one\ntwo" {
		t.Errorf("undo: %q", got)
	}
	f.clickButton(promptRedo)
	if got := f.promptText(); got != "one\ntwo!" {
		t.Errorf("redo: %q", got)
	}
	f.clickButton(promptCopy)
	f.wantCopies("one\ntwo!")
	for _, id := range []string{promptUndo, promptRedo, promptSearch, promptCopy, promptMove + config.PromptFree} {
		if at, text := promptTarget(f, id), promptTarget(f, promptCancel); at.Y >= text.Y {
			t.Errorf("%s is not above the answers", id)
		}
	}
	if screen := f.screen(); strings.Contains(screen, "line 2, column") {
		t.Errorf("the status row of the editor shows\n%s", screen)
	}

	f.clickButton(promptSearch)
	f.typeText("o")
	screen := f.screen()
	for _, want := range []string{"Replace with…", "2 matches", "Next match"} {
		if !strings.Contains(screen, want) {
			t.Errorf("no %q while searching\n%s", want, screen)
		}
	}
	f.press("esc")
	if screen := f.screen(); strings.Contains(screen, "2 matches") || f.model.prompt() == nil {
		t.Errorf("the search stays open\n%s", screen)
	}
}

// Search and replace have one frame each, where there is room, and a click puts the cursor where it was.
func TestSearchOfThePromptHasOneFrame(t *testing.T) {
	for size, at := range map[string][2]int{"high": {150, 40}, "low": {150, 16}, "narrow": {60, 40}} {
		t.Run(size, func(t *testing.T) {
			f, _ := writing(t, at[0], at[1], 0, onePane)
			f.press("ctrl+e")
			f.moveWindow(config.PromptLarge)
			before := strings.Count(f.screen(), "╭")
			f.press("ctrl+f")
			f.typeText("abc")
			screen := f.screen()
			if n := strings.Count(screen, "╭") - before; n > 2 || size == "high" && n == 0 {
				t.Fatalf("%d frames\n%s", n, screen)
			}
			for y, line := range strings.Split(screen, "\n") {
				if lead, _, found := strings.Cut(line, "abc"); found {
					x := lipgloss.Width(lead) + 1
					f.press1(x, y)
					f.letGo(x, y)
					f.typeText("X")
					f.wantScreen("aXbc")
					return
				}
			}
			t.Fatalf("no field with the text\n%s", screen)
		})
	}
}

func TestBlankRowOfThePromptDoesNothing(t *testing.T) {
	f, _ := writing(t, wide, 24, 0, onePane)
	f.press("ctrl+e")
	f.press("ctrl+a")
	f.server.Requests()
	answer := promptTarget(f, promptCancel)
	line, column := f.model.prompt().editor.Position()
	f.press1(answer.X-20, answer.Y-1)
	f.letGo(answer.X-20, answer.Y-1)
	if l, c := f.model.prompt().editor.Position(); l != line || c != column || !f.model.prompt().editor.Selected() {
		t.Errorf("the cursor moved to %d,%d", l, c)
	}
	f.want()
}

func TestDraggingThePromptBelow(t *testing.T) {
	f, _ := writing(t, wide, 40, 0, onePane)
	f.press("ctrl+e")
	f.server.Requests()
	box := f.placed().box
	f.drag(box.X+1, box.Y, [2]int{box.X + 1, box.Y - 3})
	if got := f.placed().box; got.Height != box.Height+3 {
		t.Errorf("height %d, was %d", got.Height, box.Height)
	}
	room := f.placed().room
	box = f.placed().box
	f.drag(box.X+1, box.Y, [2]int{box.X + 1, -5})
	if got := f.placed().box; got.Height != room.Height-promptOutput {
		t.Errorf("dragged beyond the top: height %d", got.Height)
	}
	box = f.placed().box
	f.drag(box.X+1, box.Y, [2]int{box.X + 1, 100})
	if got := f.placed().box; got.Height != promptRows {
		t.Errorf("dragged beyond the bottom: height %d", got.Height)
	}
	f.want()
}

func TestDraggingThePromptBesideResizesOnRelease(t *testing.T) {
	f, id := writing(t, 150, 40, 0, onePane)
	f.press("ctrl+e")
	f.moveWindow(config.PromptBeside)
	f.server.Requests()
	box := f.placed().box
	f.press1(box.X, box.Y+5)
	f.dragTo(box.X-4, box.Y+5)
	f.dragTo(box.X-10, box.Y+5)
	f.settle()
	f.want()
	f.letGo(box.X-10, box.Y+5)
	room := f.placed().room
	f.want(inset(id, box.Width+10))
	box = f.placed().box
	f.drag(box.X, box.Y+5, [2]int{-5, box.Y + 5})
	f.settle()
	if got := f.placed().box.Width; got != room.Width-promptCols {
		t.Errorf("width %d", got)
	}
}

// freeWindow is a free window in a wide terminal and a check that it is all within the room of that.
func freeWindow(t *testing.T) (*fixture, state.ID, func(string) Rect) {
	t.Helper()
	f, id := writing(t, 150, 40, 0, onePane)
	f.press("ctrl+e")
	f.moveWindow(config.PromptFree)
	f.server.Requests()
	return f, id, func(what string) Rect {
		t.Helper()
		box, r := f.placed().box, f.placed().room
		if box.X < r.X || box.Y < r.Y || box.X+box.Width > r.X+r.Width || box.Y+box.Height > r.Y+r.Height {
			t.Errorf("%s: %v reaches out of %v", what, box, r)
		}
		return box
	}
}

// dragCorner takes the lower right corner of the window to x, y.
func (f *fixture) dragCorner(x, y int) {
	box := f.placed().box
	f.drag(box.X+box.Width-1, box.Y+box.Height-1, [2]int{x, y})
}

func TestDraggingAFreePromptWindow(t *testing.T) {
	f, id, inside := freeWindow(t)
	before, room := f.tile(id), f.placed().room
	for _, to := range [][2]int{{-9, -9}, {999, 999}} {
		f.drag(f.placed().box.X+2, f.placed().box.Y, to)
		inside(fmt.Sprint(to))
	}
	if box := f.placed().box; box.X+box.Width != room.X+room.Width || box.Y+box.Height != room.Y+room.Height {
		t.Errorf("not at the lower right: %v", box)
	}
	f.drag(f.placed().box.X+2, f.placed().box.Y, [2]int{room.X + 2, room.Y})
	box := f.placed().box
	f.dragCorner(box.X+box.Width-6, box.Y+box.Height-3)
	if got := f.placed().box; got.X != box.X || got.Width != box.Width-5 || got.Height != box.Height-2 {
		t.Errorf("resized %v to %v", box, got)
	}
	f.dragCorner(999, 999)
	inside("grown")
	f.dragCorner(0, 0)
	if got := inside("shrunk"); got.Width != promptCols || got.Height < promptRows {
		t.Errorf("too small: %v", got)
	}
	f.want()
	if got := f.tile(id); got.inner != before.inner || got.skip != 0 {
		t.Errorf("the pane changed: %v", got.inner)
	}
}

func TestFreePromptWindowInASmallerTerminal(t *testing.T) {
	f, _, inside := freeWindow(t)
	f.drag(f.placed().box.X+2, f.placed().box.Y, [2]int{999, 999})
	for _, size := range [][2]int{{100, 20}, {70, 12}} {
		f.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		f.settle()
		if f.placed().as == config.PromptFree {
			inside(fmt.Sprint(size))
		}
	}
	f.send(tea.WindowSizeMsg{Width: 150, Height: 40})
	f.settle()
	box := f.placed().box
	f.press("esc")
	f.press("ctrl+e")
	if got := f.placed(); got.as != config.PromptFree || got.box != box {
		t.Errorf("opens %q at %v, was %v", got.as, got.box, box)
	}
}

// Around a free window the pane is as ever.
func TestPaneAroundAFreePromptWindow(t *testing.T) {
	f, id := writing(t, 150, 40, 4, onePane)
	f.press("ctrl+e")
	f.moveWindow(config.PromptFree)
	s := *f.model.client.Screen(id)
	s.Mouse = proto.MouseButtons
	f.server.Show(id, s)
	f.settle()
	f.server.Requests()
	at := f.tile(id).inner
	f.press1(at.X+1, at.Y+1)
	f.letGo(at.X+1, at.Y+1)
	if got := f.requests(); len(got) == 0 || !strings.Contains(strings.Join(got, ""), `"col":1,"row":1`) {
		t.Errorf("requests %q", got)
	}
	s.Mouse = proto.MouseOff
	f.server.Show(id, s)
	f.settle()
	f.server.Requests()
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: at.X + 1, Y: at.Y + 1})
	f.want(scrolled(id, 3))
	f.drag(at.X, at.Y, [2]int{at.X + 3, at.Y})
	f.settle()
	if got := strings.Join(f.requests(), ""); !strings.Contains(got, "pane.select") {
		t.Errorf("no selection: %q", got)
	}
}

func TestDragOfAPromptWindowThatGoesAway(t *testing.T) {
	f, _ := writing(t, 150, 40, 0, onePane)
	f.press("ctrl+e")
	f.moveWindow(config.PromptBeside)
	box := f.placed().box
	f.press1(box.X, box.Y+5)
	f.dragTo(box.X-10, box.Y+5)
	f.model.removePrompt(f.model.prompt())
	f.model.relayout()
	f.settle()
	if f.model.drag.prompt.w != nil {
		t.Error("the drag goes on")
	}
	f.letGo(box.X-10, box.Y+5)
}
