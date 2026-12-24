// The cases of ResetKeys follow herdr's tests of removing the key bindings
// (src/config/io.rs), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func settingsFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func content(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestResetKeysKeepsTheRest(t *testing.T) {
	tests := map[string][2]string{
		"between settings": {
			"# mine\nformat: 1\nkeys: # own\n  prefix: ctrl+a\n\n  new_tab: prefix+t\n\n# about the theme\ntheme: nord # dark\n",
			"# mine\nformat: 1\n\n# about the theme\ntheme: nord # dark\n",
		},
		"at the end, with commands at the margin": {
			"format: 1\ntheme: nord\ncommands:\n- key: prefix+m\n  command: make\n# the end\n",
			"format: 1\ntheme: nord\n# the end\n",
		},
		"mark and CRLF": {
			"\ufeffformat: 1\r\nkeys:\r\n  zoom: prefix+y\r\nwrong: 1\r\n",
			"\ufeffformat: 1\r\nwrong: 1\r\n",
		},
		"both": {"format: 1\nkeys: {zoom: prefix+y}\ncommands: []\n", "format: 1\n"},
	}
	for name, tt := range tests {
		path := settingsFile(t, tt[0])
		backup, err := ReadFile(path).ResetKeys()
		if err != nil || backup == "" {
			t.Errorf("%s: %q, %v", name, backup, err)
			continue
		}
		if got := content(t, path); got != tt[1] {
			t.Errorf("%s: %q", name, got)
		}
		if got := content(t, backup); got != tt[0] {
			t.Errorf("%s: backup %q", name, got)
		}
	}
}

func TestResetKeysChangesNothing(t *testing.T) {
	for name, tt := range map[string]struct {
		content string
		fails   bool
	}{
		"no bindings":     {"format: 1\ntheme: nord\n", false},
		"broken syntax":   {"format: 1\nkeys: [\n", true},
		"unknown format":  {"format: 9\nkeys: {}\n", true},
		"all on one line": {"{format: 1, keys: {}}\n", true},
		"shared anchor":   {"format: 1\nkeys: &k {zoom: prefix+y}\nother: *k\n", true},
	} {
		path := settingsFile(t, tt.content)
		backup, err := ReadFile(path).ResetKeys()
		if backup != "" || (err != nil) != tt.fails {
			t.Errorf("%s: %q, %v", name, backup, err)
		}
		entries, _ := os.ReadDir(filepath.Dir(path))
		if content(t, path) != tt.content || len(entries) != 1 {
			t.Errorf("%s: the folder changed", name)
		}
	}
	if backup, err := ReadFile(filepath.Join(t.TempDir(), "config.yaml")).ResetKeys(); backup != "" || err != nil {
		t.Errorf("without a file: %q, %v", backup, err)
	}
}
