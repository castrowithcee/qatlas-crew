package ui

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

func allKeys(s *proto.Screen) { s.AllKeys = true }

func (f *fixture) asksAllKeys(want bool) {
	f.t.Helper()
	f.settle()
	got := f.model.View().KeyboardEnhancements
	if got.ReportAllKeysAsEscapeCodes != want || got.ReportAssociatedText != want ||
		!got.ReportEventTypes || !got.ReportAlternateKeys {
		f.t.Errorf("asks for %+v, all keys wanted: %t", got, want)
	}
}

// keysSent are the requests since the last call, keys as "pane code/rune
// action" and anything else by its method.
func (f *fixture) keysSent() []string {
	f.t.Helper()
	var out []string
	for _, r := range f.requests() {
		method, params, _ := strings.Cut(r, " ")
		if method != api.MethodPaneKey {
			out = append(out, method)
			continue
		}
		var p api.PaneKey
		if err := json.Unmarshal([]byte(params), &p); err != nil {
			f.t.Fatal(err)
		}
		name := string(p.Key.Rune)
		if p.Key.Code != api.KeyRune {
			name = map[api.KeyCode]string{api.KeyLeftCtrl: "ctrl", api.KeyLeftShift: "shift", api.KeyEnter: "enter"}[p.Key.Code]
		}
		out = append(out, string(p.Pane)+" "+name+[]string{" down", " repeat", " up"}[p.Key.Action])
	}
	return out
}

func (f *fixture) wantKeys(want ...string) {
	f.t.Helper()
	if got := f.keysSent(); strings.Join(got, ", ") != strings.Join(want, ", ") {
		f.t.Errorf("got  %q\nwant %q", got, want)
	}
}

func down(code rune, text string, mod tea.KeyMod) tea.Msg {
	return tea.KeyPressMsg{Code: code, Text: text, Mod: mod}
}

func up(code rune, text string, mod tea.KeyMod) tea.Msg {
	return tea.KeyReleaseMsg{Code: code, Text: text, Mod: mod}
}

var (
	ctrlDown  = down(tea.KeyLeftCtrl, "", tea.ModCtrl)
	ctrlUp    = up(tea.KeyLeftCtrl, "", tea.ModCtrl)
	shiftDown = down(tea.KeyLeftShift, "", tea.ModShift)
	shiftUp   = up(tea.KeyLeftShift, "", tea.ModShift)
)

func TestTheOuterTerminalFollowsThePane(t *testing.T) {
	f := start(t, wide, 25, twoTabs)
	f.asksAllKeys(false)
	first := f.client.Focused()
	f.show(first, allKeys)
	f.asksAllKeys(true)
	f.send(keys("ctrl+b")...) // the list has the keys
	f.asksAllKeys(false)
	f.send(keys("esc")...)
	f.asksAllKeys(true)
	f.send(keys("ctrl+b")...)
	f.send(keys("n")...) // to a pane that does not want it
	f.asksAllKeys(false)
	f.send(keys("ctrl+b", "p")...)
	f.asksAllKeys(true)
	f.model.show(&dialog{title: "Ask", buttons: []string{"OK"}, picks: []func(*Model){nil}})
	f.send(wakeMsg{})
	f.asksAllKeys(false)
	f.send(keys("esc")...)
	f.asksAllKeys(true)
	f.show(first, nil) // the program changed its mind
	f.asksAllKeys(false)
}

func TestTheOuterTerminalFollowsAPopup(t *testing.T) {
	f := startCommands(t)
	f.send(keys("ctrl+b", "y")...)
	f.settle()
	screen := clienttest.Screen(36, 6)
	screen.AllKeys = true
	f.server.Show(popupID, screen)
	f.asksAllKeys(true)
	f.server.CommandEnded(api.Event{Pane: popupID})
	f.asksAllKeys(false)
}

func TestModifiersReachTheProgramAndNothingElse(t *testing.T) {
	f := start(t, wide, 25, twoTabs)
	pane := string(f.client.Focused())
	f.show(f.client.Focused(), allKeys)
	f.requests()
	f.send(shiftDown, shiftUp)
	f.wantKeys(pane+" shift down", pane+" shift up")

	f.send(keys("ctrl+b")...)
	f.send(shiftDown, shiftUp, down(tea.KeyCapsLock, "", 0), up(tea.KeyCapsLock, "", 0))
	if !f.lists() || f.goList().used {
		t.Error("a modifier is taken for the key after the prefix")
	}
	f.wantKeys()
	f.send(keys("esc")...)

	f.model.show(&dialog{title: "Ask", buttons: []string{"OK"}, picks: []func(*Model){nil}})
	f.send(shiftDown, ctrlDown, ctrlUp, shiftUp)
	if f.model.pop == nil {
		t.Error("a modifier closed the dialog")
	}
	f.wantKeys()
}

func TestLockStatesDoNotChangeTheKeys(t *testing.T) {
	f := start(t, wide, 25, twoTabs)
	tab := f.client.Spaces()[0].Tabs[1].ID
	f.send(down('b', "", tea.ModCtrl|tea.ModNumLock), down('n', "n", tea.ModNumLock|tea.ModCapsLock))
	f.want(`tab.select {"id":"` + string(tab) + `"}`)
}

func TestHeldKeysStayWithTheirPane(t *testing.T) {
	f := start(t, wide, 25, twoTabs)
	pane := string(f.client.Focused())
	f.show(f.client.Focused(), allKeys)
	f.requests()
	f.send(up('x', "x", 0)) // this terminal reports releases
	f.requests()
	f.send(shiftDown, down('a', "A", tea.ModShift), ctrlDown, down('b', "", tea.ModCtrl), down('n', "n", 0))
	f.wantKeys(pane+" shift down", pane+" a down", pane+" ctrl down",
		pane+" ctrl up", pane+" a up", pane+" shift up", "tab.select")
	// The real releases come late, or repeats of what is still held.
	f.send(tea.KeyPressMsg{Code: 'a', Text: "A", Mod: tea.ModShift, IsRepeat: true},
		up('a', "A", tea.ModShift), ctrlUp, shiftUp)
	f.wantKeys()
}

func TestLosingTheFocusLetsGo(t *testing.T) {
	f := start(t, wide, 25, onePane)
	pane := f.client.Focused()
	f.show(pane, func(s *proto.Screen) { s.Mouse = proto.MouseButtons })
	f.requests()
	f.send(up('x', "x", 0))
	f.requests()
	f.send(ctrlDown, down('a', "a", 0), tea.MouseClickMsg{Button: tea.MouseLeft, X: left + 2, Y: 3}, tea.BlurMsg{})
	var got []string
	for _, r := range f.requests() {
		method, params, _ := strings.Cut(r, " ")
		if method == api.MethodPaneMouse {
			var m api.PaneMouse
			if err := json.Unmarshal([]byte(params), &m); err != nil {
				t.Fatal(err)
			}
			method += []string{" down", " up", " move"}[m.Action]
		}
		if method == api.MethodPaneKey && strings.Contains(params, `"action":2`) {
			method += " up"
		}
		got = append(got, method)
	}
	want := "pane.key, pane.key, pane.mouse down, pane.mouse up, pane.key up, pane.key up, client.focus"
	if strings.Join(got, ", ") != want {
		t.Errorf("got %q, want %s", got, want)
	}
}

func TestNothingIsMadeUpWithoutReleases(t *testing.T) {
	f := start(t, wide, 25, onePane)
	pane := string(f.client.Focused())
	f.send(keys("a")...)
	f.send(down('c', "", tea.ModCtrl), tea.BlurMsg{})
	f.wantKeys(pane+" a down", pane+" c down", "client.focus")
}

// The sequences are test cases of herdr (src/raw_input.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.
func TestKittyReportsReachTheProgram(t *testing.T) {
	for input, want := range map[string]api.Key{
		"\x1b[108:76;2:3u": {Rune: 'l', Shifted: 'L', Mods: api.ModShift, Action: api.KeyRelease, Text: "L", FromBytes: true},
		"\x1b[127;3u":      {Code: api.KeyBackspace, Mods: api.ModAlt, FromBytes: true},
	} {
		var decoder uv.EventDecoder
		n, event := decoder.Decode([]byte(input))
		var got api.Key
		switch e := event.(type) {
		case uv.KeyPressEvent:
			got, _ = wireKey(tea.Key(e), false)
		case uv.KeyReleaseEvent:
			got, _ = wireKey(tea.Key(e), true)
		}
		if n != len(input) || got != want {
			t.Errorf("%q: %d bytes, %+v, want %+v", input, n, got, want)
		}
	}
}
