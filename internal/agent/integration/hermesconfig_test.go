package integration

import (
	"path/filepath"
	"testing"
)

const ours = "qcrew-agent-state"

// The cases follow those of herdr.
func TestHermesPluginList(t *testing.T) {
	for _, tt := range []struct{ name, before, installed, removed string }{
		{"empty", "", "plugins:\n  enabled:\n    - " + ours + "\n", "plugins:\n  enabled: []\n"},
		{"no plugins", "model:\n  provider: auto", "model:\n  provider: auto\nplugins:\n  enabled:\n    - " + ours + "\n",
			"model:\n  provider: auto\nplugins:\n  enabled: []\n"},
		{"no enabled", "plugins:\n    disabled:\n    - " + ours + "\nm: 1\n",
			"plugins:\n    enabled:\n      - " + ours + "\n    disabled:\n    - " + ours + "\nm: 1\n",
			"plugins:\n    enabled: []\n    disabled:\n    - " + ours + "\nm: 1\n"},
		{"empty plugins", "plugins:\nm: 1\n", "plugins:\n  enabled:\n    - " + ours + "\nm: 1\n",
			"plugins:\n  enabled: []\nm: 1\n"},
		{"empty enabled", "plugins:\n  enabled: # mine\n  x: 1\n",
			"plugins:\n  enabled: # mine\n    - " + ours + "\n  x: 1\n", "plugins:\n  enabled: [] # mine\n  x: 1\n"},
		{"block", "plugins:\n  enabled:\n    # keep\n    - other # why\n",
			"plugins:\n  enabled:\n    # keep\n    - " + ours + "\n    - other # why\n", ""},
		{"indentless", "plugins:\n  enabled:\n  - other\n", "plugins:\n  enabled:\n  - " + ours + "\n  - other\n", ""},
		{"flat", "plugins:\n- other\n", "plugins:\n- " + ours + "\n- other\n", ""},
		{"flow", "plugins:\n  enabled: [other, \"two\"] # c\n# after\n",
			"plugins:\n  enabled: [" + ours + ", other, \"two\"] # c\n# after\n", ""},
		{"flow flat", "plugins: [a]\n", "plugins: [" + ours + ", a]\n", ""},
		{"flow empty", "plugins:\n  enabled: []\n", "plugins:\n  enabled: [" + ours + "]\n", ""},
		{"CRLF and mark", "\ufeffplugins:\r\n  enabled:\r\n    - other\r\n",
			"\ufeffplugins:\r\n  enabled:\r\n    - " + ours + "\r\n    - other\r\n", ""},
		{"nested value", "plugins:\n  enabled:\n    - options:\n        - " + ours + "\n",
			"plugins:\n  enabled:\n    - " + ours + "\n    - options:\n        - " + ours + "\n", ""},
	} {
		installed, err := setHermesPlugin([]byte(tt.before), hermesPlugin, true)
		if err != nil || string(installed) != tt.installed {
			t.Errorf("%s: installed %q, %v, want %q", tt.name, installed, err, tt.installed)
			continue
		}
		if again, err := setHermesPlugin(installed, hermesPlugin, true); err != nil || string(again) != tt.installed {
			t.Errorf("%s: again %q, %v", tt.name, again, err)
		}
		if tt.removed == "" {
			tt.removed = tt.before
		}
		if removed, err := setHermesPlugin(installed, hermesPlugin, false); err != nil || string(removed) != tt.removed {
			t.Errorf("%s: removed %q, %v, want %q", tt.name, removed, err, tt.removed)
		}
	}
}

func TestHermesRemovesEveryForm(t *testing.T) {
	for before, want := range map[string]string{
		"plugins:\n  enabled:\n    - 'qcrew-agent-state'\n    - a\n    - qcrew-agent-state # x\n": "plugins:\n  enabled:\n    - a\n",
		"plugins:\n  enabled:\n    -\n      # c\n      qcrew-agent-state\n    - a\n":              "plugins:\n  enabled:\n      # c\n    - a\n",
		"plugins: [a, \"qcrew-agent-state\"]\n":                                                   "plugins: [a]\n",
		"plugins: [qcrew-agent-state]\n":                                                          "plugins: []\n",
		"plugins:\n  enabled: &x\n    - qcrew-agent-state\n":                                      "plugins:\n  enabled: &x []\n",
		"plugins:\n  enabled:\n    - qcrew-agent-state-2\n":                                       "plugins:\n  enabled:\n    - qcrew-agent-state-2\n",
	} {
		if got, err := setHermesPlugin([]byte(before), hermesPlugin, false); err != nil || string(got) != want {
			t.Errorf("%q: %q, %v, want %q", before, got, err, want)
		}
	}
}

func TestHermesRefusesAndRestores(t *testing.T) {
	for _, content := range []string{
		"plugins: [\n", "- a\n", "plugins: 5\n", "plugins: {}\n", "plugins:\n  enabled: yes\n",
		"a: 1\n---\nb: 2\n", "a: 1\n...\n", "x: &x\n  - a\nplugins: *x\n", "plugins: &p\n  - a\nother: *p\n",
		"plugins:\n  enabled: null\n",
	} {
		e, dir := homeOnly(t, "linux", ".hermes")
		path := filepath.Join(dir, "config.yaml")
		write(t, path, content)
		if _, err := Install(e, "hermes"); err == nil || read(t, path) != content {
			t.Errorf("%q: installed: %v, %q", content, err, read(t, path))
		}
		if len(files(t, dir)) != 1 {
			t.Errorf("%q: files written: %v", content, files(t, dir))
		}
	}
	for _, content := range []string{"m: 1\n", "# only a comment\n", "a: 1\nplugins: [x]"} {
		e, dir := homeOnly(t, "linux", ".hermes")
		path := filepath.Join(dir, "config.yaml")
		write(t, path, content)
		if done := must(t)(Install(e, "hermes")); done[len(done)-1].Backup == "" {
			t.Errorf("%q: no backup: %v", content, done)
		}
		must(t)(Remove(e, "hermes"))
		if got := read(t, path); got != content {
			t.Errorf("%q: after removal %q", content, got)
		}
	}
}
