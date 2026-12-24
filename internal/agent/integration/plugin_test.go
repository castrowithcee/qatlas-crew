package integration

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var pluginAgents = []struct {
	id, folder string
	files      []string
}{
	{"pi", ".pi/agent", []string{"extensions/qcrew-agent-state.ts"}},
	{"omp", ".omp/agent", []string{"extensions/qcrew-omp-agent-state.ts"}},
	{"hermes", ".hermes", []string{"plugins/qcrew-agent-state/__init__.py",
		"plugins/qcrew-agent-state/plugin.yaml", "config.yaml"}},
}

func stateOf(e Env, id string) Status {
	for _, s := range Statuses(e) {
		if s.ID == id {
			return s
		}
	}
	return Status{}
}

func TestPluginsInstallUpdateRemove(t *testing.T) {
	for _, a := range pluginAgents {
		for _, goos := range []string{"linux", "windows"} {
			e, dir := homeOnly(t, goos, a.folder)
			path := func(name string) string { return filepath.Join(dir, filepath.FromSlash(name)) }
			preview := must(t)(Preview(e, a.id, false))
			if done := must(t)(Install(e, a.id)); !slices.Equal(preview, done) || len(done) != len(a.files) {
				t.Errorf("%s: preview %v, install %v", a.id, preview, done)
			}
			for _, name := range a.files {
				if got := read(t, path(name)); strings.Contains(got, "@AGENT@") || strings.Contains(got, "@include") {
					t.Errorf("%s %s: not filled in: %s", a.id, name, got)
				}
			}
			if got := stateOf(e, a.id); got.State != Installed || got.Version != 1 || got.Problem != "" {
				t.Errorf("%s: %+v", a.id, got)
			}
			if again := must(t)(Install(e, a.id)); len(again) != 0 {
				t.Errorf("%s: a second install changes %v", a.id, again)
			}
			write(t, path(a.files[0]), read(t, path(a.files[0]))+"\n")
			if got := stateOf(e, a.id).State; got != Outdated {
				t.Errorf("%s changed: %s", a.id, got)
			}
			must(t)(Install(e, a.id))
			must(t)(Remove(e, a.id))
			for _, name := range a.files {
				if _, err := os.Stat(path(name)); !os.IsNotExist(err) {
					t.Errorf("%s: %s is still there", a.id, name)
				}
			}
		}
	}
}

func TestPluginsLeaveForeignFiles(t *testing.T) {
	for _, a := range pluginAgents {
		e, dir := homeOnly(t, "linux", a.folder)
		path := filepath.Join(dir, filepath.FromSlash(a.files[0]))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		config := filepath.Join(dir, "config.yaml")
		enabled := "plugins:\n  enabled:\n    - qcrew-agent-state\n"
		write(t, path, "mine\n")
		write(t, config, enabled)
		if _, err := Install(e, a.id); err == nil || read(t, path) != "mine\n" {
			t.Errorf("%s: %v", a.id, err)
		}
		must(t)(Remove(e, a.id))
		if read(t, path) != "mine\n" || read(t, config) != enabled {
			t.Errorf("%s: removal touched what is not ours", a.id)
		}
	}
}

func TestHermesRemovesWhatPythonCompiled(t *testing.T) {
	e, dir := homeOnly(t, "linux", ".hermes")
	plugin := filepath.Join(dir, "plugins", hermesPlugin)
	must(t)(Install(e, "hermes"))
	cache := filepath.Join(plugin, "__pycache__")
	if err := os.Mkdir(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(cache, "__init__.cpython-312.pyc"), "x")
	preview := must(t)(Preview(e, "hermes", true))
	if done := must(t)(Remove(e, "hermes")); !slices.Equal(preview, done) || len(done) != 4 {
		t.Errorf("preview %v, removal %v", preview, done)
	}
	if _, err := os.Stat(plugin); !os.IsNotExist(err) {
		t.Errorf("the plugin folder is still there: %v", files(t, plugin))
	}
}

func TestPluginFolders(t *testing.T) {
	root := t.TempDir()
	at := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }
	for _, tt := range []struct {
		dir  func(Env) (string, error)
		goos string
		vars map[string]string
		want string
	}{
		{piDir, "linux", nil, at(".pi", "agent")},
		{piDir, "linux", map[string]string{"PI_CODING_AGENT_DIR": "~/own"}, at("own")},
		{ompDir, "linux", nil, at(".omp", "agent")},
		{ompDir, "linux", map[string]string{"PI_CONFIG_DIR": "custom"}, at("custom", "agent")},
		{ompDir, "linux", map[string]string{"PI_CODING_AGENT_DIR": at("shared"), "PI_CONFIG_DIR": "x"}, at("shared")},
		{hermesDir, "linux", map[string]string{"LOCALAPPDATA": at("local")}, at(".hermes")},
		{hermesDir, "windows", map[string]string{"HERMES_HOME": at("h"), "LOCALAPPDATA": at("local")}, at("h")},
		{hermesDir, "windows", map[string]string{"LOCALAPPDATA": at("local")}, at("local", "hermes")},
		{hermesDir, "windows", map[string]string{"HOME": root, "USERPROFILE": root, "LOCALAPPDATA": at("local")},
			at("local", "hermes")},
		{hermesDir, "windows", map[string]string{"HOME": root, "USERPROFILE": at("p"), "LOCALAPPDATA": at("local")},
			at(".hermes")},
	} {
		if got, err := tt.dir(Env{GOOS: tt.goos, Home: root, Vars: tt.vars}); err != nil || got != tt.want {
			t.Errorf("%s %v: %q, %v, want %q", tt.goos, tt.vars, got, err, tt.want)
		}
	}
}

func TestOmpNeedsAFolderOfItsOwn(t *testing.T) {
	e, dir := homeOnly(t, "linux", "shared")
	e.Vars["PI_CODING_AGENT_DIR"] = dir
	must(t)(Install(e, "pi"))
	if _, err := Install(e, "omp"); err == nil || !strings.Contains(err.Error(), "same folder") {
		t.Errorf("installed: %v", err)
	}
	must(t)(Remove(e, "omp"))
	if got := stateOf(e, "pi").State; got != Installed {
		t.Errorf("pi: %s", got)
	}
}
