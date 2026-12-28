package overview

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"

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

func TestDesktopKeysAndTheMouseInTheFilter(t *testing.T) {
	f := start(t, 120, 34, many(3))
	f.load()
	host := &desk{Host: f.area.host, area: f.area}
	f.area.host = host
	want := func(what, text, copied string) {
		t.Helper()
		if got := f.area.at.query.String(); got != text || host.copied != copied {
			t.Errorf("%s: text %q, copied %q", what, got, host.copied)
		}
	}
	ctrl := func(r rune) tea.Msg { return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl} }
	f.press("/", "o", "n", "e", " ", "t", "w", "o")
	f.send(ctrl('c'))
	want("copying nothing", "one two", "")
	f.send(tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift}, ctrl('c'))
	want("shift and an arrow", "one two", "o")
	f.send(ctrl('a'), ctrl('x'))
	want("cutting", "", "one two")
	f.send(ctrl('z'))
	want("undoing", "one two", "one two")
	f.send(ctrl('y'), ctrl('v'))
	want("redoing and pasting", "one two", "one two")
	f.press("enter")

	text, _, _ := look.SearchText(f.area.iconStyles(), 40, look.SearchHeight)
	x, y := 120-f.area.width+text, 2
	at := func(x, y int) tea.Mouse { return tea.Mouse{Button: tea.MouseLeft, X: x, Y: y} }
	f.send(tea.MouseClickMsg(at(x+5, y)), tea.MouseReleaseMsg(at(x+5, y)), tea.MouseClickMsg(at(x+5, y)), tea.MouseReleaseMsg(at(x+5, y)), ctrl('c'))
	want("a double click", "one two", "two")
	f.send(tea.MouseClickMsg(at(x, y)), tea.MouseMotionMsg(at(x+3, y+4)), tea.MouseReleaseMsg(at(x+3, y+4)), ctrl('c'))
	want("dragging", "one two", "one")
	f.send(tea.MouseClickMsg(at(x+1, y)), tea.MouseReleaseMsg(at(x+1, y)))
	f.press("!")
	want("a click", "o!ne two", "one")
}
