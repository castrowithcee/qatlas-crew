package git

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/diffview"
)

func TestTabForDiffsShowsComparedFiles(t *testing.T) {
	a := NewDiff(nil)
	a.ShowDiff(diffview.Compared{Name: "sub/a.txt", Left: "one:/srv/sub/a.txt", Right: "two:/srv/sub/a.txt",
		Diff: diffview.Diff{Name: "a.txt", Hunks: []diffview.Hunk{{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1,
			Lines: []diffview.Line{{Sign: '-', Text: "before"}, {Sign: '+', Text: "after"}}}}}})
	view, _ := a.View(80, 20, true)
	screen := ansi.Strip(view)
	for _, want := range []string{"sub/a.txt", "- one:/srv/sub/a.txt", "+ two:/srv/sub/a.txt", "before", "after"} {
		if !strings.Contains(screen, want) {
			t.Errorf("no %q\n%s", want, screen)
		}
	}
	if a.Title() != "a.txt" {
		t.Errorf("title %q", a.Title())
	}
}
