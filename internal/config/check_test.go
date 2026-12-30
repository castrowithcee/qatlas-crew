package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	if got := Check(filepath.Join(t.TempDir(), "config.yaml")); len(got) != 0 {
		t.Errorf("without a file: %q", got)
	}
	if got := Check(settingsFile(t, "format: 1\ntheme: nord\n")); len(got) != 0 {
		t.Errorf("good file: %q", got)
	}
	got := Check(settingsFile(t, "format: 1\ntheme: nord\nscrollback_lines: 1\nnope: 1\n"))
	if len(got) != 2 || !strings.HasPrefix(got[0], "config.yaml:3: ") || !strings.HasPrefix(got[1], "config.yaml:4: ") {
		t.Errorf("partly wrong file: %q", got)
	}
	if got := Check(settingsFile(t, "format: 1\nkeys: [\n")); len(got) != 1 || !strings.Contains(got[0], "line ") {
		t.Errorf("broken file: %q", got)
	}
	if got := Check(t.TempDir()); len(got) == 0 {
		t.Error("a folder in place of the file is no problem")
	}
}

func TestDefaultDocument(t *testing.T) {
	data, err := DefaultDocument()
	if err != nil {
		t.Fatal(err)
	}
	cfg, problems := Parse("config.yaml", data)
	if len(problems) != 0 || !reflect.DeepEqual(cfg, Default()) {
		t.Errorf("%v, %+v", problems, cfg)
	}
	// The commented keys are the default ones once the marks are gone.
	head, keys, ok := strings.Cut(string(data), "# keys:\n")
	if !ok {
		t.Fatal("no keys")
	}
	cfg, problems = Parse("config.yaml", []byte(head+"keys:\n"+strings.ReplaceAll(keys, "#   ", "  ")))
	if len(problems) != 0 || !reflect.DeepEqual(cfg.Keymap().Bound, DefaultKeymap().Bound) {
		t.Errorf("%v, %+v", problems, cfg.Keymap().Bound)
	}
}

func TestSudoKeep(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\nsudo_keep: once\n"))
	if len(probs) != 0 || cfg.Sudo.Keep != SudoOnce {
		t.Errorf("%q %v", cfg.Sudo.Keep, probs)
	}
	cfg, probs = Parse("config.yaml", []byte("format: 1\nsudo_keep: forever\n"))
	if len(probs) != 1 || cfg.Sudo.Keep != SudoFiveMinutes {
		t.Errorf("%q %v", cfg.Sudo.Keep, probs)
	}
}

func TestSudoAskShared(t *testing.T) {
	for text, want := range map[string]struct {
		ask bool
		bad int
	}{"": {true, 0}, "sudo_ask_shared: false\n": {false, 0}, "sudo_ask_shared: never\n": {true, 1}} {
		cfg, probs := Parse("config.yaml", []byte("format: 1\n"+text))
		if cfg.Sudo.AskShared != want.ask || len(probs) != want.bad {
			t.Errorf("%q: %t, %v", text, cfg.Sudo.AskShared, probs)
		}
	}
}
