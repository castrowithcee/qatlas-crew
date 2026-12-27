package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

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
		for _, s := range row.spans {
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

const pageSettings = `format: 1
prompt_key: alt+e
image_paste_key: alt+v
keys:
  prefix: [ctrl+a, alt+x]
  zoom: [ctrl+alt+z, prefix+y, prefix+shift+y]
  switch_tab: alt+1..9
  split_vertical: prefix+v
  navigate_pane_left: a
  help: prefix+?
commands:
  - key: prefix+i
    command: run it
  - key: ctrl+alt+g
    command: lazygit
    description: Git
`

// bindingLine is what the page says in the line of an action.
func bindingLine(action string) string {
	if text, ok := map[string]string{"navigate_workspace_up": "Mark the space above",
		"navigate_workspace_down": "Mark the space below", "navigate_pane_left": "Group on the left",
		"navigate_pane_down": "Group below", "navigate_pane_up": "Group above",
		"navigate_pane_right": "Group on the right"}[action]; ok {
		return text
	}
	i := slices.IndexFunc(config.Actions, func(a config.Action) bool { return a.Name == action })
	return config.Actions[i].Help
}

// Every key of the keymap is on the page once, in the line of what it does.
func TestKeyListHasEveryBindingOnce(t *testing.T) {
	f := start(t, wide, 24, onePane)
	f.readKeys(pageSettings)
	keys, helps := f.model.keymap(), f.model.keyHelps()
	want := func(text, key string) {
		t.Helper()
		var found []string
		for _, h := range helps {
			if h.text == text {
				found = append(found, h.keys)
			}
		}
		if len(found) != 1 || !strings.Contains(found[0], key) {
			t.Errorf("%q: %q, want one line with %q", text, found, key)
		}
	}
	for _, b := range append(slices.Clone(keys.Bound), keys.Navigate...) {
		if b.Index > 1 && b.Index < 9 { // a range stands as one
			continue
		}
		want(bindingLine(b.Action), b.Key)
	}
	for _, c := range keys.Commands {
		want(commandLabel(c), c.Key)
	}
	want("Actions, search for anything", "ctrl+space")
	want("The same", "ctrl+a, alt+x")
	want("Edit the prompt of an agent, and apply it", "alt+e")
	seen := map[keyHelp]bool{}
	for _, h := range helps {
		if h.keys == "" || h.text == "Close the pane" || seen[h] {
			t.Errorf("line %+v", h)
		}
		seen[h] = true
	}
}

func TestKeyListSearch(t *testing.T) {
	f := start(t, 70, 24, onePane)
	f.readKeys(pageSettings)
	f.press("ctrl+a", "?")
	f.typeText("SPLIT right")
	f.wantListed("In a terminal", strings.Repeat("─", 64), "Split right ctrl+a v", "")
	f.typeText(" nonsense")
	f.wantListed()
	if !strings.Contains(f.screen(), "Nothing matches.") {
		t.Errorf("no word about it:\n%s", f.screen())
	}
	f.requests()
	f.press("esc")
	f.asks("")
	f.want() // nothing reached the program
}

// The demonstration goes on while the page is open, and no timer of a closed page draws anything.
func TestKeyDemo(t *testing.T) {
	f := start(t, wide, 30, onePane)
	var waits []func(time.Time) tea.Msg
	f.model.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		if d == demoEvery {
			waits = append(waits, fn)
		}
		return nil
	}
	next := func() {
		t.Helper()
		fn := waits[len(waits)-1]
		f.send(fn(time.Time{}))
	}
	f.model.showKeys()
	f.settle()
	for i, want := range []string{"1/3  Press ctrl+space", "2/3  Type the first letters, sr", "3/3  Press enter",
		"1/3  Press ctrl+space"} {
		if i > 0 {
			next()
		}
		if got := f.screen(); !strings.Contains(got, want) {
			t.Fatalf("no %q in\n%s", want, got)
		}
	}
	next()
	f.typeText("z")
	if strings.Contains(f.screen(), "/3") {
		t.Error("the demonstration shows while searching")
	}
	old := waits[len(waits)-1]
	f.press("esc")
	n := len(waits)
	f.send(old(time.Time{}))
	if len(waits) != n {
		t.Error("the closed page asks for another picture")
	}
	f.model.showKeys()
	f.settle()
	n = len(waits)
	f.send(old(time.Time{}))
	if len(waits) != n || !strings.Contains(f.screen(), "1/3") {
		t.Errorf("a timer of the page before moves the new one:\n%s", f.screen())
	}
	f.send(tea.WindowSizeMsg{Width: wide, Height: demoHeight - 1})
	if strings.Contains(f.screen(), "1/3") {
		t.Error("the demonstration shows on a low screen")
	}
}

func TestKeyListByMouse(t *testing.T) {
	f := start(t, wide, 16, onePane)
	list := func() *searchList { l, _ := f.model.pop.(*searchList); return l }
	f.press("ctrl+b", "?")
	f.on("popupclose")
	f.asks("")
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
	f := start(t, wide, 40, onePane)
	f.readKeys(pageSettings)
	f.press("ctrl+a", "?")
	f.snapshot("keys")
	for range 6 {
		f.send(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	f.snapshot("keys_end")
	f.typeText("group")
	f.snapshot("keys_search")
	f.send(tea.WindowSizeMsg{Width: 40, Height: 24})
	f.snapshot("keys_search_small")
	for range len("group") {
		f.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	f.snapshot("keys_small")
	for w := range 12 {
		for h := range 12 {
			f.send(tea.WindowSizeMsg{Width: w, Height: h})
			f.model.View()
		}
	}
}
