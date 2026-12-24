package integration

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var opencodeFiles = []string{"plugins/qcrew-agent-state.js", tuiPlugin, tuiFolder + "/tui.js", "tui.jsonc", "cli.json"}

func TestOpenCodeInstallUpdateRemove(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		e, dir := homeOnly(t, goos, ".config/opencode")
		path := func(name string) string { return filepath.Join(dir, filepath.FromSlash(name)) }
		preview := must(t)(Preview(e, "opencode", false))
		if done := must(t)(Install(e, "opencode")); !slices.Equal(preview, done) || len(done) != len(opencodeFiles) {
			t.Errorf("preview %v, install %v", preview, done)
		}
		for _, name := range opencodeFiles[:3] {
			if got := read(t, path(name)); strings.Contains(got, "@AGENT@") || strings.Contains(got, "@include") {
				t.Errorf("%s not filled in", name)
			}
		}
		if got := read(t, path("tui.jsonc")); got != "{\n  \"plugin\": [\n    \"./qcrew-tui-session.js\"\n  ]\n}\n" {
			t.Errorf("tui.jsonc: %q", got)
		}
		if got := read(t, path("cli.json")); got != "{\n  \"plugins\": [\n    \"./qcrew-opencode\"\n  ]\n}\n" {
			t.Errorf("cli.json: %q", got)
		}
		if got := stateOf(e, "opencode"); got.State != Installed || got.Version != 1 || got.Problem != "" {
			t.Errorf("%+v", got)
		}
		if again := must(t)(Install(e, "opencode")); len(again) != 0 {
			t.Errorf("a second install changes %v", again)
		}
		must(t)(Remove(e, "opencode"))
		// The lock files of the settings stay, as beside every settings file.
		left := slices.DeleteFunc(files(t, dir), func(f string) bool { return strings.HasSuffix(f, ".lock") })
		if len(left) != 0 {
			t.Errorf("left %v", left)
		}
		if _, err := os.Stat(path(tuiFolder)); !os.IsNotExist(err) {
			t.Error("the folder of qcrew is still there")
		}
	}
}

func TestOpenCodeMissingPartIsOutdated(t *testing.T) {
	for _, name := range opencodeFiles[1:] {
		e, dir := homeOnly(t, "linux", ".config/opencode")
		must(t)(Install(e, "opencode"))
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
		if got := stateOf(e, "opencode").State; got != Outdated {
			t.Errorf("without %s: %s", name, got)
		}
		must(t)(Install(e, "opencode"))
		if got := stateOf(e, "opencode").State; got != Installed {
			t.Errorf("%s again: %s", name, got)
		}
	}
}

// Removing gives back every byte of the settings, with comments and commas.
func TestOpenCodeSettingsKeepTheirBytes(t *testing.T) {
	for name, original := range map[string]string{
		"comments": "{\n  // Keep this comment.\n  \"theme\": \"system\",\n  \"plugin\": [\"example\", " +
			"[\"configured\", {\"enabled\": true}]],\n}\n",
		"one per line": "{\n  \"plugin\": [\n    \"a\", // about a\n    \"b\" /* about b */\n  ]\n}\n",
		"trailing":     "{\n  \"plugin\": [\n    \"a\",\n    // end\n  ]\n}\n",
		"no key":       "{\n  \"theme\": \"x\" // why\n}\n",
		"no key comma": "{\r\n  \"theme\": \"x\",\r\n}\r\n",
		"one line":     `{"theme":"x","plugin":["a"]}`,
		"empty object": "{}\n",
		"open object":  "{\n}\n",
		"with mark":    "\ufeff{\n  \"a\": \"// no comment, ] }\"\n}\n",
	} {
		e, dir := homeOnly(t, "linux", ".config/opencode")
		path := filepath.Join(dir, "tui.jsonc")
		write(t, path, original)
		must(t)(Install(e, "opencode"))
		if got := read(t, path); !strings.Contains(got, "./qcrew-tui-session.js") || !kept(original, got) {
			t.Errorf("%s: installed %q", name, got)
		}
		if got := stateOf(e, "opencode").State; got != Installed {
			t.Errorf("%s: %s", name, got)
		}
		must(t)(Remove(e, "opencode"))
		if got := read(t, path); got != original {
			t.Errorf("%s: %q, want %q", name, got, original)
		}
	}
}

// kept reports whether every comment of before is still in after.
func kept(before, after string) bool {
	for _, line := range strings.Split(before, "\n") {
		if i := strings.Index(line, "//"); i >= 0 && !strings.Contains(after, strings.TrimSpace(line[i:])) {
			return false
		}
	}
	return true
}

func TestOpenCodeRemovesEveryForm(t *testing.T) {
	for in, want := range map[string]string{
		`{"plugin":["./qcrew-tui-session.js","b"]}`:                                     `{"plugin":["b"]}`,
		`{"plugin":["a","./qcrew-tui-session.js","b"]}`:                                 `{"plugin":["a","b"]}`,
		`{"plugin":[["./qcrew-tui-session.js",{"on":true}]],"x":1}`:                     `{"x":1}`,
		`{"plugin":[{"package":"./qcrew-tui-session.js"},"b"],"x":1}`:                   `{"plugin":["b"],"x":1}`,
		"{\n  \"plugin\": [\n    \"a\", // c\n    \"./qcrew-tui-session.js\"\n  ]\n}\n": "{\n  \"plugin\": [\n    \"a\" // c\n  ]\n}\n",
	} {
		e, dir := homeOnly(t, "linux", ".config/opencode")
		write(t, filepath.Join(dir, "tui.json"), in)
		must(t)(Remove(e, "opencode"))
		if got := read(t, filepath.Join(dir, "tui.json")); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestOpenCodeRefusesUnreadableSettings(t *testing.T) {
	for _, tt := range []struct{ file, content string }{
		{"tui.json", "{\"plugin\": ["},
		{"tui.jsonc", `{"plugin": {}}`},
		{"cli.json", `{"plugins": "a"}`},
		{"cli.json", `[]`},
		{"tui.json", "{} /* open"},
		{"tui.json", `{"plugin":[,]}`},
		{"tui.json", `{"a":1,"a":2}`},
	} {
		e, dir := homeOnly(t, "linux", ".config/opencode")
		write(t, filepath.Join(dir, tt.file), tt.content)
		if _, err := Install(e, "opencode"); err == nil || len(files(t, dir)) != 1 {
			t.Errorf("%s %q: %v", tt.file, tt.content, err)
		}
		if got := read(t, filepath.Join(dir, tt.file)); got != tt.content {
			t.Errorf("%s: %q", tt.file, got)
		}
	}
}

// Cases adapted from herdr (src/integration/opencode_config.rs and tests.rs,
// Apache-2.0, see THIRD_PARTY_NOTICES.md).
func TestOpenCodeV2Registration(t *testing.T) {
	e, dir := homeOnly(t, "linux", ".config/opencode")
	cli := filepath.Join(dir, "cli.json")
	for _, pending := range []string{filepath.Join(dir, "tui.json"),
		filepath.Join(e.Home, ".local", "state", "opencode", "kv.json")} {
		if err := os.MkdirAll(filepath.Dir(pending), 0o700); err != nil {
			t.Fatal(err)
		}
		write(t, pending, "{}")
		must(t)(Install(e, "opencode"))
		if _, err := os.Stat(cli); !os.IsNotExist(err) {
			t.Error("cli.json is made while OpenCode still has to take over")
		}
		if got := stateOf(e, "opencode").State; got != Installed {
			t.Error(got)
		}
		must(t)(Remove(e, "opencode"))
		if err := os.Remove(pending); err != nil {
			t.Fatal(err)
		}
	}
	original := `{"theme":{"name":"c"},"plugins":[{"package":"./qcrew-opencode","options":{"custom":true}},"example"]}`
	write(t, cli, original)
	must(t)(Install(e, "opencode"))
	if got := read(t, cli); got != original {
		t.Errorf("an entry is added twice: %q", got)
	}
	must(t)(Remove(e, "opencode"))
	if got := read(t, cli); got != `{"theme":{"name":"c"},"plugins":["example"]}` {
		t.Errorf("%q", got)
	}
}

// A file of the same name that is not ours stays, with its entry.
func TestOpenCodeLeavesForeignFiles(t *testing.T) {
	for _, name := range opencodeFiles[:3] {
		e, dir := homeOnly(t, "linux", ".config/opencode")
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		write(t, path, "mine\n")
		tui := `{"plugin":["./qcrew-tui-session.js"]}`
		write(t, filepath.Join(dir, "tui.json"), tui)
		if _, err := Install(e, "opencode"); err == nil || read(t, path) != "mine\n" {
			t.Errorf("%s: %v", name, err)
		}
		must(t)(Remove(e, "opencode"))
		if read(t, path) != "mine\n" {
			t.Errorf("%s: removed", name)
		}
		entry := read(t, filepath.Join(dir, "tui.json"))
		if foreign := name != tuiFolder+"/tui.js"; foreign && entry != tui {
			t.Errorf("%s: %q", name, entry)
		}
	}
}

func TestOpenCodeAndKiloFolders(t *testing.T) {
	root := t.TempDir()
	xdg, own := filepath.Join(root, "xdg"), filepath.Join(root, "own")
	for _, tt := range []struct {
		id, want string
		vars     map[string]string
	}{
		{"opencode", filepath.Join(root, ".config", "opencode"), map[string]string{"OPENCODE_CONFIG_DIR": ""}},
		{"kilo", filepath.Join(root, ".config", "kilo"), nil},
		{"opencode", filepath.Join(xdg, "opencode"), map[string]string{"XDG_CONFIG_HOME": xdg}},
		{"kilo", filepath.Join(xdg, "kilo"), map[string]string{"XDG_CONFIG_HOME": xdg, "OPENCODE_CONFIG_DIR": own}},
		{"opencode", own, map[string]string{"XDG_CONFIG_HOME": xdg, "OPENCODE_CONFIG_DIR": own}},
		{"opencode", "", map[string]string{"XDG_CONFIG_HOME": "relative"}},
		{"kilo", "", map[string]string{"XDG_CONFIG_HOME": "relative"}},
	} {
		got := stateOf(Env{GOOS: "linux", Home: root, Vars: tt.vars}, tt.id)
		if got.Dir != tt.want || (tt.want == "") != (got.Problem != "") {
			t.Errorf("%s %v: %q %q, want %q", tt.id, tt.vars, got.Dir, got.Problem, tt.want)
		}
	}
}

func TestKiloInstallUpdateRemove(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		e, dir := homeOnly(t, goos, ".config/kilo")
		path := filepath.Join(dir, "plugin", "qcrew-agent-state.js")
		must(t)(Install(e, "kilo"))
		if got := stateOf(e, "kilo"); got.State != Installed || got.Version != 1 {
			t.Errorf("%+v", got)
		}
		write(t, path, read(t, path)+"\n")
		if got := stateOf(e, "kilo").State; got != Outdated {
			t.Error(got)
		}
		must(t)(Install(e, "kilo"))
		must(t)(Remove(e, "kilo"))
		if left := files(t, dir); len(left) != 0 {
			t.Errorf("left %v", left)
		}
		write(t, path, "mine\n")
		if _, err := Install(e, "kilo"); err == nil {
			t.Error("a foreign plugin is overwritten")
		}
		must(t)(Remove(e, "kilo"))
		if read(t, path) != "mine\n" {
			t.Error("a foreign plugin is removed")
		}
	}
}
