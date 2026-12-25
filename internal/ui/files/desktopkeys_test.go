package files

import (
	"testing"

	tea "charm.land/bubbletea/v2"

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
