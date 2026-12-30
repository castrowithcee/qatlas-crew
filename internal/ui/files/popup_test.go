package files

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

var (
	_ ui.ActionLister = (*Area)(nil)
	_ ui.ActionLister = (*File)(nil)
	_ ui.FileShower   = (*File)(nil)
)

// lister is what the active tab shows.
func (f *fixture) lister() ui.ActionLister { return f.front().area.(ui.ActionLister) }

func (f *fixture) named() (actions, entries []string) {
	f.t.Helper()
	buttons := f.area.buttons()
	if file := f.file(); file != nil {
		buttons = file.buttons()
	}
	for _, b := range buttons {
		if _, ok := about[uncounted(b.Label)]; !ok && !opensMenu(b) {
			f.t.Errorf("nothing says what %q does", b.Label)
		}
	}
	for _, a := range f.lister().Actions() {
		actions = append(actions, a.Label)
		if a.Key == "" && a.ID == "" || a.Desc == "" {
			f.t.Errorf("%+v is not whole", a)
		}
	}
	for _, e := range f.lister().MenuEntries() {
		entries = append(entries, e.Label)
		if e.Msg == nil || e.Desc == "" {
			f.t.Errorf("%+v is not whole", e)
		}
	}
	return actions, entries
}

func TestActionsAndTyping(t *testing.T) {
	f := opened(t, 100, 30, demo())
	f.press(tea.Key{Code: tea.KeyEnd}) // a file
	actions, entries := f.named()
	for _, want := range []string{"New file", "Find name", "Select"} {
		if !slices.Contains(actions, want) {
			t.Errorf("no %q in %q", want, actions)
		}
	}
	if slices.Contains(actions, "More") {
		t.Error("the way to the menu shows, although its entries do")
	}
	for _, want := range []string{"Open", "Edit", "Filter", "Find text", "New folder", "Copy path", "Move", "Rename", "Delete"} {
		if !slices.Contains(entries, want) {
			t.Errorf("no %q in %q", want, entries)
		}
	}
	if f.lister().Typing() {
		t.Error("the list takes no text")
	}

	f.press(tea.Key(look.Press("/")))
	if actions, entries = f.named(); !f.lister().Typing() || entries != nil || !slices.Contains(actions, "Apply") {
		t.Errorf("typing a filter %t: %q, %q", f.lister().Typing(), actions, entries)
	}
	f.press(tea.Key{Code: tea.KeyEscape}, tea.Key(look.Press("f")))
	if f.named(); !f.lister().Typing() {
		t.Error("the search of a text takes none")
	}

}

func TestActionsAndTypingInAFile(t *testing.T) {
	f := opened(t, 100, 30, demo())
	f.open(mainGo)
	if actions, entries := f.named(); f.lister().Typing() || entries != nil || !slices.Equal(actions, []string{"Edit", "Blame", "Copy path", "Insert path"}) {
		t.Errorf("a file: typing %t, %q, %q", f.lister().Typing(), actions, entries)
	}
	f = editing(t, 100, 30, demo(), mainGo)
	if actions, _ := f.named(); !f.lister().Typing() || !slices.Contains(actions, "Save") {
		t.Errorf("the editor: typing %t, %q", f.lister().Typing(), actions)
	}
}

// An entry of the menu does the same without it.
func TestMenuEntryActs(t *testing.T) {
	f := opened(t, 100, 30, demo())
	f.press(tea.Key{Code: tea.KeyEnd})
	for _, e := range f.area.MenuEntries() {
		if e.Label == "Edit" {
			f.send(e.Msg)
		}
	}
	f.settle()
	if f.file() == nil {
		t.Error("the file does not open")
	}
}
