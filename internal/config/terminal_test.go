// The test cases adapt those of herdr (src/config/model.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package config

import "testing"

func TestTerminalSettings(t *testing.T) {
	if got := Default().Terminal; got != (Terminal{ShellMode: ShellAuto, NewCwd: CwdFollow, TempFolder: true}) {
		t.Fatalf("defaults %+v", got)
	}
	for _, c := range []struct {
		text string
		want Terminal
	}{
		{"default_shell: nu\nshell_mode: non_login\n", Terminal{"nu", ShellNonLogin, CwdFollow, true}},
		{"shell_mode: login\nnew_cwd: home\n", Terminal{"", ShellLogin, CwdHome, true}},
		{"new_cwd: current\n", Terminal{"", ShellAuto, CwdCurrent, true}},
		{"new_cwd: \"\"\n", Terminal{"", ShellAuto, CwdFollow, true}},
		{"new_cwd: ~\n", Terminal{"", ShellAuto, "~", true}},
		{"new_cwd: ~/Projects\n", Terminal{"", ShellAuto, "~/Projects", true}},
		{"new_cwd: some/folder\n", Terminal{"", ShellAuto, "some/folder", true}},
	} {
		cfg, probs := Parse("config.yaml", []byte("format: 1\n"+c.text))
		if len(probs) != 0 || cfg.Terminal != c.want {
			t.Errorf("%q: %+v, %v", c.text, cfg.Terminal, probs)
		}
	}
	cfg, probs := Parse("config.yaml", []byte("format: 1\nshell_mode: always\n"))
	if len(probs) != 1 || probs[0].Line != 2 || cfg.Terminal.ShellMode != ShellAuto {
		t.Errorf("wrong mode: %+v, %v", cfg.Terminal, probs)
	}
}
