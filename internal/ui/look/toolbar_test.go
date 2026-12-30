package look

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"
)

func TestToolbar(t *testing.T) {
	actions := []Action{{Key: "1", Label: "Edit", Icon: "E"}, {ID: "split", Label: "Split", Icon: "S"}, {Key: "a", Label: "Actions"}}
	for _, c := range []struct {
		width int
		want  []string
	}{
		{40, []string{" E Edit   S Split   Actions "}},
		{20, []string{" E   S   Actions "}},
		{8, []string{" E   S ", " Action…"}},
	} {
		lines, targets := Toolbar(c.width, actions)
		var got []string
		for _, l := range lines {
			got = append(got, ansi.Strip(l))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("width %d: %q, want %q", c.width, got, c.want)
		}
		if len(targets) != len(actions) {
			t.Fatalf("width %d: %d targets", c.width, len(targets))
		}
		for i, id := range []string{"1", "split", "a"} {
			r := targets[i].Rect
			got, ok := ActionClicked(tui.NewMouseMap(targets, true, nil).Hit(r.X, r.Y))
			if !ok || got != id || r.X+r.Width > c.width {
				t.Errorf("width %d: target %d is %q %v %v", c.width, i, got, ok, r)
			}
		}
	}
}

// A name gives way to its icon before it is cut.
func TestToolbarShowsTheIconOfALoneAction(t *testing.T) {
	if lines, _ := Toolbar(5, []Action{{Label: "Files", Icon: "F"}}); ansi.Strip(lines[0]) != " F " {
		t.Errorf("%q", ansi.Strip(lines[0]))
	}
}
