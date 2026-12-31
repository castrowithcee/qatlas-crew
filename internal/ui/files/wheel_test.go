package files

import (
	"strconv"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"

	tea "charm.land/bubbletea/v2"
)

// The wheel scrolls the list and leaves the mark. A key that would act on a mark out of sight only brings it back.
func TestWheelScrollsTheListAndKeysWaitForTheMark(t *testing.T) {
	for name, key := range map[string]tea.Key{
		"delete": {Code: 'd', Text: "d"}, "rename": {Code: tea.KeyF2}, "new folder": {Code: 'N', Text: "N", Mod: tea.ModShift},
		"menu": {Code: 'm', Text: "m"}, "enter": enter, "copy": {Code: 'c', Mod: tea.ModCtrl},
	} {
		t.Run(name, func(t *testing.T) {
			f := opened(t, 90, 20, longDisk())
			f.click("entry100")
			marked := f.selection()
			for range 4 {
				f.wheel(30, 10, tea.MouseWheelDown)
			}
			f.gone(marked)
			if got := f.selection(); got != marked {
				t.Fatalf("the wheel moved the mark from %q to %q", marked, got)
			}
			before := len(f.clips)
			f.press(key)
			f.see(marked)
			f.gone("Delete "+marked, "Delete entry", "New folder")
			if f.file() != nil || len(f.clips) != before || f.selection() != marked || len(f.disk.trashes) > 0 {
				t.Errorf("the key acted on %q out of sight", marked)
			}
		})
	}
}

func TestWheelLeavesTheMarkOfTheMatches(t *testing.T) {
	d := longDisk()
	for i := range 60 {
		name := "entry" + strconv.Itoa(100+i)
		d.matches.Matches = append(d.matches.Matches, api.FileMatch{Path: name, Kind: api.FileKindFile, Line: 1, Text: "needle"})
	}
	f := opened(t, 90, 20, d)
	f.more("Find text")
	f.type_("needle")
	f.press(enter)
	f.rule()
	marked, _ := f.area.at.grep.list.Selected()
	for range 4 {
		f.wheel(30, 12, tea.MouseWheelDown)
	}
	f.gone("entry100")
	if got, _ := f.area.at.grep.list.Selected(); got != marked {
		t.Errorf("the wheel moved the mark from %q to %q", marked, got)
	}
}
