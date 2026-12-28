package integration

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// sandbox is an Env of which every folder is a temporary one, given as a value
// so that no test can reach the real home.
func sandbox(t *testing.T) Env {
	t.Helper()
	root := t.TempDir()
	e := Env{GOOS: runtime.GOOS, Home: root, Vars: map[string]string{
		"CLAUDE_CONFIG_DIR": filepath.Join(root, "claude it's here"),
		"CODEX_HOME":        filepath.Join(root, "codex"),
		"PATH":              filepath.Join(root, "bin"),
	}}
	for _, dir := range []string{e.Vars["CLAUDE_CONFIG_DIR"], e.Vars["CODEX_HOME"], e.Vars["PATH"]} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func settingsPath(e Env, id string) string {
	if id == "claude" {
		return filepath.Join(e.Vars["CLAUDE_CONFIG_DIR"], "settings.json")
	}
	return filepath.Join(e.Vars["CODEX_HOME"], "hooks.json")
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func must(t *testing.T) func([]Change, error) []Change {
	return func(c []Change, err error) []Change {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
}

const foreign = `{
    "model": "x",
    "hooks": {
        "Stop": [ {"hooks": [{"type": "command", "command": "say done"}]} ],
        "SessionStart": [
            {"matcher": "startup", "hooks": [{"type": "command", "command": "bash '/x/hooks/herdr-agent-state.sh' session", "timeout": 10}]}
        ]
    },
    "z": [1, 2]
}
`

func TestInstallAndRemoveLeaveTheRest(t *testing.T) {
	files := map[string]string{
		"foreign hooks":   foreign,
		"compact":         `{"a":1,"hooks":{"SessionStart":[{"hooks":[]}]}}`,
		"compact no hook": `{"a":1}`,
		"empty object":    "{}\n",
		"empty hooks":     "{\n\t\"hooks\": {}\n}",
		"empty event":     "{\n  \"hooks\": {\n    \"SessionStart\": []\n  }\n}\n",
		"CRLF and mark":   "\ufeff{\r\n\t\"a\": \"<&>\"\r\n}\r\n",
	}
	for name, content := range files {
		for _, id := range []string{"claude", "codex"} {
			e := sandbox(t)
			path := settingsPath(e, id)
			write(t, path, content)
			must(t)(Install(e, id))
			installed := read(t, path)
			if !strings.Contains(installed, "qcrew-agent-state") {
				t.Fatalf("%s %s: no entry in %q", id, name, installed)
			}
			if again := must(t)(Install(e, id)); len(again) != 0 {
				t.Errorf("%s %s: a second install changes %v", id, name, again)
			}
			must(t)(Remove(e, id))
			if got := read(t, path); got != content {
				t.Errorf("%s %s: after removal %q, want %q", id, name, got, content)
			}
		}
	}
}

func TestInstallIntoEmptyFolders(t *testing.T) {
	for _, id := range []string{"claude", "codex"} {
		e := sandbox(t)
		preview := must(t)(Preview(e, id, false))
		if _, err := os.Stat(settingsPath(e, id)); err == nil {
			t.Fatal("a preview wrote a file")
		}
		done := must(t)(Install(e, id))
		if !slices.Equal(preview, done) || done[0].Action != Create {
			t.Errorf("%s: preview %v, install %v", id, preview, done)
		}
		must(t)(Remove(e, id))
		if _, err := os.Stat(settingsPath(e, id)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: the settings file that install made is still there", id)
		}
		if again := must(t)(Remove(e, id)); len(again) != 0 {
			t.Errorf("%s: a second removal changes %v", id, again)
		}
	}
}

func TestRemoveAfterTheFileWasChanged(t *testing.T) {
	e := sandbox(t)
	path := settingsPath(e, "claude")
	write(t, path, foreign)
	must(t)(Install(e, "claude"))
	write(t, path, strings.Replace(read(t, path), `"x"`, `"y"`, 1))
	must(t)(Remove(e, "claude"))
	if got, want := read(t, path), strings.Replace(foreign, `"x"`, `"y"`, 1); got != want {
		t.Errorf("after removal %q, want %q", got, want)
	}
}

func TestStates(t *testing.T) {
	e := sandbox(t)
	state := func() Status { return Statuses(e)[0] }
	if s := state(); s.State != NotFound {
		t.Errorf("without the agent: %v", s)
	}
	if err := os.WriteFile(filepath.Join(e.Vars["PATH"], executableName("claude")), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	if s := state(); s.State != Available {
		t.Errorf("with the agent: %v", s)
	}
	must(t)(Install(e, "claude"))
	if s := state(); s.State != Installed || s.Version != 1 {
		t.Errorf("after install: %v", s)
	}
	script := targets[0].script(e, e.Vars["CLAUDE_CONFIG_DIR"])
	write(t, script, strings.Replace(read(t, script), "VERSION=1", "VERSION=0", 1))
	if s := state(); s.State != Outdated || s.Version != 0 {
		t.Errorf("with an old script: %v", s)
	}
	must(t)(Install(e, "claude"))
	path := settingsPath(e, "claude")
	write(t, path, strings.Replace(read(t, path), `"timeout": 10`, `"timeout": 99`, 1))
	if s := state(); s.State != Outdated {
		t.Errorf("with an old entry: %v", s)
	}
	must(t)(Install(e, "claude"))
	if got := read(t, path); strings.Count(got, "qcrew-agent-state") != 1 || strings.Contains(got, `"timeout": 99`) {
		t.Errorf("an update did not replace the entry: %s", got)
	}
	write(t, path, "{")
	if s := state(); s.State != Outdated || s.Problem == "" {
		t.Errorf("with a broken file: %v", s)
	}
}

func TestIntegrationWithoutItsAgent(t *testing.T) {
	e := sandbox(t)
	must(t)(Install(e, "claude"))
	if s := Statuses(e)[0]; s.State != Installed || s.Found {
		t.Errorf("got %v", s)
	}
}

func executableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func TestBrokenFilesStay(t *testing.T) {
	tests := []struct{ id, file, content string }{
		{"claude", "settings.json", "{"},
		{"claude", "settings.json", "// note\n{}"},
		{"claude", "settings.json", "[]"},
		{"claude", "settings.json", `{"a":1,"a":2}`},
		{"claude", "settings.json", `{"hooks":{"Stop":[],"Stop":[]}}`},
		{"claude", "settings.json", `{"hooks":[]}`},
		{"claude", "settings.json", `{"hooks":{"SessionStart":{}}}`},
		{"codex", "hooks.json", "not json"},
		{"codex", "config.toml", "a = "},
		{"codex", "config.toml", "a = 1\na = 2\n"},
		{"codex", "config.toml", "features = 1\n"},
		{"codex", "config.toml", "features = { hooks = false }\n"},
	}
	for _, tt := range tests {
		e := sandbox(t)
		dir := filepath.Dir(settingsPath(e, tt.id))
		path := filepath.Join(dir, tt.file)
		write(t, path, tt.content)
		_, err := Install(e, tt.id)
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("%s %q: error %v", tt.file, tt.content, err)
		}
		entries, readErr := os.ReadDir(dir)
		if readErr != nil || len(entries) != 1 || read(t, path) != tt.content {
			t.Errorf("%s %q: something was written", tt.file, tt.content)
		}
	}
}

func TestCodexConfig(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", "[features]\nhooks = true\n"},
		{"model = \"m\"\n", "model = \"m\"\n\n[features]\nhooks = true\n"},
		{"[features] # f\nother = true\n", "[features] # f\nhooks = true\nother = true\n"},
		{"[features]\r\n  hooks = false # why\r\n", "[features]\r\n  hooks = true # why\r\n"},
		{"[features]\ncodex_hooks = true\n[x]\nhooks = false\n", "[features]\nhooks = true\n[x]\nhooks = false\n"},
		{"[features]\nhooks=true", "[features]\nhooks=true"},
		{"[profiles.a.features]\ncodex_hooks = true\n", "[profiles.a.features]\ncodex_hooks = true\n\n[features]\nhooks = true\n"},
	}
	for _, tt := range tests {
		got, err := enableCodexHooks([]byte(tt.in))
		if err != nil || string(got) != tt.want {
			t.Errorf("%q: %q, %v, want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestBackupsAndPermissions(t *testing.T) {
	e := sandbox(t)
	path := settingsPath(e, "claude")
	write(t, path, foreign)
	done := must(t)(Install(e, "claude"))
	backups := done[1].Backup
	if done[1].Path != path || backups != filepath.Join(filepath.Dir(path), "backups") {
		t.Fatalf("changes %v", done)
	}
	entries, err := os.ReadDir(backups)
	if err != nil || len(entries) != 1 || read(t, filepath.Join(backups, entries[0].Name())) != foreign {
		t.Fatalf("backups %v, %v", entries, err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	info, _ := entries[0].Info()
	kept, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 || kept.Mode().Perm() != 0o640 {
		t.Errorf("modes: backup %v, file %v", info.Mode(), kept.Mode())
	}
}

func TestLinks(t *testing.T) {
	e := sandbox(t)
	path := settingsPath(e, "claude")
	real := filepath.Join(e.Home, "dotfiles.json")
	write(t, real, "{}")
	if err := os.Link(real, path); err != nil {
		t.Skip("no hard links:", err)
	}
	if _, err := Install(e, "claude"); err == nil || read(t, real) != "{}" {
		t.Errorf("a hard link was written: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, path); err != nil {
		t.Skip("no symbolic links:", err)
	}
	preview := must(t)(Preview(e, "claude", false))
	must(t)(Install(e, "claude"))
	// The copy is where the preview says: beside the link, not beside its target.
	backups := filepath.Join(filepath.Dir(path), "backups")
	var said string
	for _, c := range preview {
		if c.Path == path {
			said = c.Backup
		}
	}
	entries, err := os.ReadDir(backups)
	if said != backups || err != nil || len(entries) == 0 {
		t.Errorf("preview names %q, copies in %s: %v, %v", said, backups, entries, err)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is gone: %v", err)
	}
	must(t)(Remove(e, "claude"))
	if read(t, real) != "{}" {
		t.Errorf("after removal %q", read(t, real))
	}
}

func TestChangeBetweenReadAndWrite(t *testing.T) {
	e := sandbox(t)
	path := settingsPath(e, "claude")
	write(t, path, "{}")
	edits, err := planFor(e, "claude", false)
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, `{"a":1}`)
	if err := apply(edits); !errors.Is(err, ErrChanged) {
		t.Errorf("error %v", err)
	}
	if _, err := os.Stat(edits[0].path); err == nil || read(t, path) != `{"a":1}` {
		t.Error("something was written")
	}
}

func TestForeignScriptStays(t *testing.T) {
	e := sandbox(t)
	script := targets[1].script(e, e.Vars["CODEX_HOME"])
	write(t, script, "mine")
	if _, err := Install(e, "codex"); err == nil {
		t.Error("installed over a foreign file")
	}
	must(t)(Remove(e, "codex"))
	if read(t, script) != "mine" {
		t.Error("the foreign file changed")
	}
}
