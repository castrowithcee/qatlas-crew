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
	"esc": tea.KeyEscape, "enter": tea.KeyEnter, "backspace": tea.KeyBackspace,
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

// prefixCases says what a key after the prefix asks for in a session whose
// first tab has the panes 1, 2 and 3, 1 focused, and which has a second tab.
var prefixCases = map[string]string{
	"h": `pane.focus_direction {"pane":"$1","direction":"left"}`,
	"j": `pane.focus_direction {"pane":"$1","direction":"down"}`,
	"k": `pane.focus_direction {"pane":"$1","direction":"up"}`,
	"l": `pane.focus_direction {"pane":"$1","direction":"right"}`,

	"left":  `pane.focus_direction {"pane":"$1","direction":"left"}`,
	"down":  `pane.focus_direction {"pane":"$1","direction":"down"}`,
	"up":    `pane.focus_direction {"pane":"$1","direction":"up"}`,
	"right": `pane.focus_direction {"pane":"$1","direction":"right"}`,

	"shift+h": `pane.swap {"pane":"$1","direction":"left"}`,
	"shift+j": `pane.swap {"pane":"$1","direction":"down"}`,
	"shift+k": `pane.swap {"pane":"$1","direction":"up"}`,
	"shift+l": `pane.swap {"pane":"$1","direction":"right"}`,

	"tab":     `pane.focus {"id":"$2"}`,
	"v":       `pane.split {"pane":"$1","direction":"right","focus":true}`,
	"-":       `pane.split {"pane":"$1","direction":"down","focus":true}`,
	"x":       `pane.close {"id":"$1"}`,
	"z":       `pane.zoom {"id":"$1"}`,
	"c":       `tab.create {"space":"$space","focus":true}`,
	"n":       `tab.select {"id":"$tab2"}`,
	"p":       `tab.select {"id":"$tab2"}`,
	"shift+x": `tab.close {"id":"$tab1"}`,
	"q":       "",
	"f":       `client.resize {"cols":106,"rows":25}`,
	"b":       `client.resize {"cols":102,"rows":24}`,
	"shift+n": `dir.list {}`,
	"a":       "", // there is no area
	"d":       "",
	"shift+t": "", // edits the name in place
	"1":       "", // is open
	"2":       `tab.select {"id":"$tab2"}`,
	"3":       "", "4": "", "5": "", "6": "", "7": "", "8": "", "9": "",
}

func twoTabs(s *state.Session) {
	panes(s)
	_, _ = s.NewTab(s.Spaces[0].ID, "", "")
}

func TestPrefixKeys(t *testing.T) {
	if len(prefixCases) != len(prefixKeys) {
		t.Errorf("%d cases for %d keys", len(prefixCases), len(prefixKeys))
	}
	for name, action := range prefixKeys {
		t.Run(name, func(t *testing.T) {
			if actions[action] == nil {
				t.Fatalf("no action %s", action)
			}
			f := start(t, wide, 25, twoTabs)
			ids, sp := f.paneIDs(), f.client.Spaces()[0]
			want, ok := prefixCases[name]
			if !ok {
				t.Fatal("no case")
			}
			want = strings.NewReplacer(
				"$1", string(ids[0]), "$2", string(ids[1]), "$space", string(sp.ID),
				"$tab1", string(sp.Tabs[0].ID), "$tab2", string(sp.Tabs[1].ID),
			).Replace(want)
			f.send(keys("ctrl+b", name)...)
			if f.model.done != (name == "q") {
				t.Errorf("done is %t", f.model.done)
			}
			if want == "" {
				f.want()
			} else {
				f.want(want)
			}
		})
	}
}

func typed(id state.ID, text string) string {
	return fmt.Sprintf(`pane.key {"pane":%q,"key":{"rune":%d,"text":%q,"from_bytes":true}}`, id, text[0], text)
}

func TestKeysGoToTheProgram(t *testing.T) {
	f := start(t, wide, 25, onePane)
	id := f.client.Focused()
	prefix := fmt.Sprintf(`pane.key {"pane":%q,"key":{"rune":98,"mods":2,"from_bytes":true}}`, id)
	f.send(keys("a", "ctrl+b", "ctrl+b", "b")...)
	f.want(typed(id, "a"), prefix, typed(id, "b"))
	f.send(keys("ctrl+b", "esc", "ctrl+b", "y", "z")...) // neither esc nor an unknown key reaches the program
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
	second := f.paneIDs()[1]
	f.want(
		typed(first, "a"),
		fmt.Sprintf(`pane.split {"pane":%q,"direction":"right","focus":true}`, first),
		typed(second, "b"),
		fmt.Sprintf(`pane.paste {"pane":%q,"text":"paste"}`, second),
		fmt.Sprintf(`pane.focus_direction {"pane":%q,"direction":"left"}`, second),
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

func TestCloseRefusesTheLastOfASpace(t *testing.T) {
	f := start(t, wide, 25, onePane)
	f.send(keys("ctrl+b", "x", "ctrl+b", "shift+x")...)
	f.want()
	if f.bells != 2 {
		t.Errorf("%d bells", f.bells)
	}
	f.server.Refuse(api.MethodPaneSplit, api.CodeInvalid)
	f.send(keys("ctrl+b", "v")...)
	f.settle()
	if f.bells != 3 {
		t.Error("a refused split is silent")
	}
}

func TestTerminalFocusAndSize(t *testing.T) {
	f := start(t, wide, 25, onePane)
	f.send(tea.BlurMsg{}, tea.FocusMsg{}, tea.WindowSizeMsg{Width: 100 + left, Height: 30}, tea.WindowSizeMsg{Width: 100 + left, Height: 30})
	f.want(`client.focus {"focused":false}`, `client.focus {"focused":true}`, `client.resize {"cols":100,"rows":29}`)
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
