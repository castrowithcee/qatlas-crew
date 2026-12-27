package config

import (
	"slices"
	"testing"
)

func keysOf(k *Keymap, action string) (out []string) {
	for _, b := range k.Bound {
		if b.Action == action {
			if b.Prefix {
				out = append(out, prefixMark+b.Key)
			} else {
				out = append(out, b.Key)
			}
		}
	}
	return out
}

func parseKeys(t *testing.T, text string) (*Keymap, Config, []string) {
	t.Helper()
	cfg, probs := Parse("config.yaml", []byte("format: 1\n"+text))
	var msgs []string
	for _, p := range probs {
		msgs = append(msgs, p.Error())
	}
	return cfg.Keymap(), cfg, msgs
}

func wantKeys(t *testing.T, k *Keymap, action string, want ...string) {
	t.Helper()
	if got := keysOf(k, action); !slices.Equal(got, want) {
		t.Errorf("%s: %q, want %q", action, got, want)
	}
}

func TestDefaultKeymapHasNoClash(t *testing.T) {
	n := 0
	for _, a := range Actions {
		for _, d := range a.Defaults {
			keys, why := resolve(a, d)
			if why != "" {
				t.Errorf("%s %s: %s", a.Name, d, why)
			}
			n += len(keys)
		}
	}
	if got := len(DefaultKeymap().Navigate); got != n || len(DefaultKeymap().Bound) > 0 {
		t.Errorf("%d keys of %d, and after the prefix or alone %v", got, n, DefaultKeymap().Bound)
	}
}

func TestOwnKeys(t *testing.T) {
	k, cfg, probs := parseKeys(t, `keys:
  prefix: [ctrl+a, f12]
  new_tab: [prefix+t, ctrl+alt+t]
  zoom: ""
  close_pane: []
  split_vertical: prefix+c
  split_horizontal: prefix+minus
  switch_workspace: alt+1..9
  switch_tab: prefix+ctrl+1..9
  next_workspace: f5
  resize_mode: prefix+R
  close_tab: ctrl+e
`)
	if len(probs) != 0 {
		t.Error(probs)
	}
	if !slices.Equal(k.Prefixes, []string{"ctrl+a", "f12"}) {
		t.Errorf("prefixes %q", k.Prefixes)
	}
	wantKeys(t, k, "new_tab", "prefix+t", "ctrl+alt+t")
	wantKeys(t, k, "zoom")
	wantKeys(t, k, "close_pane")
	wantKeys(t, k, "split_vertical", "prefix+c")
	wantKeys(t, k, "split_horizontal", "prefix+-")
	wantKeys(t, k, "resize_mode", "prefix+shift+r")
	wantKeys(t, k, "reload_config")
	wantKeys(t, k, "next_workspace", "f5")
	wantKeys(t, k, "close_tab", "ctrl+e")
	if cfg.PromptKey != "ctrl+g" {
		t.Errorf("prompt_key %q", cfg.PromptKey)
	}
	if t9, ok := k.Direct("alt+9"); !ok || t9 != (Target{"switch_workspace", 9}) {
		t.Errorf("alt+9 = %+v %v", t9, ok)
	}
}

// A key for an action of an earlier version is said to be of no use, and all else applies.
func TestKeysOfActionsThatAreGone(t *testing.T) {
	k, _, probs := parseKeys(t, "keys:\n  toggle_area_beside: prefix+d\n  new_tab: prefix+t\n")
	want := []string{"config.yaml:3: toggle_area_beside does nothing any more: Overview, Files and Git are tabs now, " +
		"which any group can hold. Delete the line."}
	if !slices.Equal(probs, want) {
		t.Errorf("got\n%q", probs)
	}
	wantKeys(t, k, "new_tab", "prefix+t")
}

func TestWrongKeys(t *testing.T) {
	k, cfg, probs := parseKeys(t, `prompt_key: ctrl+g
keys:
  new_tab: prefix+t
  next_tab: prefix+t
  zoom: z
  close_pane: [prefix+y, prefix+t, nonsense+x]
  jump: prefix+j
  switch_tab: prefix+4
  detach: ctrl+g
  help: ctrl+b
  rename_tab: prefix+ctrl+b
  cycle_area: {a: 1}
  new_tab: prefix+u
  fullscreen: prefix+shift+[
scrollback_lines: 5
`)
	want := []string{
		"config.yaml:16: scrollback_lines must be a whole number from 100 to 1000000. Fix the value or delete the line to use 10000.",
		`config.yaml:8: unknown action "jump" in keys. Delete the line or check the spelling.`,
		`config.yaml:13: cycle_area must be a key or a list of keys. The line has no effect.`,
		`config.yaml:14: "new_tab" is set already on line 4. Put all its keys in one list.`,
		`config.yaml:5: next_tab: "prefix+t" is used already by new_tab on line 4.`,
		`config.yaml:6: zoom: "z" would take a key from the programs: write "prefix+...", or add ctrl or alt.`,
		`config.yaml:7: close_pane: "prefix+t" is used already by new_tab on line 4.`,
		`config.yaml:7: close_pane: "nonsense+x" is no key.`,
		`config.yaml:9: switch_tab: "prefix+4" needs the range 1..9, such as "prefix+1..9".`,
		`config.yaml:10: detach: "ctrl+g" is used already by prompt_key on line 2.`,
		`config.yaml:11: help: "ctrl+b" is the prefix.`,
		`config.yaml:12: rename_tab: "prefix+ctrl+b" is the prefix.`,
		`config.yaml:15: fullscreen: "prefix+shift+[" never arrives: write the character it types, without shift.`,
	}
	if !slices.Equal(probs, want) {
		t.Errorf("got\n%q", probs)
	}
	// All other bindings apply.
	wantKeys(t, k, "new_tab", "prefix+t")
	wantKeys(t, k, "next_tab")
	wantKeys(t, k, "close_pane", "prefix+y")
	wantKeys(t, k, "detach")
	if cfg.PromptKey != "ctrl+g" || cfg.ScrollbackLines != 10000 {
		t.Errorf("%+v", cfg)
	}
}

func TestWrongPrefix(t *testing.T) {
	for _, value := range []string{"b", `""`, "prefix+a", "shift+a"} {
		k, _, probs := parseKeys(t, "keys:\n  prefix: "+value+"\n")
		if len(probs) != 1 || !slices.Equal(k.Prefixes, []string{DefaultPrefix}) {
			t.Errorf("%s: %q %q", value, k.Prefixes, probs)
		}
	}
	if _, _, probs := parseKeys(t, "keys: 3\n"); len(probs) != 1 {
		t.Errorf("%q", probs)
	}
}
