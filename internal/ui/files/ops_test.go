package files

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

func (f *fixture) rightClick(label string) {
	f.t.Helper()
	x, y := f.at(label)
	f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseRight, X: x, Y: y})
	f.settle()
}

func (f *fixture) names(dir string) (out []string) {
	f.t.Helper()
	for _, e := range f.disk.folders[key(f.disk.root, dir)] {
		out = append(out, e.Name)
	}
	return out
}

func (f *fixture) selection() string {
	f.t.Helper()
	e, _ := f.area.at.browser.Selected()
	return e.Name
}

func TestCreateRenameDelete(t *testing.T) {
	d := demo()
	f := opened(t, 90, 24, d)
	f.click("main.go")
	f.click("More")
	f.see("New file", "New folder", "Rename", "Delete")
	f.click("New file")
	f.type_("new.txt")
	f.press(enter)
	if !slices.Contains(f.names(""), "new.txt") || f.selection() != "new.txt" {
		t.Fatalf("new file: %q marked %q", f.names(""), f.selection())
	}
	f.press(tea.Key{Code: 'N', Text: "N", Mod: tea.ModShift})
	f.type_("made")
	f.press(enter)
	if !slices.Contains(f.names(""), "made") || f.selection() != "made" {
		t.Fatalf("new folder: %q marked %q", f.names(""), f.selection())
	}
	f.rightClick("new.txt")
	f.see("Rename", "Delete")
	f.click("Rename")
	for range len("new.txt") {
		f.press(tea.Key{Code: tea.KeyBackspace})
	}
	f.type_("old.txt")
	f.press(enter)
	if !slices.Contains(f.names(""), "old.txt") || slices.Contains(f.names(""), "new.txt") || f.selection() != "old.txt" {
		t.Fatalf("rename: %q marked %q", f.names(""), f.selection())
	}
	f.press(tea.Key{Code: 'd', Text: "d"})
	f.see("Delete old.txt?")
	f.press(esc)
	if !slices.Contains(f.names(""), "old.txt") {
		t.Fatal("deleted without the confirmation")
	}
	f.press(tea.Key{Code: 'd', Text: "d"}, enter)
	if slices.Contains(f.names(""), "old.txt") || f.selection() == "" || f.selection() == "old.txt" {
		t.Errorf("delete: %q marked %q", f.names(""), f.selection())
	}
}

func TestDeleteNamesWhatIsLost(t *testing.T) {
	d := demo()
	f := opened(t, 90, 24, d)
	f.rightClick("docs/")
	f.click("Delete")
	f.see("It holds 1 files and 0 folders.")
	f.press(esc)
	f.rightClick("current ->")
	f.click("Delete")
	f.see("Only the link is removed.")
	f.press(esc)

	f.open("main.go")
	f.click("Edit")
	f.type_("x")
	b := f.area.at.edit
	f.area.at.edit, f.area.at.file = nil, nil
	f.send(ui.AreaHidden{})
	f.settle()
	f.area.at.edit = nil
	f.click("Files")
	f.click("Files")
	f.rightClick("main.go")
	f.click("Delete")
	f.see("Unsaved changes are lost with it.")
	f.press(enter)
	if _, ok := d.files[key(d.root, "main.go")]; ok || f.area.buffers[bufferKey(b.root, b.path)] != nil {
		t.Error("not deleted")
	}
	if len(d.drafts) != 0 {
		t.Errorf("drafts %v", d.drafts)
	}
}

func TestLongPressOpensTheMenu(t *testing.T) {
	f := opened(t, 90, 24, demo())
	x, y := f.at("main.go")
	// The program waits LongPressDelay before it says the press was long.
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
	f.see("New file", "Rename")
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.see("New file")
}
