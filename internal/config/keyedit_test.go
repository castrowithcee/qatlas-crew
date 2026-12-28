package config

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const ownFile = "# mine\nformat: 1\nkeys: # own\n  # tabs\n  new_tab: prefix+t # quick\n  zoom: [prefix+z, ctrl+alt+z]\n" +
	"  close_pane:\n    - prefix+x # x\n    - ctrl+alt+x\n  oops: prefix+o\n\ntheme: nord # dark\n"

func TestEditKeys(t *testing.T) {
	tests := map[string]struct {
		file string
		do   func(File) error
		want string
	}{
		"add to a scalar": {ownFile, func(f File) error { return f.AddKey("new_tab", "ctrl+alt+t", false) },
			strings.Replace(ownFile, "new_tab: prefix+t", "new_tab: [prefix+t, ctrl+alt+t]", 1)},
		"add to a flow list, a symbol": {ownFile, func(f File) error { return f.AddKey("zoom", "prefix+[", false) },
			strings.Replace(ownFile, "[prefix+z, ctrl+alt+z]", "[prefix+z, ctrl+alt+z, 'prefix+[']", 1)},
		"add to a block list": {ownFile, func(f File) error { return f.AddKey("close_pane", "f9", false) },
			strings.Replace(ownFile, "    - ctrl+alt+x\n", "    - ctrl+alt+x\n    - f9\n", 1)},
		"remove from a block list": {ownFile, func(f File) error { return f.RemoveKey("close_pane", "prefix+x") },
			strings.Replace(ownFile, "    - prefix+x # x\n", "", 1)},
		"a new entry": {ownFile, func(f File) error { return f.AddKey("help", "prefix+?", false) },
			strings.Replace(ownFile, "  oops: prefix+o\n", "  oops: prefix+o\n  help: 'prefix+?'\n", 1)},
		"reset one": {ownFile, func(f File) error { return f.ResetKey("new_tab", false) },
			strings.Replace(ownFile, "  new_tab: prefix+t # quick\n", "", 1)},
		"the last key": {ownFile, func(f File) error { return f.RemoveKey("new_tab", "prefix+t") },
			strings.Replace(ownFile, "  new_tab: prefix+t # quick\n", "", 1)},
		"switch off a default": {"format: 1\n", func(f File) error { return f.RemoveKey("navigate_pane_left", "h") },
			"format: 1\nkeys:\n  navigate_pane_left: \"\"\n"},
		"a second prefix": {"format: 1\nkeys: {}\n", func(f File) error { return f.AddKey(TargetPrefix, "ctrl+a", false) },
			"format: 1\nkeys:\n  prefix: [ctrl+b, ctrl+a]\n"},
		"a range from a number": {"format: 1\n", func(f File) error { return f.AddKey("switch_tab", "prefix+3", false) },
			"format: 1\nkeys:\n  switch_tab: prefix+1..9\n"},
		"the prompt key": {"format: 1\r\n", func(f File) error { return f.AddKey(TargetPrompt, "ctrl+e", false) },
			"format: 1\r\nprompt_key: ctrl+e\r\n"},
		"no prompt key": {"format: 1\n", func(f File) error { return f.RemoveKey(TargetPrompt, "ctrl+g") },
			"format: 1\nprompt_key: \"\"\n"},
		"take from an action": {ownFile, func(f File) error { return f.AddKey("help", "ctrl+alt+z", true) },
			strings.Replace(strings.Replace(ownFile, "[prefix+z, ctrl+alt+z]", "prefix+z", 1),
				"  oops: prefix+o\n", "  oops: prefix+o\n  help: ctrl+alt+z\n", 1)},
		"take from a default": {"format: 1\n", func(f File) error { return f.AddKey("navigate_pane_left", "j", true) },
			"format: 1\nkeys:\n  navigate_pane_down: \"\"\n  navigate_pane_left: [h, j]\n"},
		"take from the prompt": {"format: 1\nprompt_key: ctrl+e # mine\n",
			func(f File) error { return f.AddKey("zoom", "ctrl+e", true) },
			"format: 1\nprompt_key: \"\" # mine\nkeys:\n  zoom: ctrl+e\n"},
		"take the default prompt key": {"format: 1\n", func(f File) error { return f.AddKey("zoom", "ctrl+g", true) },
			"format: 1\nkeys:\n  zoom: ctrl+g\n"},
		"take a range": {"format: 1\nkeys:\n  switch_tab: prefix+1..9\n",
			func(f File) error { return f.AddKey("zoom", "prefix+4", true) },
			"format: 1\nkeys:\n  zoom: prefix+4\n"},
		"reset the prompt key and take it back": {"format: 1\nkeys:\n  zoom: ctrl+g\n",
			func(f File) error { return f.ResetKey(TargetPrompt, true) }, "format: 1\nkeys:\n"},
	}
	for name, tt := range tests {
		path := settingsFile(t, tt.file)
		if err := tt.do(ReadFile(path)); err != nil {
			t.Errorf("%s: %v", name, err)
		} else if got := content(t, path); got != tt.want {
			t.Errorf("%s: %q, want %q", name, got, tt.want)
		}
	}
}

func TestEditKeysRefuses(t *testing.T) {
	tests := map[string]struct {
		file  string
		do    func(File) error
		taken bool
	}{
		"taken":         {ownFile, func(f File) error { return f.AddKey("help", "prefix+t", false) }, true},
		"taken default": {"format: 1\n", func(f File) error { return f.AddKey("zoom", "ctrl+g", false) }, true},
		"reset onto a used key": {"format: 1\nkeys:\n  zoom: ctrl+g\n",
			func(f File) error { return f.ResetKey(TargetPrompt, false) }, true},
		"a command keeps its key": {"format: 1\ncommands:\n- key: prefix+m\n  command: make\n",
			func(f File) error { return f.AddKey("zoom", "prefix+m", true) }, false},
		"the only prefix": {"format: 1\n", func(f File) error { return f.AddKey("zoom", "ctrl+b", true) }, false},
		"no prefix":       {"format: 1\n", func(f File) error { return f.RemoveKey(TargetPrefix, "ctrl+b") }, false},
		"a plain key":     {"format: 1\n", func(f File) error { return f.AddKey("zoom", "x", true) }, false},
		"unknown format":  {"format: 9\n", func(f File) error { return f.AddKey("zoom", "f2", true) }, false},
		"a flow mapping": {"format: 1\nkeys: {zoom: f2}\n",
			func(f File) error { return f.AddKey("help", "f3", true) }, false},
	}
	for name, tt := range tests {
		path := settingsFile(t, tt.file)
		err := tt.do(ReadFile(path))
		var taken *KeyTakenError
		if err == nil || errors.As(err, &taken) != tt.taken {
			t.Errorf("%s: %v", name, err)
		}
		if got := content(t, path); got != tt.file {
			t.Errorf("%s: the file changed to %q", name, got)
		}
	}
}

func TestEditKeysOfAChangedFile(t *testing.T) {
	path := settingsFile(t, "format: 1\n")
	f := ReadFile(path)
	if err := os.WriteFile(path, []byte("format: 1\ntheme: nord\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.AddKey("zoom", "f2", false); !errors.Is(err, ErrChanged) {
		t.Errorf("%v", err)
	}
	if got := content(t, path); got != "format: 1\ntheme: nord\n" {
		t.Errorf("%q", got)
	}
	missing := filepath.Join(t.TempDir(), "config.yaml")
	if err := ReadFile(missing).AddKey("zoom", "f2", false); err != nil || content(t, missing) != "format: 1\nkeys:\n  zoom: f2\n" {
		t.Errorf("%v", err)
	}
}

func TestResetBindings(t *testing.T) {
	const before = ownFile + "prompt_key: ctrl+e\ncommands:\n- key: prefix+m\n  command: make\n"
	path := settingsFile(t, before)
	backup, err := ReadFile(path).ResetBindings()
	if err != nil || content(t, backup) != before {
		t.Fatalf("%q, %v", backup, err)
	}
	const want = "# mine\nformat: 1\nkeys: # own\n  # tabs\n  oops: prefix+o\n\ntheme: nord # dark\n" +
		"commands:\n- key: prefix+m\n  command: make\n"
	if got := content(t, path); got != want {
		t.Errorf("%q", got)
	}
	if backup, err := ReadFile(path).ResetBindings(); backup != "" || err != nil {
		t.Errorf("again: %q, %v", backup, err)
	}
}

func TestCheckKey(t *testing.T) {
	_, cfg, _ := parseKeys(t, "keys:\n  switch_tab: prefix+1..9\ncommands:\n- key: ctrl+alt+m\n  command: make\n")
	for name, tt := range map[string]struct {
		target, spec string
		holders      []string
		invalid      bool
	}{
		"free":            {"zoom", "prefix+z", nil, false},
		"a plain key":     {"zoom", "z", nil, true},
		"prefix key":      {"zoom", "prefix+ctrl+b", []string{TargetPrefix}, false},
		"the list":        {"zoom", "ctrl+space", []string{HolderActions}, false},
		"prompt":          {"zoom", "ctrl+g", []string{TargetPrompt}, false},
		"image paste":     {"zoom", "ctrl+v", []string{HolderImagePaste}, false},
		"command":         {"zoom", "ctrl+alt+m", []string{CommandAction}, false},
		"range":           {"zoom", "prefix+4", []string{"switch_tab"}, false},
		"navigate":        {"navigate_pane_left", "j", []string{"navigate_pane_down"}, false},
		"reserved":        {"navigate_pane_left", "enter", nil, true},
		"prompt prefixed": {TargetPrompt, "prefix+e", nil, true},
		"prefix plain":    {TargetPrefix, "a", nil, true},
	} {
		check := cfg.CheckKey(tt.target, tt.spec)
		var holders []string
		for _, h := range check.Holders {
			holders = append(holders, h.Name)
		}
		if (check.Invalid != "") != tt.invalid || !slices.Equal(holders, tt.holders) {
			t.Errorf("%s: %q, %q", name, check.Invalid, holders)
		}
	}
	if got := cfg.CheckKey("zoom", "ctrl+space").Warnings; len(got) != 2 {
		t.Errorf("warnings %q", got)
	}
}

func TestKeyRows(t *testing.T) {
	_, cfg, _ := parseKeys(t, "keys:\n  switch_tab: prefix+1..9\n  navigate_pane_up: k\n")
	rows := map[string]KeyRow{}
	for _, r := range cfg.KeyRows() {
		rows[r.Name] = r
	}
	for name, want := range map[string]struct {
		keys    []string
		changed bool
	}{
		TargetPrefix: {[]string{"ctrl+b"}, false}, TargetPrompt: {[]string{"ctrl+g"}, false},
		"switch_tab": {[]string{"prefix+1..9"}, true}, "navigate_pane_up": {[]string{"k"}, false}, "zoom": {nil, false},
	} {
		if r := rows[name]; !slices.Equal(r.Keys, want.keys) || r.Changed != want.changed {
			t.Errorf("%s: %q, %t", name, r.Keys, r.Changed)
		}
	}
}
