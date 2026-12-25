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
		ask := func() []byte {
			got, f.areas[0].text = "", ""
			areaHost{f.model, 1, f.model.areas.set}.AskSecret(SecretQuestion{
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
		want("another machine", typed, "", "Files given up")
		if f.areas[1].text != "" {
			t.Errorf("the area of the other machine got %q", f.areas[1].text)
		}
	})
}
