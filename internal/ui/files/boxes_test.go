package files

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The buttons of the options in their order.
var (
	sortButtons   = []string{"Sort: name", "Ascending", "Folders first"}
	filterButtons = []string{"Hidden", ".git", "Columns"}
)

// optionTargets are the texts under the targets of the options, as wide as these are.
func optionTargets(area *Area, width, height int) (out []string) {
	view, _ := area.View(width, height, true)
	lines := strings.Split(ansi.Strip(view), "\n")
	for _, t := range area.targets {
		if slices.Contains([]tui.ActionID{keySort, keyReverse, keyDirsFirst, keyHidden, keyGit, keyColumns}, t.Action) {
			out = append(out, ansi.Cut(lines[t.Rect.Y], t.Rect.X, t.Rect.X+t.Rect.Width))
		}
	}
	return out
}

func TestOptionsAnswerWhereTheyStand(t *testing.T) {
	all := slices.Concat(sortButtons, filterButtons)
	for name, tt := range map[string]struct {
		start func(f *fixture)
		want  []string
	}{
		"list":      {func(*fixture) {}, all},
		"selecting": {func(f *fixture) { f.click("Select") }, all},
		"selection": {func(f *fixture) { f.ctrlClick("notes.txt") }, all},
		"matches":   {func(f *fixture) { f.click("Find"); f.type_("gui") }, filterButtons},
	} {
		for _, width := range []int{100, 70, 40, 20, 9} {
			t.Run(fmt.Sprint(name, " ", width), func(t *testing.T) {
				f := opened(t, 130, 30, demo())
				tt.start(f)
				got := optionTargets(f.area, width, 24)
				if len(got) != len(tt.want) {
					t.Fatalf("the buttons are %q", got)
				}
				for i, text := range got {
					icon := f.area.iconStyles().Icon(look.ActionIcon(tt.want[i]))
					if icon == "" || text != " "+icon+" "+tt.want[i]+" " && (width >= 100 || text != " "+icon+" ") {
						t.Errorf("under the button %q is %q", tt.want[i], text)
					}
				}
			})
		}
	}
}

func TestOptionsShowTheirState(t *testing.T) {
	f := opened(t, 130, 30, demo())
	on := func(label string) bool {
		t.Helper()
		for _, o := range f.area.options(f.area.at) {
			if o.Label == label {
				return o.Active
			}
		}
		t.Fatalf("no option %q", label)
		return false
	}
	if on("Hidden") || !on("Folders first") {
		t.Error("the options do not start with folders first and without hidden entries")
	}
	f.click("Hidden")
	f.click("Folders first")
	f.click("Ascending")
	f.see("Descending")
	if !on("Hidden") || on("Folders first") {
		t.Error("the options do not show that they were switched")
	}
}
