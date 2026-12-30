package files

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

var (
	f2     = tea.Key{Code: tea.KeyF2}
	delKey = tea.Key{Code: tea.KeyDelete}
)

func TestDesktopKeysOfTheList(t *testing.T) {
	f := opened(t, 90, 24, demo(), proto.CapFilesTrash)
	f.click("notes.txt")
	f.press(f2)
	f.see("Rename")
	f.press(esc)
	f.press(delKey)
	f.see("Delete notes.txt?")
	f.press(esc)
	f.press(ctrl('f'))
	f.see("⌕ *")
	f.press(delKey, f2) // they belong to the text now
	f.gone("Delete notes.txt?", "Rename")
	f.click("Cancel")
}

func TestKeysInInputsBelongToTheText(t *testing.T) {
	f := opened(t, 90, 24, demo())
	f.more("Find text")
	f.type_("ab")
	f.press(tea.Key{Code: tea.KeyHome}, delKey, f2)
	if got := f.area.at.grep.input.String(); got != "b" {
		t.Errorf("the search holds %q", got)
	}
	f.gone("Delete", "Rename")

	g := editing(t, 100, 30, demo(), mainGo)
	before := g.text()
	g.press(delKey, f2)
	if got := g.text(); got != before[1:] {
		t.Errorf("the editor holds %q", got)
	}
	g.gone("Rename", "Save changes")
}

func TestHeadAndFootByMouse(t *testing.T) {
	f := opened(t, 90, 24, demo())
	f.entry("n") // "New" is also in the sidebar
	f.see("New file")
	f.press(esc)
	f.click("Find")
	f.see("⌕ *", "Apply")
	f.click("Cancel")
	f.gone("Apply")

	g := editing(t, 100, 30, demo(), mainGo)
	g.gone("More")
	g.type_("x")
	g.click("Save")
	if g.editor() == nil || g.editor().dirty() {
		t.Errorf("not saved\n%s", strings.Join(g.screen(), "\n"))
	}
	g.click("Cancel")
	g.see("▯ main.go", "Edit")
}

func TestCtrlFSearchesInTheFile(t *testing.T) {
	f := opened(t, 100, 30, demo())
	f.open(mainGo)
	f.press(ctrl('f'))
	f.see("Cancel", "Find")
	f.click("Cancel")
	f.gone("Cancel")
}

func TestTheMenuByMouseAndKey(t *testing.T) {
	f := opened(t, 90, 24, demo())
	f.click("main.go")
	f.more("Open")
	f.see("package main")
	f.listed()
	f.more("Filter")
	f.see("Apply")
	f.click("Cancel")
	f.press(tea.Key{Code: 'm', Text: "m"})
	f.see("Open", "New file", "Filter", "Find text", "Parent folder")
	f.press(esc)
	f.press(tea.Key{Code: 'u', Text: "u"})
	f.see("Back to space")
	f.press(tea.Key{Code: 'b', Text: "b"})
	f.gone("Back to space")
}
