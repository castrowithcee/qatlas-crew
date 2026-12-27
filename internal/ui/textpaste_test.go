package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func ctrl(r rune) tea.Key { return tea.Key{Code: r, Mod: tea.ModCtrl} }

// strike sends a key as terminals report it that also tell repeats and releases.
func (f *fixture) strike(keys ...tea.Key) {
	for _, k := range keys {
		f.send(tea.KeyPressMsg(k), tea.KeyReleaseMsg(k))
	}
}

func TestDesktopKeysInThePrompt(t *testing.T) {
	f, _ := claude(t, wide, 24)
	f.model.copy = func(string) {}
	f.press("ctrl+e")
	f.settle()
	f.server.Requests()
	texts := &f.model.texts
	texts.read = func() string { return "" }

	f.strike(ctrl('c'))
	if texts.copied != "" || f.promptText() != promptText {
		t.Errorf("without a selection: copied %q, text %q", texts.copied, f.promptText())
	}
	f.strike(ctrl('a'), ctrl('c'), ctrl('c'))
	if texts.copied != promptText || f.promptText() != promptText {
		t.Errorf("copied %q, text %q", texts.copied, f.promptText())
	}
	f.strike(ctrl('x'))
	if got := f.promptText(); got != "" {
		t.Errorf("after cutting: %q", got)
	}
	f.strike(ctrl('z'))
	if got := f.promptText(); got != promptText {
		t.Errorf("after undoing: %q", got)
	}
	f.strike(ctrl('y'))
	if got := f.promptText(); got != "" {
		t.Errorf("after redoing: %q", got)
	}
	f.strike(ctrl('v'))
	if got := f.promptText(); got != promptText {
		t.Errorf("what was copied here: %q", got)
	}
	texts.read = func() string { return "new" }
	f.strike(ctrl('a'), ctrl('v'))
	if got := f.promptText(); got != "new" {
		t.Errorf("from the clipboard: %q", got)
	}
	repeat := ctrl('v')
	repeat.IsRepeat = true
	f.send(tea.KeyPressMsg(repeat))
	if got := f.promptText(); got != "newnew" {
		t.Errorf("a repeated key: %q", got)
	}
	f.strike(tea.Key{Code: 'a', Mod: tea.ModAlt}, tea.Key{Code: 'x', Mod: tea.ModCtrl}, tea.Key{Code: 'z', Mod: tea.ModAlt})
	if got := f.promptText(); got != "newnew" {
		t.Errorf("the keys with alt: %q", got)
	}
	if got := f.requests(); len(got) != 0 {
		t.Errorf("the program got %q", got)
	}
}

// What is typed while the clipboard is read belongs behind it.
func TestInputWaitsForThePaste(t *testing.T) {
	f, _ := claude(t, wide, 24)
	f.press("ctrl+e")
	f.settle()
	f.model.texts.read = func() string { return "pasted" }
	f.strike(ctrl('a'))
	_, read := f.model.Update(tea.KeyPressMsg(ctrl('v')))
	f.send(tea.KeyPressMsg(tea.Key{Code: '!', Text: "!"}))
	if got := f.promptText(); got != promptText {
		t.Errorf("typed before the paste: %q", got)
	}
	f.run(read)
	if got := f.promptText(); got != "pasted!" {
		t.Errorf("got %q", got)
	}
}

// The paste is for the window that asked, never for the program below it.
func TestPasteOfAClosedWindow(t *testing.T) {
	f, _ := claude(t, wide, 24)
	f.press("ctrl+e")
	f.settle()
	f.server.Requests()
	f.model.texts.read = func() string { return "pasted" }
	_, read := f.model.Update(tea.KeyPressMsg(ctrl('v')))
	f.model.prompts = nil
	f.run(read)
	if got := f.requests(); len(got) != 0 {
		t.Errorf("the program got %q", got)
	}
}

// An area gets the paste through its host, unless its space changed meanwhile.
func TestPasteIntoAnArea(t *testing.T) {
	f := start(t, 60, 8, spacesNamed("api", "web"))
	files := &testArea{title: "Files", available: true}
	f.model.areas.list = []Area{files}
	f.send(wakeMsg{})
	f.on("area:1")
	f.model.texts.read = func() string { return "pasted" }
	host := areaHost{f.model, 1, f.model.areas.set}
	files.take()

	host.Paste()
	f.run(f.model.finish())
	f.took(files, "paste pasted")

	host.Paste()
	read := f.model.finish()
	other := f.space("web").ID
	if shown, _ := f.model.client.Tab(); shown.ID == other {
		other = f.space("api").ID
	}
	f.model.client.Act(api.MethodSpaceSelect, api.Target{ID: other})
	f.settle()
	files.take()
	f.run(read)
	f.took(files)
}
