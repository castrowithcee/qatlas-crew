package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// boxText is the column of the text in a framed search box.
const boxText = 4

// testFields open every field of the frame to type in.
var testFields = map[string]struct {
	width   int // 0 for wide
	open    func(f *fixture)
	surface string // "field" if empty
	at      int    // the column of the text in it
	row     int    // and its row, 1 in a framed search box
	text    func(m *Model) string
}{
	"dialog":        {open: func(f *fixture) { f.model.renameSpace(f.model.space().ID) }, at: 1, text: dialogText},
	"dialog narrow": {width: 40, open: func(f *fixture) { f.model.renamePane(f.model.client.Focused()) }, at: 1, text: dialogText},
	"list": {open: func(f *fixture) { f.model.showSnippets(f.model.client.Focused()) }, at: boxText, row: 1,
		text: func(m *Model) string { return m.pop.(*searchList).input.String() }},
	"go to": {open: func(f *fixture) { f.model.showGoTo() }, at: boxText, row: 1,
		text: func(m *Model) string { return m.pop.(*searchList).input.String() }},
	"keys": {open: func(f *fixture) { f.model.showKeys() }, at: boxText, row: 1,
		text: func(m *Model) string { return m.pop.(*searchList).input.String() }},
	"snippet name": {open: func(f *fixture) { testWindows["snippet"].open(f.model) }, surface: "form:name", at: 1,
		text: func(m *Model) string { return m.pop.(*snippetForm).name.String() }},
	"snippet text": {open: func(f *fixture) { testWindows["snippet"].open(f.model) }, surface: "form:text",
		text: func(m *Model) string { return m.pop.(*snippetForm).body() }},
	"snippet tags": {open: func(f *fixture) {
		testWindows["snippet"].open(f.model)
		form := f.model.pop.(*snippetForm)
		form.focus, form.follow = partTag, true // below the first screen of the form
		f.model.relayout()
	}, surface: "form:tag", at: 1,
		text: func(m *Model) string { return m.pop.(*snippetForm).tag.String() }},
	"worktree branch": {open: func(f *fixture) { testWindows["worktree"].open(f.model) }, surface: "form:2", at: 1,
		text: func(m *Model) string { return m.pop.(*createForm).name.String() }},
	"worktree folder": {open: func(f *fixture) { testWindows["worktree"].open(f.model) }, surface: "form:3", at: 1,
		text: func(m *Model) string { return m.pop.(*createForm).path.String() }},
	"folder": {open: func(f *fixture) { testWindows["folder"].open(f.model) }, surface: "pickfilter", at: boxText, row: 1,
		text: func(m *Model) string { return m.picker.filter.String() }},
	"setting": {open: func(f *fixture) {
		f.model.openSettings()
		p := f.page()
		for _, it := range p.layout(f.model).items {
			if it.key == "narrow_width" {
				p.edit(f.model, it.key, "50")
				return
			}
		}
		f.t.Fatal("no setting to type")
	}, at: 1, text: func(m *Model) string { return m.pop.(*settingsPage).input.String() }},
	"tab name": {open: func(f *fixture) { f.model.renameCurrent() }, surface: "tab", at: 1,
		text: func(m *Model) string { return m.rename.String() }},
	"tab name narrow": {width: 40, open: func(f *fixture) { f.model.renameCurrent() }, at: 1, text: dialogText},
	"copy mode": {open: func(f *fixture) { f.press("ctrl+b", "[", "/") }, surface: "modesearch", at: boxText, row: 1,
		text: func(m *Model) string { return m.mode.search.String() }},
	"copy mode narrow": {width: 40, open: func(f *fixture) { f.press("ctrl+b", "[", "?") }, surface: "modesearch",
		text: func(m *Model) string { return m.mode.search.String() }},
}

func dialogText(m *Model) string { return m.pop.(*dialog).input.String() }

// openField is the field of a name, clicked, and where it is.
func openField(t *testing.T, name string) (f *fixture, surface string) {
	t.Helper()
	field := testFields[name]
	width := field.width
	if width == 0 {
		width = wide
	}
	f = startWindows(t, width, "dark")
	f.model.texts.read = func() string { return "" }
	field.open(f)
	f.model.View()
	switch surface = field.surface; surface {
	case "":
		surface = "field"
	case "tab":
		surface = "tab:" + string(f.current())
	}
	f.on(surface)
	return f, surface
}

// wantField compares the text of a field and what was copied last.
func (f *fixture) wantField(name, what, text, copied string) {
	f.t.Helper()
	if got := testFields[name].text(f.model); got != text || f.model.texts.copied != copied {
		f.t.Errorf("%s: %s: text %q, copied %q, want %q and %q", name, what, got, f.model.texts.copied, text, copied)
	}
	if f.model.done {
		f.t.Errorf("%s: %s ended the program", name, what)
	}
}

func shifted(code rune) tea.Key { return tea.Key{Code: code, Mod: tea.ModShift} }

func TestDesktopKeysInEveryField(t *testing.T) {
	for name := range testFields {
		f, _ := openField(t, name)
		f.strike(ctrl('a'))
		f.typeText("one two")
		f.strike(ctrl('c'))
		f.wantField(name, "copying nothing", "one two", "")
		f.strike(shifted(tea.KeyLeft), ctrl('c'), ctrl('c'))
		f.wantField(name, "shift and an arrow", "one two", "o")
		f.strike(tea.Key{Code: tea.KeyLeft}, shifted(tea.KeyHome), ctrl('c'))
		f.wantField(name, "shift and home", "one two", "one tw")
		f.strike(tea.Key{Code: tea.KeyHome}, shifted(tea.KeyRight), shifted(tea.KeyEnd), ctrl('x'))
		f.wantField(name, "cutting up to the end", "", "one two")
		f.strike(ctrl('z'))
		f.wantField(name, "undoing", "one two", "one two")
		f.strike(ctrl('y'))
		f.wantField(name, "redoing", "", "one two")
		f.strike(ctrl('v'))
		f.wantField(name, "pasting what was copied here", "one two", "one two")
		f.model.texts.read = func() string { return "new" }
		f.strike(ctrl('a'), ctrl('v'))
		f.wantField(name, "pasting the clipboard over all", "new", "one two")
		f.strike(ctrl('z'))
		f.wantField(name, "undoing the paste", "one two", "one two")
	}
}

func TestTheMouseInEveryField(t *testing.T) {
	for name, field := range testFields {
		if name == "snippet text" {
			continue // an editor of many lines, whose mouse the form's own tests cover
		}
		f, surface := openField(t, name)
		f.strike(ctrl('a'))
		f.typeText("one two")
		f.model.View()
		x, y := f.find(surface)
		x, y = x+field.at, y+field.row
		again := func() { f.clock.advance(2 * DoubleClickWindow) }
		again()
		f.tap(x+5, y)
		f.tap(x+5, y)
		f.strike(ctrl('c'))
		f.wantField(name, "a double click", "one two", "two")
		f.typeText("2")
		f.wantField(name, "typing over it", "one 2", "two")
		f.model.View()
		f.drag(x, y, [2]int{x + 1, y}, [2]int{x + 3, y + 1})
		f.strike(ctrl('c'))
		f.wantField(name, "dragging", "one 2", "one")
		again()
		f.tap(x+1, y)
		f.strike(ctrl('c'))
		f.typeText("-")
		f.wantField(name, "a click", "o-ne 2", "one")
	}
}

// The keys of a shell that stay reach the fields through the events of the terminal.
func TestShellKeysInFields(t *testing.T) {
	alt := func(r rune) tea.Key { return tea.Key{Code: r, Mod: tea.ModAlt} }
	f := start(t, 60, 3, threeTabs)
	ids := f.tabIDs()
	f.press("ctrl+b", "shift+t")
	f.typeText("my web app") // behind the number, which is the name it had
	f.strike(ctrl('w'), alt('b'), ctrl('k'), ctrl('u'))
	f.typeText("one two")
	f.strike(tea.Key{Code: tea.KeyHome}, alt('f'), alt('d'), ctrl('e'))
	f.typeText("!")
	f.strike(tea.Key{Code: tea.KeyEnter})
	f.want(named(ids[0], "one!"))
}

func TestASecretStaysInItsField(t *testing.T) {
	f := start(t, wide, 24, onePane)
	f.model.texts.read = func() string { return "pass word" }
	d := &dialog{title: "Password", input: &renaming{Line: line.Line{Secret: true}}, buttons: []string{"Go", "Cancel"}}
	f.model.show(d)
	f.strike(ctrl('v'), ctrl('a'), ctrl('c'), ctrl('x'))
	if d.input.String() != "pass word" {
		t.Errorf("text %q", d.input.String())
	}
	if screen := f.screen(); strings.Contains(screen, "pass") || !strings.Contains(screen, "•••••••••") {
		t.Errorf("shows\n%s", screen)
	}
	x, y := f.find("field")
	f.tap(x+2, y)
	f.tap(x+2, y)
	f.strike(ctrl('c'))
	if f.model.texts.copied != "" || len(f.copies)+len(f.local) != 0 {
		t.Errorf("copied %q %q %q", f.model.texts.copied, f.copies, f.local)
	}
	f.strike(tea.Key{Code: tea.KeyBackspace}, ctrl('z'))
	if d.input.String() != "" {
		t.Errorf("undoing gave %q back", d.input.String())
	}
}

func TestSelectionInFieldsScreens(t *testing.T) {
	for name, width := range map[string]int{"wide": wide, "narrow": 40} {
		f := startWindows(t, width, "dark")
		f.press("ctrl+b", "[", "/")
		f.typeText("one two")
		f.strike(tea.Key{Code: tea.KeyLeft, Mod: tea.ModShift}, tea.Key{Code: tea.KeyLeft, Mod: tea.ModShift})
		f.snapshot("field_copymode_" + name)
	}
	f := startWindows(t, wide, "light")
	f.model.renameCurrent()
	f.strike(ctrl('a'))
	f.typeText("中文 name")
	f.strike(tea.Key{Code: tea.KeyHome}, tea.Key{Code: tea.KeyRight, Mod: tea.ModShift})
	f.snapshot("field_tab")
	f.press("esc")
	f.model.renameSpace(f.model.space().ID)
	f.strike(ctrl('a'))
	f.typeText(strings.Repeat("long ", 30))
	f.strike(tea.Key{Code: tea.KeyLeft, Mod: tea.ModShift}, tea.Key{Code: tea.KeyLeft, Mod: tea.ModShift})
	f.snapshot("field_dialog_long")
}
