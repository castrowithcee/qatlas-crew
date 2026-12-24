package ui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The keys of a shell reach the fields through the events of the terminal.
func TestShellKeysInFields(t *testing.T) {
	ctrl := func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl} }
	f := start(t, 60, 3, threeTabs)
	ids := f.tabIDs()
	f.press("ctrl+b", "shift+t")
	f.typeText("my web app")
	f.send(ctrl('w'), ctrl('a'), ctrl('y'), ctrl('e'), ctrl('u'), ctrl('y'),
		tea.KeyPressMsg{Code: 'b', Mod: tea.ModAlt}, ctrl('k'), tea.KeyPressMsg{Code: tea.KeyEnter})
	f.want(named(ids[0], "app1my")) // the number is the name it had

	f.press("ctrl+b", "[", "/")
	f.typeText("one two")
	f.send(ctrl('w'))
	if got := f.model.mode.search.String(); got != "one " {
		t.Errorf("search %q", got)
	}
	f.send(ctrl('a'), tea.KeyPressMsg{Code: 'd', Mod: tea.ModAlt}, ctrl('e'), ctrl('y'))
	if got := f.model.mode.search.String(); got != " one" {
		t.Errorf("search %q", fmt.Sprint(got))
	}
}
