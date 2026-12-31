package config

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestParseValid(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\nscrollback_lines: 500\n"))
	if len(probs) != 0 || cfg.ScrollbackLines != 500 {
		t.Fatalf("got %+v, %v", cfg, probs)
	}
}

func TestParseAgentRules(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\nagent_rules_update: false\nupdate_check: false\nagent_rules_url: https://example.test/r/\n"))
	if len(probs) != 0 || cfg.AgentRulesUpdate || cfg.AgentRulesURL != "https://example.test/r/" {
		t.Fatalf("got %+v, %v", cfg, probs)
	}
	for _, bad := range []string{"agent_rules_url: http://example.test/", "agent_rules_url: https://u@example.test/", "agent_rules_update: maybe", "update_check: maybe"} {
		cfg, probs = Parse("config.yaml", []byte("format: 1\n"+bad+"\n"))
		if len(probs) != 1 || probs[0].Line != 2 || !reflect.DeepEqual(cfg, Default()) {
			t.Errorf("%s: %+v, %v", bad, cfg, probs)
		}
	}
}

func TestParseDefaultsWhenSettingOmitted(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\n"))
	if len(probs) != 0 || !reflect.DeepEqual(cfg, Default()) {
		t.Fatalf("got %+v, %v", cfg, probs)
	}
}

func TestParseProblems(t *testing.T) {
	cases := []struct {
		name, in, want string
		line           int
	}{
		{"out of range", "format: 1\nscrollback_lines: 5\n", "scrollback_lines must be", 2},
		{"wrong type", "format: 1\n\nscrollback_lines: lots\n", "scrollback_lines must be", 3},
		{"unknown key", "format: 1\nthem: 1\n", `unknown setting "them"`, 2},
		{"unknown format", "format: 9\n", "unknown format", 1},
		{"missing format", "scrollback_lines: 200\n", "missing", 0},
		{"syntax", "format: 1\nscrollback_lines: [\n", "line", 0},
		{"empty", "", "no settings", 0},
		{"not a mapping", "- a\n", "expected", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg, probs := Parse("config.yaml", []byte(c.in))
			if len(probs) != 1 || !strings.Contains(probs[0].Msg, c.want) || probs[0].Line != c.line {
				t.Fatalf("probs = %+v", probs)
			}
			if !reflect.DeepEqual(cfg, Default()) {
				t.Fatalf("cfg = %+v, want defaults", cfg)
			}
		})
	}
}

func TestParseKeepsValidSettingsNextToBadOnes(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\nscrollback_lines: 300\nextra: x\n"))
	if len(probs) != 1 || cfg.ScrollbackLines != 300 {
		t.Fatalf("got %+v, %v", cfg, probs)
	}
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestManagerMissingFileUsesDefaults(t *testing.T) {
	m, probs, err := Open(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil || len(probs) != 0 || !reflect.DeepEqual(m.Config(), Default()) {
		t.Fatalf("got %+v, %v, %v", m.Config(), probs, err)
	}
}

func TestManagerReload(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	write(t, p, "format: 1\nscrollback_lines: 200\n")
	m, _, err := Open(p)
	if err != nil || m.Config().ScrollbackLines != 200 {
		t.Fatalf("open: %+v %v", m.Config(), err)
	}
	if changed, _ := m.Reload(); changed {
		t.Fatal("unchanged file reported as changed")
	}
	write(t, p, "format: 1\nscrollback_lines: 99999999\n")
	changed, probs := m.Reload()
	if !changed || len(probs) != 1 || !reflect.DeepEqual(m.Config(), Default()) {
		t.Fatalf("bad reload: %v %v %+v", changed, probs, m.Config())
	}
	write(t, p, "format: 1\nscrollback_lines: 400\n")
	if changed, probs := m.Reload(); !changed || len(probs) != 0 || m.Config().ScrollbackLines != 400 {
		t.Fatalf("good reload: %v %v %+v", changed, probs, m.Config())
	}
	os.Remove(p)
	if changed, _ := m.Reload(); !changed || !reflect.DeepEqual(m.Config(), Default()) {
		t.Fatalf("removed file should give defaults, got %+v", m.Config())
	}
}

func TestUnreadableFileIsReported(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a non-root user on Linux or macOS")
	}
	p := filepath.Join(t.TempDir(), "config.yaml")
	write(t, p, "format: 1\nscrollback_lines: 200\n")
	m, _, err := Open(p)
	if err != nil || m.Config().ScrollbackLines != 200 {
		t.Fatalf("open: %+v %v", m.Config(), err)
	}
	if err := os.Chmod(p, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(p, 0o600) })
	changed, probs := m.Reload()
	if changed || len(probs) != 1 || m.Config().ScrollbackLines != 200 {
		t.Fatalf("got %v %v %+v", changed, probs, m.Config())
	}
}

func TestUnknownFormatFileStaysUnchanged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	const orig = "format: 42\nscrollback_lines: 200\n"
	write(t, p, orig)
	m, probs, _ := Open(p)
	if len(probs) != 1 || !reflect.DeepEqual(m.Config(), Default()) {
		t.Fatalf("probs %v cfg %+v", probs, m.Config())
	}
	if got, _ := os.ReadFile(p); string(got) != orig {
		t.Fatalf("file changed: %s", got)
	}
}

func TestWatch(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	write(t, p, "format: 1\n")
	m, _, _ := Open(p)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan Config, 1)
	go m.Watch(ctx, 5*time.Millisecond, func(c Config, _ []Problem) {
		select {
		case got <- c:
		default:
		}
	})
	write(t, p, "format: 1\nscrollback_lines: 321\n")
	var c Config
	testutil.WaitFor(t, 5*time.Second, "reload callback", func() bool {
		select {
		case c = <-got:
			return true
		default:
			return false
		}
	})
	if c.ScrollbackLines != 321 {
		t.Fatalf("got %+v", c)
	}
}

func TestFileEditor(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\nfile_editor: external\n"))
	if len(probs) != 0 || cfg.FileEditor != EditorExternal {
		t.Error(cfg, probs)
	}
	cfg, probs = Parse("config.yaml", []byte("format: 1\nfile_editor: vim\n"))
	if len(probs) != 1 || probs[0].Line != 2 || cfg.FileEditor != EditorBuiltin {
		t.Error(cfg, probs)
	}
}

func TestTerminalImages(t *testing.T) {
	if !Default().TerminalImages {
		t.Error("images are off by default")
	}
	cfg, probs := Parse("config.yaml", []byte("format: 1\nterminal_images: false\n"))
	if len(probs) != 0 || cfg.TerminalImages {
		t.Error(cfg, probs)
	}
	cfg, probs = Parse("config.yaml", []byte("format: 1\nterminal_images: maybe\n"))
	if len(probs) != 1 || probs[0].Line != 2 || !cfg.TerminalImages {
		t.Error(cfg, probs)
	}
}

func TestSaveContents(t *testing.T) {
	for content, want := range map[string]struct{ on, unknown bool }{
		"":                                   {false, true},
		"format: 1\n":                        {false, false},
		"format: 1\nsave_contents: true\n":   {true, false},
		"format: 1\nsave_contents: false\n":  {false, false},
		"format: 1\nsave_contents: maybe\n":  {false, true},
		"format: 1\ntheme: maybe\n":          {false, false},
		"format: 1\nterminal_colors: mine\n": {false, false},
		"format: 9\nsave_contents: true\n":   {false, true},
		"format: 1\nsave_contents: [\n":      {false, true},
	} {
		f := ReadFile(writeSettings(t, content))
		if on, unknown := f.Config.SaveContents, f.Unknown("save_contents"); on != want.on || unknown != want.unknown {
			t.Errorf("%q: on %v, unknown %v", content, on, unknown)
		}
	}
	if f := ReadFile(filepath.Join(t.TempDir(), "config.yaml")); f.Config.SaveContents || f.Unknown("save_contents") {
		t.Error("without a file the setting is not off")
	}
}

func TestRestartPrograms(t *testing.T) {
	if !Default().RestartPrograms {
		t.Error("programs do not start again by default")
	}
	cfg, probs := Parse("config.yaml", []byte("format: 1\nrestart_programs: false\n"))
	if len(probs) != 0 || cfg.RestartPrograms {
		t.Error(cfg, probs)
	}
	cfg, probs = Parse("config.yaml", []byte("format: 1\nrestart_programs: maybe\n"))
	if len(probs) != 1 || probs[0].Line != 2 || !cfg.RestartPrograms {
		t.Error(cfg, probs)
	}
}

func TestAllowNested(t *testing.T) {
	if Default().AllowNested {
		t.Error("nested sessions are allowed by default")
	}
	cfg, probs := Parse("config.yaml", []byte("format: 1\nallow_nested: true\n"))
	if len(probs) != 0 || !cfg.AllowNested {
		t.Error(cfg, probs)
	}
	cfg, probs = Parse("config.yaml", []byte("format: 1\nallow_nested: maybe\n"))
	if len(probs) != 1 || probs[0].Line != 2 || cfg.AllowNested {
		t.Error(cfg, probs)
	}
}

func TestPromptKey(t *testing.T) {
	for value, want := range map[string]string{
		`""`: "", "ctrl+e": "ctrl+e", "Shift+Ctrl+E": "ctrl+shift+e", "f5": "f5", "alt+enter": "alt+enter",
	} {
		cfg, probs := Parse("config.yaml", []byte("format: 1\nprompt_key: "+value+"\n"))
		if len(probs) != 0 || cfg.PromptKey != want {
			t.Errorf("%s: %q, %v", value, cfg.PromptKey, probs)
		}
	}
	for _, value := range []string{"e", "shift+e", "ctrl+b", "esc", "enter", "f13", "super+e", "ctrl+", "[1]"} {
		cfg, probs := Parse("config.yaml", []byte("format: 1\nprompt_key: "+value+"\n"))
		if want := map[bool]string{true: "", false: "ctrl+g"}[value == "ctrl+b"]; len(probs) != 1 || cfg.PromptKey != want {
			t.Errorf("%s: %q, %v", value, cfg.PromptKey, probs)
		}
	}
}

// The default key gives way to whatever the user has given ctrl+g to.
func TestDefaultPromptKey(t *testing.T) {
	for text, want := range map[string]string{
		"":                             "ctrl+g",
		"prompt_key:":                  "",
		"keys:\n  help: prefix+ctrl+g": "ctrl+g",
		"keys:\n  help: ctrl+g":        "",
		"keys:\n  prefix: ctrl+g":      "",
		"image_paste_key: ctrl+g":      "",
		"commands:\n  - key: ctrl+g\n    command: lazygit": "",
	} {
		cfg, probs := Parse("config.yaml", []byte("format: 1\n"+text+"\n"))
		if len(probs) != 0 || cfg.PromptKey != want {
			t.Errorf("%q: %q, want %q, %v", text, cfg.PromptKey, want, probs)
		}
	}
	if cfg, _ := Parse("config.yaml", []byte("format: 1\nkeys:\n  help: ctrl+g\n")); cfg.Keymap().direct["ctrl+g"].Action != "help" {
		t.Error("the action has lost its key")
	}
}

func TestImagePasteKey(t *testing.T) {
	for _, c := range []struct {
		text, want string
		problems   int
	}{
		{"", "ctrl+v", 0},
		{`image_paste_key: ""`, "", 0},
		{"image_paste_key: Alt+V", "alt+v", 0},
		{"image_paste_key: v", "ctrl+v", 1},
		{"image_paste_key: ctrl+b", "ctrl+b", 1}, // the prefix, which wins
		{"image_paste_key: ctrl+e\nprompt_key: ctrl+e", "ctrl+e", 1},
		{"image_paste_key: ctrl+g\nkeys:\n  help: ctrl+g", "ctrl+g", 1},
		{"keys:\n  help: ctrl+v", "ctrl+v", 0}, // only the default gives way
	} {
		cfg, probs := Parse("config.yaml", []byte("format: 1\n"+c.text+"\n"))
		if len(probs) != c.problems || cfg.ImagePasteKey != c.want || c.problems > 0 && probs[0].Line != 2 {
			t.Errorf("%s: %q, %v", c.text, cfg.ImagePasteKey, probs)
		}
	}
}

func TestWorktreeDirectory(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\nworktree_directory: ~/trees\n"))
	if len(probs) != 0 || cfg.WorktreeDirectory != "~/trees" {
		t.Errorf("home: %q %v", cfg.WorktreeDirectory, probs)
	}
	cfg, probs = Parse("config.yaml", []byte("format: 1\nworktree_directory: trees\n"))
	if len(probs) != 1 || probs[0].Line != 2 || cfg.WorktreeDirectory != Default().WorktreeDirectory {
		t.Errorf("relative: %q %v", cfg.WorktreeDirectory, probs)
	}
}

func TestNarrowWidth(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\nnarrow_width: 40\n"))
	if len(probs) != 0 || cfg.NarrowWidth != 40 {
		t.Errorf("set: %d %v", cfg.NarrowWidth, probs)
	}
	for _, bad := range []string{"19", "201", "wide"} {
		cfg, probs = Parse("config.yaml", []byte("format: 1\nnarrow_width: "+bad+"\n"))
		if len(probs) != 1 || probs[0].Line != 2 || cfg.NarrowWidth != DefaultNarrowWidth {
			t.Errorf("%s: %d %v", bad, cfg.NarrowWidth, probs)
		}
	}
}

func TestStatusLineSetting(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\nstatus_line: false\n"))
	if len(probs) != 0 || cfg.StatusLine {
		t.Errorf("off: %t %v", cfg.StatusLine, probs)
	}
	cfg, probs = Parse("config.yaml", []byte("format: 1\nstatus_line: often\n"))
	if len(probs) != 1 || !cfg.StatusLine {
		t.Errorf("wrong: %t %v", cfg.StatusLine, probs)
	}
}

func TestSidebarSettings(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\nsidebar_content: stacked\nsidebar_when_hidden: gone\n"))
	want := DefaultSidebar()
	want.Content, want.WhenHidden = SidebarStacked, SidebarGone
	if len(probs) != 0 || cfg.Sidebar != want {
		t.Errorf("set: %+v %v", cfg.Sidebar, probs)
	}
	for _, bad := range []string{"sidebar_content: both", "sidebar_when_hidden: 3"} {
		cfg, probs = Parse("config.yaml", []byte("format: 1\n"+bad+"\n"))
		if len(probs) != 1 || probs[0].Line != 2 || cfg.Sidebar != DefaultSidebar() {
			t.Errorf("%s: %+v %v", bad, cfg.Sidebar, probs)
		}
	}
}

func TestPromptAlwaysOpenSetting(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\nprompt_always_open: true\n"))
	if len(probs) != 0 || !cfg.PromptAlwaysOpen || Default().PromptAlwaysOpen {
		t.Errorf("on: %t %v", cfg.PromptAlwaysOpen, probs)
	}
}

func TestSnippetRunSetting(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\nsnippet_run: false\n"))
	if len(probs) != 0 || cfg.SnippetRun || !Default().SnippetRun {
		t.Errorf("off: %t %v", cfg.SnippetRun, probs)
	}
}

func TestSSHOptions(t *testing.T) {
	if !Default().SSHOptions {
		t.Error("ssh runs without the options of crew by default")
	}
	cfg, probs := Parse("config.yaml", []byte("format: 1\nssh_options: false\n"))
	if len(probs) != 0 || cfg.SSHOptions {
		t.Error(cfg, probs)
	}
}

func TestUpdateSettings(t *testing.T) {
	if cfg := Default(); cfg.PreviewChannel() || cfg.AutoUpdates() || cfg.UpdateChannel != ChannelStable {
		t.Errorf("defaults: %q, %t", cfg.UpdateChannel, cfg.UpdateAuto)
	}
	cfg, probs := Parse("config.yaml", []byte("format: 1\nupdate_channel: preview\nupdate_auto: true\n"))
	if len(probs) != 0 || !cfg.PreviewChannel() || !cfg.AutoUpdates() {
		t.Errorf("%v, %q, %t", probs, cfg.UpdateChannel, cfg.UpdateAuto)
	}
	if cfg, _ = Parse("config.yaml", []byte("format: 1\nupdate_auto: true\nupdate_check: false\n")); cfg.AutoUpdates() {
		t.Error("update_check: false does not turn automatic updates off")
	}
	for _, bad := range []string{"update_channel: beta", "update_auto: maybe"} {
		if _, probs := Parse("config.yaml", []byte("format: 1\n"+bad+"\n")); len(probs) != 1 {
			t.Errorf("%s: %v", bad, probs)
		}
	}
}
