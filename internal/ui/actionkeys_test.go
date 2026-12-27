package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func ctrlKey(id state.ID, r rune) string {
	return fmt.Sprintf(`pane.key {"pane":%q,"key":{"rune":%d,"mods":2,"from_bytes":true}}`, id, r)
}

// Without settings nothing but the two keys of the list is taken from a program, from that of an agent also the key of
// its prompt.
func TestFactoryKeysLeaveTheRestToTheProgram(t *testing.T) {
	f, id := claude(t, wide, 24)
	f.readKeys(factoryBindings)
	var msgs []tea.Msg
	for r := 'a'; r <= 'z'; r++ {
		if r != 'b' && r != 'g' {
			msgs = append(msgs, tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl})
		}
		msgs = append(msgs, alt(r), altCtrl(r), tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	for r := tea.KeyF1; r <= tea.KeyF12; r++ {
		msgs = append(msgs, tea.KeyPressMsg{Code: r})
	}
	msgs = append(msgs, keys(":", "enter", "tab", "esc", "up", "backspace", "space")...)
	f.send(msgs...)
	got := f.requests()
	if len(got) != len(msgs) || slices.ContainsFunc(got, func(r string) bool { return !strings.HasPrefix(r, "pane.key ") }) {
		t.Errorf("%d keys became %q", len(msgs), got)
	}
	if !slices.Contains(got, ctrlKey(id, 'e')) {
		t.Error("no ctrl+e")
	}
	for _, k := range []string{"ctrl+b", "ctrl+space"} {
		f.press(k)
		if !f.lists() {
			t.Errorf("%s opens %T", k, f.model.pop)
		}
		f.press("esc")
	}
	f.want()
}

const oldSettings = `format: 1
prompt_key: ctrl+e
keys:
  prefix: ctrl+a
  new_tab: prefix+t
  split_vertical: [prefix+enter, prefix+s]
  focus_pane_down: prefix+down
  zoom: prefix+backspace
  cycle_pane_next: prefix+tab
  switch_tab: prefix+1..9
  settings: prefix+esc
  close_pane: alt+x
commands:
  - key: prefix+i
    command: run it
`

// What the user has bound after the prefix is done by the first key in the list
// of actions, whatever that key does in the list.
func TestOldSettingsKeepTheirKeys(t *testing.T) {
	setup := func() (*fixture, *strings.Replacer) {
		f := start(t, wide, 30, func(s *state.Session) {
			twoTabs(s)
			_, _ = s.SplitStack(s.Spaces[0].Stacks()[0].ID, state.Down, 0, "", "")
		})
		f.server.Describe(api.Pane{ID: f.paneIDs()[0], Status: api.StatusRunning, Agent: promptAgent})
		f.settle()
		f.readKeys(oldSettings)
		f.requests()
		ids := f.paneIDs()
		sp := f.model.space()
		return f, strings.NewReplacer("$1", string(ids[0]), "$s1", string(sp.Stacks()[0].ID),
			"$s2", string(sp.Stacks()[1].ID), "$space", string(sp.ID),
			"$tab2", string(f.client.Spaces()[0].Tabs[1].ID))
	}
	split := `stack.split {"stack":"$s1","direction":"right","focus":true}`
	for name, c := range map[string]struct {
		keys []tea.Msg
		want string
	}{
		"letter":              {keys("ctrl+a", "s"), split},
		"enter":               {keys("ctrl+a", "enter"), split},
		"after ctrl+space":    {keys("ctrl+space", "enter"), split},
		"arrow":               {keys("ctrl+a", "down"), `stack.focus {"id":"$s2"}`},
		"tab":                 {keys("ctrl+a", "tab"), `stack.focus {"id":"$s2"}`},
		"backspace":           {keys("ctrl+a", "backspace"), `stack.zoom {"space":"$space"}`},
		"number":              {keys("ctrl+a", "2"), `tab.select {"id":"$tab2"}`},
		"command":             {keys("ctrl+a", "i"), `command.run {"pane":"$1","type":"shell","command":"run it","label":"run it"}`},
		"direct":              {[]tea.Msg{alt('x')}, `pane.close {"id":"$1"}`},
		"direct after prefix": {append(keys("ctrl+a"), alt('x')), `pane.close {"id":"$1"}`},
		"prompt":              {keys("ctrl+e"), `prompt.open {"pane":"$1"}`},
		"prompt after prefix": {keys("ctrl+a", "ctrl+e"), `prompt.open {"pane":"$1"}`},
		"no prefix":           {keys("ctrl+b"), `pane.key {"pane":"$1","key":{"rune":98,"mods":2,"from_bytes":true}}`},
	} {
		t.Run(name, func(t *testing.T) {
			f, names := setup()
			f.send(c.keys...)
			f.want(names.Replace(c.want))
			if f.lists() {
				t.Error("the list stays open")
			}
		})
	}
	f, _ := setup()
	f.press("ctrl+a", "esc")
	f.asks("Settings")
	f.press("esc")
	f.press("ctrl+a", "t")
	f.asks("New tab")
}

// zoomed is the request of a zoom of the space in view.
func zoomed(f *fixture) string { return fmt.Sprintf(`stack.zoom {"space":%q}`, f.model.space().ID) }

// Behind the first key the list has its own keys, and in a text all are typed.
func TestOnlyTheFirstKeyIsOneAfterThePrefix(t *testing.T) {
	f := start(t, wide, 30, panes)
	f.press("ctrl+b", "backspace", "v")
	if got := f.goList().input.String(); got != "v" {
		t.Errorf("typed %q", got)
	}
	f.press("x", "ctrl+b", "z")
	if got := f.goList().input.String(); len(got) != 3 {
		t.Errorf("typed %q", got)
	}
	f.press("esc", "ctrl+b")
	f.send(tea.PasteMsg{Content: "sp"})
	f.press("v")
	if got := f.goList().input.String(); got != "spv" {
		t.Errorf("typed %q", got)
	}
	f.want()
}

func TestOpeningTwiceReachesTheProgram(t *testing.T) {
	for _, c := range []struct {
		first, second string
		rune          rune
	}{{"ctrl+b", "ctrl+b", 'b'}, {"ctrl+space", "ctrl+space", ' '}, {"ctrl+b", "ctrl+space", ' '}, {"ctrl+space", "ctrl+b", 'b'}} {
		f := start(t, wide, 24, onePane)
		f.readKeys(factoryBindings)
		held := key(c.first)
		held.IsRepeat = true
		f.press(c.first)
		f.send(tea.KeyPressMsg(held), tea.KeyPressMsg(held))
		if !f.lists() {
			t.Fatalf("holding %s closes the list", c.first)
		}
		f.press(c.second)
		f.want(ctrlKey(f.client.Focused(), c.rune))
		if f.model.pop != nil {
			t.Errorf("%s %s leaves %T open", c.first, c.second, f.model.pop)
		}
		// Going on holding it is for the program too.
		held = key(c.second)
		held.IsRepeat = true
		f.send(tea.KeyPressMsg(held))
		if got := f.requests(); len(got) != 1 || !strings.Contains(got[0], `"action":1`) || f.model.pop != nil {
			t.Errorf("the repeat of %s became %q", c.second, got)
		}
	}
}

// A Windows console reports a held key as pressed again and again.
func TestHoldingTheKeyInAConsole(t *testing.T) {
	f := start(t, wide, 24, onePane)
	b, bUp := downKey('B', 48, 2, stateLeftCtrl), upKey('B', 48, 2, stateLeftCtrl)
	f.console(b, b, b)
	f.want()
	if !f.lists() {
		t.Fatal("holding the key closes the list")
	}
	f.console(bUp, b, b, bUp)
	if got := f.requests(); len(got) != 3 || f.model.pop != nil {
		t.Errorf("open %T, got %q", f.model.pop, got)
	}
}

// The byte of ctrl+space, of which the server makes the same byte again.
func TestNulTwiceReachesTheProgram(t *testing.T) {
	f := start(t, wide, 24, onePane)
	f.send(messages(t, strings.NewReader("\x00"))...)
	if !f.lists() {
		t.Fatalf("open %T", f.model.pop)
	}
	f.send(messages(t, strings.NewReader("\x00"))...)
	f.want(ctrlKey(f.client.Focused(), ' '))
}

func TestOwnBindingOfCtrlSpace(t *testing.T) {
	f := start(t, wide, 24, inGroups("2_below"))
	f.readKeys("format: 1\nkeys:\n  zoom: ctrl+space\n")
	f.press("ctrl+space")
	f.want(zoomed(f))
	f.press("ctrl+b", "ctrl+space")
	f.want(zoomed(f))
}

// The list opens over a mode, and only what is picked ends it, as a key after
// the prefix does.
func TestActionsInTheModes(t *testing.T) {
	enter := map[modeKind]string{copyModeOn: "[", resizeModeOn: "r", navigateOn: "w"}
	for mode, key := range enter {
		for _, open := range []string{"ctrl+b", "ctrl+space"} {
			f := start(t, wide, 40, inGroups("2_below"))
			f.press("ctrl+b", key)
			f.requests()
			f.press(open)
			if !f.lists() || f.model.mode.kind != mode {
				t.Fatalf("mode %d: open %T, mode %d", mode, f.model.pop, f.model.mode.kind)
			}
			f.press("esc")
			f.want()
			if f.model.pop != nil || f.model.mode.kind != mode {
				t.Errorf("mode %d: esc leaves %T and mode %d", mode, f.model.pop, f.model.mode.kind)
			}
			f.press(open, "z") // zooming keeps the focus
			f.want(zoomed(f))
			if on := f.model.mode.kind == mode; on != (mode != navigateOn) {
				t.Errorf("mode %d goes on after an action: %t", mode, on)
			}
		}
	}
	f := start(t, wide, 40, threeSpaces)
	for _, key := range []string{"w", "r"} { // the action that starts the mode ends it
		f.press("ctrl+b", key, "ctrl+b", key)
		if f.model.mode.kind != noMode {
			t.Errorf("%s twice leaves mode %d", key, f.model.mode.kind)
		}
	}
	f.press("ctrl+b", "w", "down")
	f.actions("space below")
	f.press("enter")
	if on := f.model.mode; on.kind != navigateOn || on.preview != f.client.Spaces()[2].ID {
		t.Errorf("mode %d on %s", on.kind, on.preview)
	}
}

func TestActionsWhileTheMachineIsAway(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.goTo("one")
		f.refuse["one"] = fmt.Errorf("no route")
		f.servers["one"].Close()
		f.settle()
		f.send(keys("ctrl+b", "s")...)
		if got := f.title(); got != "Settings" {
			t.Errorf("open %q", got)
		}
		f.send(keys("esc", "ctrl+space")...)
		if !f.lists() {
			t.Errorf("open %T", f.model.pop)
		}
		f.send(keys("v", "ctrl+b", "ctrl+b")...)
		if f.model.pop != nil {
			t.Errorf("open %T", f.model.pop)
		}
	})
}

func TestInputSourceIsBackOnceSomethingIsTyped(t *testing.T) {
	f := cursorFixture(t, config.CursorSettings{Host: config.CursorAuto, ASCIIInPrefix: true}, cur(0, 0))
	var calls []string
	f.model.ime.apply = func() func() {
		calls = append(calls, "ascii")
		return func() { calls = append(calls, "back") }
	}
	f.press("ctrl+space", "y", "backspace", "esc")
	if got := strings.Join(calls, " "); got != "ascii back ascii back" {
		t.Errorf("calls %q", got)
	}
}
