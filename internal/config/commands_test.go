package config

import (
	"slices"
	"testing"
)

func TestOwnCommands(t *testing.T) {
	k, _, msgs := parseKeys(t, `commands:
  - key: prefix+x
    command: make watch
  - key: ctrl+alt+g
    command: lazygit
    type: popup
    description: Git
    width: 80%
    height: 20
  - key: prefix+y
    type: pane
    command: htop
`)
	if len(msgs) > 0 {
		t.Fatal(msgs)
	}
	want := []CustomCommand{
		{Key: "x", Prefix: true, Type: CommandShell, Command: "make watch"},
		{Key: "ctrl+alt+g", Type: CommandPopup, Command: "lazygit", Description: "Git",
			Width: PopupSize{80, true}, Height: PopupSize{N: 20}},
		{Key: "y", Prefix: true, Type: CommandPane, Command: "htop"},
	}
	if !slices.Equal(k.Commands, want) {
		t.Errorf("got %+v", k.Commands)
	}
	if to, _ := k.Prefixed("x"); to != (Target{CommandAction, 1}) {
		t.Errorf("x does %v", to)
	}
	if to, _ := k.Direct("ctrl+alt+g"); to != (Target{CommandAction, 2}) {
		t.Errorf("ctrl+alt+g does %v", to)
	}
	wantKeys(t, k, "close_pane") // the own key wins over the default
}

func TestWrongOwnCommands(t *testing.T) {
	k, _, msgs := parseKeys(t, `keys:
  zoom: prefix+z
commands:
  - key: prefix+z
    command: a
  - key: g
    command: b
  - key: prefix+1..9
    command: c
  - key: prefix+t
  - key: prefix+u
    command: d
    type: window
  - key: prefix+i
    command: e
    width: 10
  - key: prefix+m
    command: f
    type: popup
    width: "10"
  - key: prefix+y
    command: ok
  - key: prefix+y
    command: again
  - key: prefix+o
    command: g
    colour: red
`)
	want := []string{
		`config.yaml:5: commands: "prefix+z" is used already by zoom on line 3.`,
		`config.yaml:7: commands: "g" would take a key from the programs: write "prefix+...", or add ctrl or alt.`,
		`config.yaml:9: commands: "prefix+1..9" has a range, which this action does not take.`,
		`config.yaml:11: commands: command is missing. The entry is left out.`,
		`config.yaml:12: commands: type must be "shell", "pane" or "popup". The entry is left out.`,
		`config.yaml:15: commands: width is only for the type popup. The entry is left out.`,
		`config.yaml:18: commands: width must be a number of cells or a share such as "80%". The entry is left out.`,
		`config.yaml:24: commands: "prefix+y" is used already by a command on line 22.`,
		`config.yaml:26: commands: unknown field "colour". The entry is left out.`,
	}
	if !slices.Equal(msgs, want) {
		t.Errorf("got %q", msgs)
	}
	if len(k.Commands) != 1 || k.Commands[0].Command != "ok" {
		t.Errorf("got %+v", k.Commands)
	}
	if _, _, msgs := parseKeys(t, "commands: htop\n"); len(msgs) != 1 {
		t.Errorf("not a list: %q", msgs)
	}
}
