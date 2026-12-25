package look_test

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

func TestUnkeyedKeepsWidthAndTargets(t *testing.T) {
	view := "text\n / search  \x1b[1mw\x1b[m wrap  alt+z   "
	at := func(x, w int) tui.Target {
		return tui.Target{Rect: tui.Rect{X: x, Y: 1, Width: w, Height: 1}, Action: "do"}
	}
	got, targets := look.Unkeyed(view, []tui.Target{at(0, 10), at(11, 6), at(19, 7)})
	if want := "text\n   search    wrap          "; ansi.Strip(got) != want {
		t.Errorf("got %q, want %q", ansi.Strip(got), want)
	}
	if len(targets) != 2 || targets[0].Rect.X != 0 || targets[1].Rect.X != 11 {
		t.Errorf("targets %+v", targets)
	}
}
