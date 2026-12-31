package files

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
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

// barRow is the row of the options, which has to stand right above the titles of the list.
func barRow(t *testing.T, f *fixture) int {
	t.Helper()
	_, titles := f.at("NAME")
	if row := f.screen()[titles-1]; !strings.Contains(row, "Sort: ") || !strings.Contains(row, "Columns") {
		t.Fatalf("no options above the list\n%s", strings.Join(f.screen(), "\n"))
	}
	return titles - 1
}

func TestOptionsStandAboveTheList(t *testing.T) {
	d := demo()
	for i := range 60 {
		d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], file(fmt.Sprintf("part%02d.txt", i)))
	}
	f := opened(t, 130, 30, d)
	row := barRow(t, f)
	if _, y := f.at("Select"); y >= row {
		t.Errorf("the actions are in row %d, the options in row %d", y, row)
	}
	f.press(tea.Key{Code: tea.KeyEnd})
	f.see("part59.txt")
	if got := barRow(t, f); got != row {
		t.Errorf("the options went from row %d to %d with the list", row, got)
	}
}

func TestOptionsOfAnEmptyFolder(t *testing.T) {
	d := demo()
	d.folders[key(d.root, "")] = nil
	f := opened(t, 130, 30, d)
	if _, y := f.at("This folder is empty."); !strings.Contains(f.screen()[y-1], "Sort: name") {
		t.Errorf("no options above the empty list\n%s", strings.Join(f.screen(), "\n"))
	}
	f.click("Ascending")
	f.see("Descending")
}

func TestTheChoiceOfColumnsShowsItsBoxes(t *testing.T) {
	f := opened(t, 130, 30, demo())
	f.click("Columns")
	f.see("[x] Size", "[ ] Rights")
}

func TestOptionsOfTheFolderToMoveTo(t *testing.T) {
	f := opened(t, 130, 30, deep())
	f.rightClick(mainGo)
	f.choose("Move")
	f.see("Move here")
	barRow(t, f)
	f.click("Sort: name")
	f.see("Sort: size")
	f.rule()
	f.click("Ascending")
	f.see("Descending")
	f.click("Folders first")
	f.click("Hidden")
	if b := f.area.at.pick.browser; b.Sort().DirsFirst || !b.ShowsHidden() || b.Sort().By != tui.FileSortSize {
		t.Errorf("the options did not switch: %+v", b.Sort())
	}
	for _, done := range []func(){func() { f.click("Done") }, func() { f.press(tea.Key{Code: tea.KeyEscape}) }} {
		f.click("Columns")
		f.gone("Sort: ", "Move here")
		f.rule()
		done()
		f.see("Sort: size", "Move here")
	}
}

func TestOptionsGiveWayToTheEntries(t *testing.T) {
	f := opened(t, 130, 30, demo())
	for height := 1; height < 14; height++ {
		if got := optionTargets(f.area, 100, height); height < 6 && len(got) > 0 || height > 10 && len(got) == 0 {
			t.Errorf("in %d rows the options are %q", height, got)
		}
	}
}

func TestOptionsExplainThemselves(t *testing.T) {
	f := opened(t, 130, 30, demo())
	f.area.View(40, 24, true)
	for _, target := range f.area.targets {
		if target.Action != keyHidden {
			continue
		}
		got, name, ok := f.area.TipAt(target.Rect.X, target.Rect.Y)
		if !ok || name != "Hidden" || got.Tip == "" || got.TipKey != "." {
			t.Errorf("the tooltip of %q is %q with %q", name, got.Tip, got.TipKey)
		}
		return
	}
	t.Error("no button for hidden entries")
}
