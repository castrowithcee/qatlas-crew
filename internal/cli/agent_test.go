// Test cases follow herdr (tests/cli/agent_wait.rs, tests/cli/agents.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestAgentCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the console has to be set up to pass the report on")
	}
	l := newHome(t)
	for _, v := range []string{envSession, envPane} {
		t.Setenv(v, "")
	}
	tr := track(t)
	startSession(t, l, "default")
	t.Cleanup(func() {
		qcrew(t, 0, "stop", "default")
		tr.waitLive(t, 0)
	})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctl(t, "", 0, "space", "create", "--", exe, "test-answer", tr.addr)
	tr.waitLive(t, 1)
	ctl(t, "", 1, "agent", "get", "claude")
	ctl(t, "", 0, "pane", "rename", "w1:p1", "bad\u202ename")
	ctl(t, "", 0, "pane", "send", "w1:p1", "working", "--enter")
	testutil.WaitFor(t, deadline, "the agent", func() bool {
		out, _ := ctl(t, "", 0, "agent", "list", "--output", "json")
		return strings.Contains(out, `"working"`)
	})
	table, _ := ctl(t, "", 0, "agent", "list")
	if strings.ContainsRune(table, '\u202e') || !strings.Contains(table, `bad\u202ename`) {
		t.Errorf("list: %q", table)
	}
	if out, _ := ctl(t, "", 0, "agent", "get", "claude", "--output", "json"); !strings.Contains(out, `"agent":"claude"`) {
		t.Errorf("get: %s", out)
	}
	ctl(t, "", ExitTimeout, "agent", "wait", "claude", "--until", "blocked", "--timeout", "1")
	ctl(t, "", 2, "agent", "wait", "claude", "--until", "ready")
	ctl(t, "", 2, "agent", "wait", "claude", "--timeout", "0")
	ctl(t, "", 2, "agent", "wait")
	ctl(t, "", 2, "agent", "read", "claude", "--source", "all")
	ctl(t, "", 2, "agent", "send-keys", "claude", "nope")

	for _, key := range []string{"b", "l", "o", "c", "k", "e", "d", "enter"} {
		ctl(t, "", 0, "agent", "send-keys", "claude", key)
	}
	out, _ := ctl(t, "", 0, "agent", "wait", "claude", "--until", "blocked", "--timeout", "60s", "--output", "json")
	if !strings.Contains(out, `"status":"blocked"`) {
		t.Errorf("wait: %s", out)
	}
	if out, _ = ctl(t, "", 0, "agent", "read", "claude"); !strings.Contains(out, "got: blocked") {
		t.Errorf("read: %q", out)
	}
	checkDetection(t)
	ctl(t, "", 0, "pane", "send", "w1:p1", "clear", "--enter")
	// The agent ends while the command waits, or has ended before it looks.
	var sink strings.Builder
	code := RunControl([]string{"agent", "wait", "claude", "--until", "working"}, strings.NewReader(""), &sink, &sink)
	if code != ExitPaneEnded && code != 1 {
		t.Errorf("wait on an ended agent = %d: %s", code, sink.String())
	}
}

// checkDetection looks at what the rules see of the running agent.
func checkDetection(t *testing.T) {
	t.Helper()
	if out, _ := ctl(t, "", 0, "agent", "read", "claude", "--source", "detection"); !strings.Contains(out, "got: blocked") {
		t.Errorf("detection: %q", out)
	}
	// The agent reports itself, so its screen does not decide.
	out, _ := ctl(t, "", 0, "agent", "explain", "--target", "claude", "--json")
	if !strings.Contains(out, `"screen_detection_skip_reason": "self_report"`) || !strings.Contains(out, `"state": "blocked"`) {
		t.Errorf("explain: %s", out)
	}
	ctl(t, "", 1, "agent", "explain", "--target", "missing")
}

func TestMilliseconds(t *testing.T) {
	for in, want := range map[string]int64{"100": 100, "2s": 2000, "1ms": 1} {
		if got, err := milliseconds(in); err != nil || got != want {
			t.Errorf("milliseconds(%q) = %d, %v", in, got, err)
		}
	}
	for _, in := range []string{"0", "-1", "10us", "soon", ""} {
		if _, err := milliseconds(in); err == nil {
			t.Errorf("milliseconds(%q) is accepted", in)
		}
	}
}

// explain runs "agent explain" without a server, with rules of its own in dir.
func explain(t *testing.T, stdin string, code int, args ...string) (string, string) {
	t.Helper()
	return ctl(t, stdin, code, append([]string{"agent", "explain"}, args...)...)
}

func TestExplain(t *testing.T) {
	t.Setenv("QCREW_HOME", t.TempDir())
	screen := "⏵⏵ edits · esc to interrupt · x\n"
	out, errOut := explain(t, screen, 0, "claude-code")
	for _, want := range []string{"agent:  claude", "state:  working", "rules:  bundled (version ",
		"rule:   live_turn_working (priority 970, region bottom_non_empty_lines(12))"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if errOut != "" || strings.Contains(out, "  yes ") {
		t.Errorf("stderr %q, output:\n%s", errOut, out)
	}
	out, _ = explain(t, screen, 0, "-all", "claude")
	if !strings.Contains(out, "  yes live_turn_working") || !strings.Contains(out, "  no  osc_title_working") {
		t.Errorf("output:\n%s", out)
	}
	file := filepath.Join(t.TempDir(), "screen.txt")
	if err := os.WriteFile(file, []byte("nothing here"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _ = explain(t, "", 0, "-file="+file, "codex")
	if !strings.Contains(out, "state:  idle") || !strings.Contains(out, "rule:   none (default_known_agent_idle_fallback)") {
		t.Errorf("output:\n%s", out)
	}
	if out, _ = explain(t, "", 0, "--title", "⠋ work", "claude"); !strings.Contains(out, "osc_title_working") {
		t.Errorf("output:\n%s", out)
	}
	for _, args := range [][]string{nil, {"a", "b"}, {"--bogus", "claude"}} {
		explain(t, "", 2, args...)
	}
	if _, errOut = explain(t, "", 1, "bash"); !strings.Contains(errOut, `unknown agent "bash", known: agy, amp`) {
		t.Errorf("stderr %q", errOut)
	}
	explain(t, "", 1, "--file", filepath.Join(t.TempDir(), "missing"), "claude")
}

func TestExplainShowsOverrideAndWarning(t *testing.T) {
	t.Setenv("QCREW_HOME", t.TempDir())
	dir, _ := ruleDirs()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"codex.toml":  "id = \"codex\"\n[[rules]]\nid = \"mine\"\nstate = \"blocked\"\ncontains = [\"stop\"]\n",
		"claude.toml": "id = ",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, _ := explain(t, "stop", 0, "codex")
	if !strings.Contains(out, filepath.Join(dir, "codex.toml")) || !strings.Contains(out, "rule:   mine") {
		t.Errorf("output:\n%s", out)
	}
	out, _ = explain(t, "", 0, "claude")
	if !strings.Contains(out, "warning: ignored override ") || !strings.Contains(out, "rules:  bundled") {
		t.Errorf("output:\n%s", out)
	}
}

func TestExplainForms(t *testing.T) {
	t.Setenv("QCREW_HOME", t.TempDir())
	file := filepath.Join(t.TempDir(), "screen.txt")
	if err := os.WriteFile(file, []byte("⏵⏵ edits · esc to interrupt · x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	form := []string{"--file", file, "--agent", "claude"}
	for _, flags := range [][]string{{"--json"}, {"--format", "json"}, {"--output", "json"}} {
		out, _ := explain(t, "", 0, append(flags, form...)...)
		var res struct {
			Agent, State string
			Matched      struct{ ID string }      `json:"matched_rule"`
			Rules        []struct{ Matched bool } `json:"evaluated_rules"`
		}
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatalf("%v: %v: %s", flags, err, out)
		}
		if res.Agent != "claude" || res.State != "working" || res.Matched.ID != "live_turn_working" || len(res.Rules) == 0 {
			t.Errorf("%v: %s", flags, out)
		}
	}
	out, _ := explain(t, "", 0, append([]string{"-v"}, form...)...)
	for _, want := range []string{"visible: idle=", "evaluated_rules:", "matchers: contains=", "region: bytes="} {
		if !strings.Contains(out, want) {
			t.Errorf("verbose lacks %q:\n%s", want, out)
		}
	}
	for _, args := range [][]string{
		{"--agent", "claude", "codex"}, {"--target", "x", "claude"},
		{"--target", "x", "--file", file}, {"--target", "x", "--title", "t"}, {"--format", "yaml", "claude"},
	} {
		explain(t, "", 2, args...)
	}
}
