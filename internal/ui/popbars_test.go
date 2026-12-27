package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// scrollsWindow drags the bar of the open window to both ends, clicks beside
// the thumb and turns the wheel. top reads the first line that shows.
func (f *fixture) scrollsWindow(top func() int) {
	f.t.Helper()
	bars := f.model.overBars()
	if len(bars) != 1 || !bars[0].Shown() {
		f.t.Fatalf("bars %+v\n%s", bars, f.screen())
	}
	b := bars[0]
	last := b.Total - b.Height
	f.drag(b.X, b.Y, [2]int{b.X, b.Y + 1}, [2]int{b.X, b.Y + b.Height + 3})
	if got := top(); got != last {
		f.t.Fatalf("dragged down: %d of %d", got, last)
	}
	f.drag(b.X, b.Y+b.Height-1, [2]int{b.X, b.Y + b.Height - 2}, [2]int{b.X, 0})
	if got := top(); got != 0 {
		f.t.Fatalf("dragged up: %d", got)
	}
	f.tap(b.X, b.Y+b.Height-1)
	if got := top(); got != last {
		f.t.Fatalf("clicked at the end: %d of %d", got, last)
	}
	f.tap(b.X, b.Y)
	if got := top(); got != 0 {
		f.t.Fatalf("clicked at the start: %d", got)
	}
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: b.X - 3, Y: b.Y + 1})
	for range b.Height {
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: b.X - 3, Y: b.Y + 1})
	}
	if top() == 0 {
		f.t.Fatal("the wheel does not move")
	}
}

func TestScrollBarOfTheHelp(t *testing.T) {
	f := start(t, 80, 14, onePane)
	f.press("ctrl+b", "?")
	f.scrollsWindow(func() int { return f.model.pop.(*searchList).first })
}

func TestScrollBarOfThePicker(t *testing.T) {
	f := start(t, 100, 24, onePane)
	var many []string
	for i := range 40 {
		many = append(many, fmt.Sprintf("dir%02d", i))
	}
	f.server.SetDirs(folders("/work", "/", many...))
	f.on("newspace")
	f.settle()
	f.scrollsWindow(func() int { return f.model.picker.first })
}

func TestScrollBarOfAMenuAndTheSwitcher(t *testing.T) {
	f := start(t, 20, 6, panes)
	x, y := 0, 0
	f.model.openMenu(x, y, nil, slices.Repeat([]entry{{label: "one"}}, 30))
	f.scrollsWindow(func() int { return f.model.pop.(*contextMenu).menu.First() })
	f.model.closePopup()

	f = startNarrow(t, 40, 10, panes)
	f.model.openSwitcher()
	f.scrollsWindow(func() int { return f.model.pop.(*switcher).first })
}

func TestScrollBarsOfTheWorktreeWindows(t *testing.T) {
	f := start(t, 100, 30, onePane)
	var trees []api.GitWorktree
	var branches []string
	for i := range 40 {
		trees = append(trees, api.GitWorktree{Path: fmt.Sprintf("/work/tree%02d", i), Branch: "b"})
		branches = append(branches, fmt.Sprintf("branch%02d", i))
	}
	at := api.GitAt{Space: f.client.Spaces()[0].ID}
	list := &treeList{at: at, trees: trees}
	f.model.show(list)
	f.scrollsWindow(func() int { return list.first })
	f.model.closePopup()

	form := &createForm{at: at, existing: true, branches: branches}
	f.model.show(form)
	f.scrollsWindow(func() int { return form.first })
}

func TestScrollBarOfThePromptWindow(t *testing.T) {
	f, _ := claude(t, wide, 24)
	f.press("ctrl+e")
	var rows strings.Builder
	for i := range 60 {
		fmt.Fprintf(&rows, "row%02d\n", i)
	}
	f.send(tea.PasteMsg{Content: rows.String()})
	text := f.promptText()
	var bar tui.Rect
	for _, target := range f.model.promptPage(f.placed()).targets {
		if target.Item == kitBar {
			bar = target.Rect
		}
	}
	if bar.Height == 0 {
		t.Fatalf("no bar\n%s", f.screen())
	}
	last := bar.Y + bar.Height - 1
	f.drag(bar.X, last, [2]int{bar.X, last - 1}, [2]int{bar.X, 0})
	if !strings.Contains(f.screen(), "row00") {
		t.Errorf("not at the start\n%s", f.screen())
	}
	f.drag(bar.X, bar.Y, [2]int{bar.X, bar.Y + 1}, [2]int{bar.X, last + 3})
	if !strings.Contains(f.screen(), "row59") || f.promptText() != text {
		t.Errorf("not at the end, or the text changed\n%s", f.screen())
	}
}
