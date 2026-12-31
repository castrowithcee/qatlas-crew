package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var keysByName = map[string]rune{
	"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp, "down": tea.KeyDown, "tab": tea.KeyTab,
	"f6": tea.KeyF6, "esc": tea.KeyEscape, "enter": tea.KeyEnter, "backspace": tea.KeyBackspace, "space": tea.KeySpace,
}

// keys returns presses as a terminal without a keyboard protocol sends them.
func keys(names ...string) []tea.Msg {
	var out []tea.Msg
	for _, name := range names {
		k := tea.Key{}
		if rest, ok := strings.CutPrefix(name, "ctrl+"); ok {
			k.Mod, name = tea.ModCtrl, rest
		}
		if rest, ok := strings.CutPrefix(name, "shift+"); ok {
			k.Mod, k.Text, name = k.Mod|tea.ModShift, strings.ToUpper(rest), rest
		}
		if code, ok := keysByName[name]; ok {
			k.Code, k.Text = code, ""
		} else {
			k.Code = rune(name[0])
			if k.Mod == 0 {
				k.Text = name
			}
		}
		out = append(out, tea.KeyPressMsg(k))
	}
	return out
}

func key(name string) tea.Key { return tea.Key(keys(name)[0].(tea.KeyPressMsg)) }

func typed(id state.ID, text string) string {
	return fmt.Sprintf(`pane.key {"pane":%q,"key":{"rune":%d,"text":%q,"from_bytes":true}}`, id, text[0], text)
}

func TestKeysGoToTheProgram(t *testing.T) {
	f := start(t, wide, 25, onePane)
	id := f.client.Focused()
	prefix := fmt.Sprintf(`pane.key {"pane":%q,"key":{"rune":98,"mods":2,"from_bytes":true}}`, id)
	f.send(keys("a", "ctrl+b", "ctrl+b", "b")...)
	f.want(typed(id, "a"), prefix, typed(id, "b"))
	f.send(keys("ctrl+b", "esc", "ctrl+b", "y", "esc", "z")...) // neither esc nor an unknown key reaches the program
	f.want(typed(id, "z"))

	// Of a key that did not go to the program, nothing does.
	b := key("ctrl+b")
	f.send(tea.KeyPressMsg(b), tea.KeyReleaseMsg(b))
	held := key("z")
	f.send(tea.KeyPressMsg(held))
	held.IsRepeat = true
	f.send(tea.KeyPressMsg(held), tea.KeyReleaseMsg(held))
	f.want()
	f.send(tea.KeyPressMsg(key("z")), tea.KeyPressMsg(held), tea.KeyReleaseMsg(key("z")))
	if got := f.requests(); len(got) != 3 || !strings.Contains(got[1], `"action":1`) || !strings.Contains(got[2], `"action":2`) {
		t.Errorf("got %v", got)
	}
}

// Shift itself is a key press in some terminals.
func TestShiftKeepsThePrefix(t *testing.T) {
	f := start(t, wide, 25, twoTabs)
	shift := tea.Key{Code: tea.KeyLeftShift, Mod: tea.ModShift}
	f.send(keys("ctrl+b")...)
	f.send(tea.KeyPressMsg(shift), keys("shift+x")[0], tea.KeyReleaseMsg(shift))
	if got := f.requests(); len(got) != 1 || !strings.HasPrefix(got[0], "tab.close") {
		t.Errorf("got %v", got)
	}
}

// What is typed right after a split belongs to the new pane.
func TestInputKeepsItsOrder(t *testing.T) {
	f := start(t, wide, 25, onePane)
	first := f.client.Focused()
	f.send(keys("a", "ctrl+b", "v", "b")...)
	f.send(tea.PasteMsg{Content: "paste"})
	f.send(keys("ctrl+b", "h", "c")...)
	f.settle()
	stacks := f.stacks()
	second := f.tabPane(stacks[1])
	f.want(
		typed(first, "a"),
		fmt.Sprintf(`stack.split {"stack":%q,"direction":"right","focus":true}`, stacks[0]),
		typed(second, "b"),
		fmt.Sprintf(`pane.paste {"pane":%q,"text":"paste"}`, second),
		target2(api.MethodStackFocus, stacks[0]),
		typed(first, "c"),
	)
}

func TestLongPasteIsSplit(t *testing.T) {
	f := start(t, wide, 25, onePane)
	text := strings.Repeat("ä€", pasteChunk/4)
	f.send(tea.PasteMsg{Content: text})
	got := f.requests()
	if len(got) != 2 {
		t.Fatalf("%d requests", len(got))
	}
	joined := ""
	for _, r := range got {
		if strings.Contains(r, "\ufffd") {
			t.Error("a character was cut")
		}
		_, r, _ = strings.Cut(r, `"text":"`)
		joined += strings.TrimSuffix(r, `"}`)
	}
	if joined != text {
		t.Error("the text changed")
	}
}

func TestRefusalRingsTheBell(t *testing.T) {
	f := start(t, wide, 25, onePane)
	f.server.Refuse(api.MethodStackSplit, api.CodeInvalid)
	f.send(keys("ctrl+b", "v")...)
	f.settle()
	if f.bells != 1 {
		t.Errorf("%d bells", f.bells)
	}
}

func TestTerminalFocusAndSize(t *testing.T) {
	f := start(t, wide, 25, onePane)
	f.send(tea.BlurMsg{}, tea.FocusMsg{}, tea.WindowSizeMsg{Width: 100 + left, Height: 30}, tea.WindowSizeMsg{Width: 100 + left, Height: 30})
	f.want(`client.focus {"focused":false}`, `client.focus {"focused":true}`, `client.resize {"cols":100,"rows":27}`)
}

func TestLastSpaceEndsTheClient(t *testing.T) {
	f := start(t, wide, 25, onePane)
	f.server.Change(func(s *state.Session) {
		if err := s.CloseSpace(s.Spaces[0].ID); err != nil {
			t.Error(err)
		}
	})
	for !f.model.done {
		<-f.client.Wake()
		f.send(wakeMsg{})
	}
	if f.model.err != ErrNoSpace {
		t.Errorf("got %v", f.model.err)
	}
}

func TestWireKey(t *testing.T) {
	tests := []struct {
		in   tea.Key
		want api.Key
	}{
		{tea.Key{Code: tea.KeyF12, Mod: tea.ModCtrl | tea.ModCapsLock}, api.Key{Code: api.KeyF1 + 11, Mods: api.ModCtrl}},
		{tea.Key{Code: tea.KeyTab, Mod: tea.ModShift}, api.Key{Code: api.KeyTab, Mods: api.ModShift}},
		{tea.Key{Code: tea.KeyKp5, Text: "5"}, api.Key{Rune: '5', Text: "5"}},
		{tea.Key{Code: tea.KeyKpEnter}, api.Key{Code: api.KeyEnter}},
		{tea.Key{Code: tea.KeySpace, Text: " "}, api.Key{Rune: ' ', Text: " "}},
		{tea.Key{Code: tea.KeyExtended, Text: "e\u0301"}, api.Key{Rune: 'e', Text: "e\u0301"}},
		{tea.Key{Code: 'a', ShiftedCode: 'A', Text: "A", Mod: tea.ModShift, IsRepeat: true},
			api.Key{Rune: 'a', Shifted: 'A', Text: "A", Mods: api.ModShift, Action: api.KeyRepeat}},
	}
	for _, tt := range tests {
		tt.want.FromBytes = true
		if got, ok := wireKey(tt.in, false); !ok || got != tt.want {
			t.Errorf("%v became %+v, want %+v", tt.in, got, tt.want)
		}
	}
	if _, ok := wireKey(tea.Key{Code: tea.KeyIsoLevel3Shift}, false); ok {
		t.Error("the server got a key it does not know")
	}
}

func TestKeyName(t *testing.T) {
	tests := map[string]tea.Key{
		"-":       {Code: '-', Text: "-"},
		"shift+x": {Code: 'X', Text: "X"},
		"7":       {Code: '7', ShiftedCode: '/', Text: "7"},
		"/":       {Code: '7', ShiftedCode: '/', Text: "/", Mod: tea.ModShift},
		"ctrl+b":  {Code: 'и', BaseCode: 'b', Mod: tea.ModCtrl | tea.ModNumLock},
	}
	for want, k := range tests {
		if got := keyName(k); got != want {
			t.Errorf("%+v is named %q, want %q", k, got, want)
		}
	}
}

func TestRepairShift(t *testing.T) {
	german := tea.Key{Code: 'z', BaseCode: 'y', ShiftedCode: 'y', Text: "y", Mod: tea.ModShift}
	if got := repairShift(german, ""); got.Text != "Z" || got.ShiftedCode != 0 {
		t.Errorf("got %+v", got)
	}
	plain := tea.Key{Code: 'a', ShiftedCode: 'A', Text: "A", Mod: tea.ModShift}
	if got := repairShift(plain, "x"); got != plain {
		t.Errorf("got %+v", got)
	}
}

func TestBellOfAProgramRings(t *testing.T) {
	f := start(t, wide, 25, onePane)
	f.server.Ring(f.client.Focused())
	f.settle()
	if f.bells != 1 {
		t.Errorf("%d bells", f.bells)
	}
	f.settle()
	if f.bells != 1 {
		t.Errorf("%d bells after more news", f.bells)
	}
}
