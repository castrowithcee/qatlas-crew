package files

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func ctlKey(r rune) tea.Key { return tea.Key{Code: r, Mod: tea.ModCtrl} }

// killsAndYanks types into a field of the kit and deletes and puts back.
func killsAndYanks(f *fixture, query func() string) {
	f.t.Helper()
	f.type_("one two")
	for _, step := range []struct {
		keys []tea.Key
		want string
	}{
		{[]tea.Key{ctlKey('w'), ctlKey('y'), ctlKey('y')}, "one twotwo"},
		{[]tea.Key{ctlKey('u'), ctlKey('y')}, "one twotwo"},
		{[]tea.Key{ctlKey('a'), {Code: 'd', Mod: tea.ModAlt}, ctlKey('e'), ctlKey('y')}, " twotwoone"},
		{[]tea.Key{ctlKey('a'), ctlKey('k'), ctlKey('y'), ctlKey('y')}, " twotwoone twotwoone"},
	} {
		f.press(step.keys...)
		if got := query(); got != step.want {
			f.t.Errorf("%v: %q, want %q", step.keys, got, step.want)
		}
	}
}

func TestYankInTheFilterOfTheMatches(t *testing.T) {
	d := demo()
	d.matches = api.FileMatches{Matches: []api.FileMatch{{Path: "main.go", Kind: api.FileKindFile, Line: 1, Text: "needle"}}}
	f := opened(t, 90, 20, d)
	f.click("Find text")
	f.type_("needle")
	f.press(enter)
	f.type_("/")
	killsAndYanks(f, func() string { return f.area.at.grep.list.Query() })
}

func TestYankInTheSearchOfTheViewer(t *testing.T) {
	d := demo()
	d.files[key(d.root, "main.go")] = text("package main\n")
	f := opened(t, 90, 20, d)
	f.click("main.go")
	f.open("main.go")
	f.type_("/")
	killsAndYanks(f, func() string { return f.area.at.file.view.Query() })
}

func TestLongSearchTextStaysInItsRow(t *testing.T) {
	f := opened(t, 90, 20, demo())
	f.click("Find text")
	f.type_(strings.Repeat("abcdefghij", 15))
	f.press(ctlKey('a'))
	for _, line := range f.screen() {
		if strings.Contains(line, "Text: ") {
			if !strings.Contains(line, "Text: abc") || !strings.Contains(line, "…") {
				t.Errorf("row %q", line)
			}
			return
		}
	}
	t.Error("no row of the search")
}
