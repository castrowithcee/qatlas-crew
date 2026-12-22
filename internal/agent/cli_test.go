package agent

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, stdin, dir string, args ...string) (code int, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	code = RunCLI(args, strings.NewReader(stdin), &o, &e, dir, "")
	return code, o.String(), e.String()
}

func TestExplainShowsTheRuleThatMatched(t *testing.T) {
	code, out, errOut := runCLI(t, "⏵⏵ edits · esc to interrupt · x\n", t.TempDir(), "explain", "claude-code")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"agent:  claude", "state:  working", "rules:  bundled (version ", "rule:   live_turn_working (priority 970, region bottom_non_empty_lines(12))"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "  yes ") {
		t.Error("rule list shown without -all")
	}
}

func TestExplainAllListsEveryRule(t *testing.T) {
	_, out, _ := runCLI(t, "⏵⏵ edits · esc to interrupt · x\n", "", "explain", "-all", "claude")
	if !strings.Contains(out, "  yes live_turn_working") || !strings.Contains(out, "  no  osc_title_working") {
		t.Errorf("output:\n%s", out)
	}
}

func TestExplainFallbackFileAndTitle(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "screen.txt")
	if err := os.WriteFile(file, []byte("nothing here"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, _ := runCLI(t, "", dir, "explain", "-file", file, "codex")
	if !strings.Contains(out, "state:  idle") || !strings.Contains(out, "rule:   none (default_known_agent_idle_fallback)") {
		t.Errorf("output:\n%s", out)
	}
	_, out, _ = runCLI(t, "", dir, "explain", "-title", "⠋ work", "claude")
	if !strings.Contains(out, "state:  working") || !strings.Contains(out, "osc_title_working") {
		t.Errorf("output:\n%s", out)
	}
}

func TestExplainShowsOverrideAndWarning(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "codex.toml"), []byte("id = \"codex\"\n[[rules]]\nid = \"mine\"\nstate = \"blocked\"\ncontains = [\"stop\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "claude.toml"), []byte("id = "), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, _ := runCLI(t, "stop", dir, "explain", "codex")
	if !strings.Contains(out, filepath.Join(dir, "codex.toml")) || !strings.Contains(out, "rule:   mine") {
		t.Errorf("output:\n%s", out)
	}
	_, out, _ = runCLI(t, "", dir, "explain", "claude")
	if !strings.Contains(out, "warning: ignored override ") || !strings.Contains(out, "rules:  bundled") {
		t.Errorf("output:\n%s", out)
	}
}

func TestExplainErrors(t *testing.T) {
	for _, args := range [][]string{nil, {"other"}, {"explain"}, {"explain", "a", "b"}, {"explain", "-bogus", "claude"}} {
		if code, _, _ := runCLI(t, "", "", args...); code != 2 {
			t.Errorf("%v: code %d", args, code)
		}
	}
	code, _, errOut := runCLI(t, "", "", "explain", "bash")
	if code != 1 || !strings.Contains(errOut, `unknown agent "bash", known: agy, amp`) {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
	if code, _, _ := runCLI(t, "", "", "explain", "-file", filepath.Join(t.TempDir(), "missing"), "claude"); code != 1 {
		t.Errorf("missing file: code %d", code)
	}
}
