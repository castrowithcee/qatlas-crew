package files

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// desk is a frame with a clipboard of its own.
type desk struct {
	ui.Host
	area   *Area
	copied string
}

func (d *desk) Copy(text string) { d.copied = text }
func (d *desk) Paste()           { d.area.Update(tea.PasteMsg{Content: d.copied}) }

func TestDesktopKeysInTheFile(t *testing.T) {
	d := demo()
	d.files[key(d.root, mainGo)] = api.FileContent{Status: api.FileText, Text: "one", Size: 3}
	f := editing(t, 100, 24, d, mainGo)
	host := &desk{Host: f.area.host, area: f.area}
	f.area.host = host
	want := func(what, text, copied string) {
		t.Helper()
		if got, _ := f.area.at.edit.editor.Snapshot(); got != text || host.copied != copied {
			t.Errorf("%s: text %q, copied %q", what, got, host.copied)
		}
	}
	f.press(ctrl('c'))
	want("copying nothing", "one", "")
	f.press(ctrl('a'), ctrl('c'), ctrl('v'))
	want("copying, then pasting over it", "one", "one")
	f.press(ctrl('v'))
	want("pasting behind it", "oneone", "one")
	f.press(ctrl('a'), ctrl('x'))
	want("cutting", "", "oneone")
	f.press(ctrl('z'))
	want("undoing", "oneone", "oneone")
	f.press(ctrl('y'))
	want("redoing", "", "oneone")
	f.press(ctrl('v'), ctrl('f'))
	f.type_("x")
	want("typing into the search", "oneone", "oneone")
}

func TestDesktopKeysAndTheMouseInTheSearch(t *testing.T) {
	f := opened(t, 100, 24, demo())
	host := &desk{Host: f.area.host, area: f.area}
	f.area.host = host
	want := func(what, text, copied string) {
		t.Helper()
		if got := f.area.at.grep.input.String(); got != text || host.copied != copied {
			t.Errorf("%s: text %q, copied %q", what, got, host.copied)
		}
	}
	f.click("Find text")
	f.type_("one two")
	f.press(ctrl('c'))
	want("copying nothing", "one two", "")
	f.press(tea.Key{Code: tea.KeyLeft, Mod: tea.ModShift}, ctrl('c'))
	want("shift and an arrow", "one two", "o")
	f.press(ctrl('a'), ctrl('x'))
	want("cutting", "", "one two")
	f.press(ctrl('z'))
	want("undoing", "one two", "one two")
	f.press(ctrl('y'), ctrl('v'))
	want("redoing and pasting", "one two", "one two")

	x, y := f.at("one two")
	f.second = true
	f.tap(x+5, y)
	f.second = false
	f.press(ctrl('c'))
	want("a double click", "one two", "two")
	if v := f.model.View().Content; !strings.Contains(ansi.Strip(v), "Text: one two") {
		t.Errorf("shows\n%s", v)
	}
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x + 3, Y: y + 2}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x + 3, Y: y + 2})
	f.press(ctrl('c'))
	want("dragging", "one two", "one")
	f.press(enter)
	f.tap(x+3, y) // back into the field
	f.type_("!")
	want("a click", "one! two", "one")
}

func TestTheSearchTakesNoMoreThanTheServer(t *testing.T) {
	f := opened(t, 100, 24, demo())
	f.click("Find text")
	f.send(tea.PasteMsg{Content: strings.Repeat("x", maxQuery+1)})
	f.type_("y")
	if got := f.area.at.grep.input.String(); got != strings.Repeat("x", maxQuery) {
		t.Errorf("%d characters", len(got))
	}
}
