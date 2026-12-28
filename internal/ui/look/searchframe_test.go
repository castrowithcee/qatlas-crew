package look_test

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The frame around a search field of the kit moves what is below it and keeps the clicks on the field.
func TestFrameSearch(t *testing.T) {
	draw := func(width, height int) (string, []tui.Target) {
		lines := append([]string{"title", "query"}, make([]string, height-2)...)
		return strings.Join(lines, "\n"), []tui.Target{
			{Rect: tui.Rect{Width: width, Height: height}},
			{Rect: tui.Rect{Y: 1, Width: width, Height: 1}, Action: tui.ActionSearch, Zone: tui.ZoneRows},
			{Rect: tui.Rect{X: 3, Y: 1, Width: width - 4, Height: 1}},
			{Rect: tui.Rect{Y: 2, Width: width, Height: 1}, Item: "row"},
		}
	}
	view, targets := look.FrameSearch(look.Styles(), 30, 20, look.ListSearch, draw)
	lines := strings.Split(view, "\n")
	if len(lines) != 20 || !strings.Contains(lines[1], "╭") || !strings.Contains(lines[2], "query") {
		t.Fatalf("drawn\n%s", view)
	}
	want := []tui.Rect{
		{Width: 30, Height: 20}, {Y: 4, Width: 30, Height: 1},
		{Y: 1, Width: 30, Height: 3}, {X: 5, Y: 2, Width: 22, Height: 1},
	}
	for i, r := range want {
		if i >= len(targets) || targets[i].Rect != r {
			t.Fatalf("targets %v, want %v", targets, want)
		}
	}
	if view, _ := look.FrameSearch(look.Styles(), 30, 6, look.ListSearch, draw); strings.Contains(view, "╭") {
		t.Errorf("a low window has a frame\n%s", view)
	}
}
