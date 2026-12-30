package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSettings(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func contents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const commented = `# my settings
format: 1

narrow_width:   50   # phone
worktree_directory: "~/trees # not a comment"
file_editor: 'builtin'
prompt_key:
something_new: {a: [1, 2]}
keys:
  prefix: ctrl+a   # mine
commands:
  - key: prefix+alt+g
    command: lazygit
`

func TestSetKeepsTheRestOfTheFile(t *testing.T) {
	for _, c := range []struct {
		name  string
		value any
		old   string
		new   string
	}{
		{"narrow_width", 72, "narrow_width:   50   # phone", "narrow_width:   72   # phone"},
		{"worktree_directory", "~/w #1", `"~/trees # not a comment"`, `'~/w #1'`},
		{"file_editor", "external", `file_editor: 'builtin'`, "file_editor: external"},
		{"prompt_key", "", "prompt_key:\n", "prompt_key: \"\"\n"},
		{"notify_delivery", "off", "command: lazygit\n", "command: lazygit\nnotify_delivery: off\n"},
		{"update_check", false, "command: lazygit\n", "command: lazygit\nupdate_check: false\n"},
	} {
		for _, eol := range []string{"\n", "\r\n"} {
			convert := func(s string) string { return strings.ReplaceAll(s, "\n", eol) }
			path := writeSettings(t, convert(commented))
			if err := ReadFile(path).Set(c.name, c.value); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			want := convert(strings.Replace(commented, c.old, c.new, 1))
			if got := contents(t, path); got != want {
				t.Errorf("%s: got\n%q\nwant\n%q", c.name, got, want)
			}
			if got := ReadFile(path).Value(c.name); got != c.value {
				t.Errorf("%s reads back as %v", c.name, got)
			}
		}
	}
}

func TestSetWritesAMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "config.yaml")
	if err := ReadFile(path).Set("notify_sound", true); err != nil {
		t.Fatal(err)
	}
	if got := contents(t, path); got != "format: 1\nnotify_sound: true\n" {
		t.Errorf("got %q", got)
	}
}

func TestSetLeavesUnusableFilesAlone(t *testing.T) {
	for _, content := range []string{
		"format: 2\nnarrow_width: 30\n", "format: 1\nkeys: [\n", "narrow_width: 30\n", "- a\n", "",
		"{format: 1, narrow_width: 30}\n", "format: 1\nnarrow_width: &w 30\n", "format: 1\nnarrow_width:\n  30\n",
	} {
		path := writeSettings(t, content)
		if err := ReadFile(path).Set("narrow_width", 40); err == nil {
			t.Errorf("%q was written", content)
		}
		if got := contents(t, path); got != content {
			t.Errorf("%q became %q", content, got)
		}
	}
}

func TestSetRefusesWrongValues(t *testing.T) {
	content := "format: 1\nkeys:\n  zoom: ctrl+alt+z\n"
	path := writeSettings(t, content)
	for name, value := range map[string]any{
		"narrow_width": 5, "scrollback_lines": "many", "worktree_directory": "relative", "prompt_key": "ctrl+alt+z",
		"prompt_layout": "left",
	} {
		if err := ReadFile(path).Set(name, value); err == nil {
			t.Errorf("%s: %v was accepted", name, value)
		}
	}
	if got := contents(t, path); got != content {
		t.Errorf("the file became %q", got)
	}
}

func TestSetDoesNotOverwriteAChangedFile(t *testing.T) {
	path := writeSettings(t, "format: 1\n")
	for _, before := range []File{ReadFile(path), ReadFile(filepath.Join(t.TempDir(), "config.yaml"))} {
		target := before.store.Path()
		if err := os.WriteFile(target, []byte("format: 1\nnarrow_width: 30\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := before.Set("narrow_width", 40); !errors.Is(err, ErrChanged) {
			t.Errorf("got %v", err)
		}
		if got := contents(t, target); got != "format: 1\nnarrow_width: 30\n" {
			t.Errorf("the file became %q", got)
		}
	}
}

func TestSetTakesThePromptLayouts(t *testing.T) {
	path := writeSettings(t, "format: 1\n")
	for _, as := range []string{PromptLine, PromptBelow, PromptSidebar, PromptFree, PromptLarge} {
		if err := ReadFile(path).Set("prompt_layout", as); err != nil {
			t.Fatal(err)
		}
		if f := ReadFile(path); f.Config.PromptLayout != as || len(f.Problems) != 0 {
			t.Errorf("%q, %v", f.Config.PromptLayout, f.Problems)
		}
	}
}

func TestEarlierPromptLayoutIsTheSidebar(t *testing.T) {
	content := "format: 1\nprompt_layout: beside\n"
	path := writeSettings(t, content)
	if f := ReadFile(path); f.Config.PromptLayout != PromptSidebar || len(f.Problems) != 0 {
		t.Errorf("%q, %v", f.Config.PromptLayout, f.Problems)
	}
	if got := contents(t, path); got != content {
		t.Errorf("the file became %q", got)
	}
}
