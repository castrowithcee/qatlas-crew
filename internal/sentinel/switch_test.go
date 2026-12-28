package sentinel

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// switchEnv is a temporary layout and machine with a settings folder of Claude Code.
func switchEnv(t *testing.T) (store.Layout, integration.Env, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "claude")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	e := integration.Env{GOOS: runtime.GOOS, Home: root, Vars: map[string]string{"CLAUDE_CONFIG_DIR": dir}}
	return store.Layout{Root: filepath.Join(root, "crew")}, e, filepath.Join(dir, "settings.json")
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSwitchAddsAndRemovesTheHook(t *testing.T) {
	useFakeNode(t, "current")
	l, e, settings := switchEnv(t)
	const own = "{\n  \"model\": \"x\"\n}\n"
	put(t, settings, own)
	if a := Read(t.Context(), l, e).Agents[0]; a.Protected || a.Reason != "Sentinel is off" {
		t.Errorf("as shipped: %+v", a)
	}
	if done, err := Set(t.Context(), l, e, true); err != nil || len(done) != 1 {
		t.Fatalf("on: %v %v", done, err)
	}
	if s := Read(t.Context(), l, e); !s.Enabled || !s.Agents[0].Protected {
		t.Errorf("on: %+v", s)
	}
	if _, err := Set(t.Context(), l, e, false); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(settings)
	if on, _ := Enabled(l); on || err != nil || string(got) != own {
		t.Errorf("off: %v %q %v", on, got, err)
	}
}

func TestSwitchingOnFailsWhole(t *testing.T) {
	useFakeNode(t, "current")
	l, e, settings := switchEnv(t)
	put(t, settings, "not json")
	if _, err := Set(t.Context(), l, e, true); err == nil {
		t.Fatal("switched on with unreadable settings")
	}
	if on, _ := Enabled(l); on {
		t.Error("the switch is on")
	}
	t.Setenv("PATH", t.TempDir())
	put(t, settings, "{}\n")
	if _, err := Set(t.Context(), l, e, true); !errors.Is(err, ErrNodeMissing) {
		t.Errorf("without Node: %v", err)
	}
	if got, _ := os.ReadFile(settings); string(got) != "{}\n" {
		t.Errorf("settings %q", got)
	}
}

func TestSwitchingOffAlwaysRemovesTheHook(t *testing.T) {
	useFakeNode(t, "current")
	l, e, settings := switchEnv(t)
	on := func() {
		t.Helper()
		if _, err := Set(t.Context(), l, e, true); err != nil {
			t.Fatal(err)
		}
	}
	gone := func() {
		t.Helper()
		got, _ := os.ReadFile(settings)
		if strings.Contains(string(got), "PreToolUse") {
			t.Errorf("the hook is left: %s", got)
		}
	}
	put(t, settings, "{\n}\n")
	on()
	t.Setenv("PATH", t.TempDir()) // no Node
	if _, err := Set(t.Context(), l, e, false); err != nil {
		t.Errorf("without Node: %v", err)
	}
	gone()

	useFakeNode(t, "current")
	on()
	state := filepath.Join(l.Sentinel(), stateFile)
	const newer = `{"format": 99}`
	put(t, state, newer)
	done, err := Set(t.Context(), l, e, false)
	var format *store.FormatError
	if !errors.As(err, &format) || len(done) != 1 {
		t.Errorf("unreadable switch: %v %v", done, err)
	}
	gone()
	if got, _ := os.ReadFile(state); string(got) != newer {
		t.Errorf("the file was overwritten: %s", got)
	}
}

func TestByteOrderMarkIsDropped(t *testing.T) {
	for _, in := range []string{"\ufeff{}", "{}", ""} {
		got, err := io.ReadAll(unmarked(strings.NewReader(in)))
		if want := strings.TrimPrefix(in, "\ufeff"); err != nil || string(got) != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
}
