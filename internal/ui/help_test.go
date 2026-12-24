package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// listed are the lines of the open list, without the blanks between the keys
// and the text.
func (f *fixture) listed() []string {
	f.t.Helper()
	list, ok := f.model.pop.(*searchList)
	if !ok {
		f.t.Fatalf("no list is open: %T", f.model.pop)
	}
	var out []string
	for _, row := range list.layout(f.model).rows {
		var line strings.Builder
		for _, s := range row {
			line.WriteString(s.text)
		}
		out = append(out, strings.Join(strings.Fields(line.String()), " "))
	}
	return out
}

func (f *fixture) wantListed(want ...string) {
	f.t.Helper()
	if got := f.listed(); !slices.Equal(got, want) {
		f.t.Errorf("list = %q, want %q", got, want)
	}
}

func TestKeyListHasEveryActionOnce(t *testing.T) {
	f := start(t, wide, 24, onePane)
	times := map[string]int{}
	for _, h := range f.model.keyHelps() {
		times[h.group+"/"+h.text]++
		if h.keys == "" {
			t.Errorf("%q names no key and does not say so", h.text)
		}
	}
	for _, a := range config.Actions {
		want := 1
		if a.Hidden {
			want = 0
		}
		if n := times[string(a.Group)+"/"+a.Help]; n != want {
			t.Errorf("%s: %d times in its group, want %d", a.Name, n, want)
		}
	}
}

func TestKeyListSearch(t *testing.T) {
	f := start(t, wide, 24, onePane)
	f.press("ctrl+b", "?")
	f.typeText("SPACE clo")
	f.wantListed("Spaces and tabs", "ctrl+b shift+d Close the space")
	f.press("esc", "ctrl+b", "?")
	f.send(tea.PasteMsg{Content: "ctrl+b 1"})
	f.wantListed("Spaces and tabs", "ctrl+b 1 to 9 Tab by number")
	f.press("esc", "ctrl+b", "?")
	f.typeText("not set by number")
	f.wantListed("Spaces and tabs", "not set Space by number", "not set Agent by number")
	f.typeText("nonsense")
	f.wantListed()
	if !strings.Contains(f.screen(), "Nothing matches.") {
		t.Errorf("no word about it:\n%s", f.screen())
	}
	f.requests()
	f.press("esc")
	f.asks("")
	f.want() // nothing reached the program
}

func TestKeyListShowsOwnKeys(t *testing.T) {
	f := start(t, wide, 24, onePane)
	cfg, probs := config.Parse("config.yaml", []byte(`format: 1
prompt_key: ""
keys:
  prefix: [ctrl+a, alt+x]
  zoom: [ctrl+alt+z, prefix+y, prefix+shift+y]
  switch_tab: alt+1..9
  close_pane: ""
commands:
  - key: prefix+i
    command: run it
  - key: ctrl+alt+g
    command: lazygit
    description: Git
`))
	if len(probs) != 0 {
		t.Fatal(probs)
	}
	f.model.side.Prompts = &Prompts{Key: func() string { return cfg.PromptKey }, Keys: cfg.Keymap}
	f.press("ctrl+a", "?")
	got := f.listed()
	for _, want := range []string{
		"ctrl+a ctrl+a Send ctrl+a to the program", "alt+x alt+x Send alt+x to the program",
		"ctrl+alt+z or ctrl+a y, shift+y", "alt+1 to alt+9 Tab by number", "not set Close the pane",
		"not set Edit the prompt of an agent", "Your commands", "ctrl+a i run it", "ctrl+alt+g Git",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("no line %q in %q", want, got)
		}
	}
}

func TestKeyListByMouse(t *testing.T) {
	f := start(t, wide, 16, onePane)
	list := func() *searchList { l, _ := f.model.pop.(*searchList); return l }
	for _, id := range []string{"choice:0", "popupclose"} {
		f.press("ctrl+b", "?")
		f.on(id)
		f.asks("")
	}
	f.press("ctrl+b", "?")
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: wide / 2, Y: 8})
	if list().first == 0 {
		t.Error("the wheel does not scroll")
	}
	f.typeText("z")
	if list().first != 0 {
		t.Error("a new search does not start at its first match")
	}
	f.tap(wide/2, 8) // a line is no button
	f.asks("Keys")
	f.tap(0, 0)
	f.asks("")
}

func TestKeyListScreens(t *testing.T) {
	f := start(t, wide, 24, onePane)
	f.press("ctrl+b", "?")
	f.snapshot("keys")
	for range 6 {
		f.send(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	f.snapshot("keys_end")
	f.typeText("pane left")
	f.snapshot("keys_search")
	f.send(tea.WindowSizeMsg{Width: 40, Height: 24})
	f.snapshot("keys_search_small")
	for w := range 12 {
		for h := range 12 {
			f.send(tea.WindowSizeMsg{Width: w, Height: h})
			f.model.View()
		}
	}
}
