package git

import (
	"testing"

	tea "charm.land/bubbletea/v2"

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

func TestDesktopKeysInTheMessage(t *testing.T) {
	f := opened(t, 120, 24, staged())
	f.press(letter('c'))
	f.send(tea.PasteMsg{Content: "one"})
	f.settle()
	c := f.area.at.views[0].(*changes)
	host := &desk{Host: f.area.host, area: f.area}
	f.area.host = host
	want := func(what, text, copied string) {
		t.Helper()
		if got, _ := c.writing.editor.Snapshot(); got != text || host.copied != copied {
			t.Errorf("%s: text %q, copied %q", what, got, host.copied)
		}
	}
	ctrl := func(r rune) tea.Key { return tea.Key{Code: r, Mod: tea.ModCtrl} }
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
	f.press(letter('x'))
	want("typing into the search", "oneone", "oneone")
}
