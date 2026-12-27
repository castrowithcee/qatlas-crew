package ui

import (
	"bytes"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// A question for a secret is answered or given up once, never on another machine, and what was typed is wiped.
func TestSecretIsWiped(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		var got string
		f.on("area:files")
		f.settle()
		of := f.model.activeArea()
		ask := func() []byte {
			got, f.areas[0].text = "", ""
			areaHost{f.model, of}.AskSecret(SecretQuestion{
				Title: "Password for sudo", Accept: "Open", Cancel: loadedMsg{"Files given up"},
				Answer: func(secret []byte) tea.Msg { got = string(secret); return loadedMsg{"Files answered"} },
			})
			f.send(tea.PasteMsg{Content: "hunter-moon\n"})
			if s := f.model.secret; !strings.Contains(s.input.String(), "***********") || string(s.value) != "hunter-moon" {
				t.Fatalf("typed %q, shown as %q", s.value, s.input.String())
			}
			return f.model.secret.value
		}
		want := func(what string, typed []byte, answer, text string) {
			t.Helper()
			f.settle()
			if got != answer || f.areas[0].text != text || f.model.pop != nil || f.model.secret != nil {
				t.Errorf("%s: answer %q, the area got %q", what, got, f.areas[0].text)
			}
			if len(bytes.Trim(typed[:cap(typed)], "\x00")) > 0 {
				t.Errorf("%s: what was typed stays in memory", what)
			}
		}
		typed := ask()
		f.send(tea.KeyPressMsg{Code: tea.KeyEnter})
		want("enter", typed, "hunter-moon", "Files answered")
		typed = ask()
		f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
		want("esc", typed, "", "Files given up")
		typed = ask()
		f.goTo("one")
		f.opened()
		want("another machine", typed, "", "Files given up")
		if f.areas[1].text != "" {
			t.Errorf("the area of the other machine got %q", f.areas[1].text)
		}
	})
}

// The keys and the mouse work as in every field, on the bytes behind the marks.
func TestSecretIsEdited(t *testing.T) {
	f := start(t, wide, 24, onePane)
	f.offer(&testArea{title: "Files"})
	f.on("area:files")
	f.settle()
	areaHost{f.model, f.model.activeArea()}.AskSecret(SecretQuestion{
		Title: "Password for sudo", Accept: "Open", Answer: func([]byte) tea.Msg { return nil },
	})
	want := func(what, value string) {
		t.Helper()
		s := f.model.secret
		if s == nil {
			t.Fatalf("%s: the question is gone", what)
		}
		if got := string(s.value); got != value || len(s.input.String()) != len([]rune(value)) {
			t.Errorf("%s: %q behind %q, want %q", what, got, s.input.String(), value)
		}
		if rest := s.value[len(s.value):cap(s.value)]; len(bytes.Trim(rest, "\x00")) > 0 {
			t.Errorf("%s: left %q in memory", what, bytes.Trim(rest, "\x00"))
		}
	}
	left, shiftLeft := tea.Key{Code: tea.KeyLeft}, tea.Key{Code: tea.KeyLeft, Mod: tea.ModShift}
	f.typeText("grüß dich")
	f.strike(left, left, left, left)
	f.typeText("中")
	want("typing in the middle", "grüß 中dich")
	f.strike(shiftLeft, shiftLeft, shiftLeft)
	f.typeText("x")
	want("typing over a selection", "grüxdich")
	f.strike(tea.Key{Code: tea.KeyBackspace}, tea.Key{Code: tea.KeyDelete})
	want("deleting on both sides", "grüich")
	f.model.texts.read = func() string { return "–\n" }
	f.strike(tea.Key{Code: tea.KeyHome}, ctrl('v'))
	want("pasting", "–grüich")
	f.strike(ctrl('z'), ctrl('y'), ctrl('a'), ctrl('c'), ctrl('x'))
	want("copying and undoing", "–grüich")
	x, y := f.find("field")
	f.tap(x+1, y)
	f.strike(tea.Key{Code: tea.KeyDelete})
	want("a click", "grüich")
	f.tap(x+3, y)
	f.tap(x+3, y)
	f.strike(ctrl('c'), tea.Key{Code: tea.KeyBackspace})
	want("a double click", "")
	if f.model.texts.copied != "" || len(f.copies) != 0 {
		t.Errorf("copied %q %q", f.model.texts.copied, f.copies)
	}
	f.typeText(strings.Repeat("ü", maxSecret))
	want("too much", strings.Repeat("ü", maxSecret/2))
}
