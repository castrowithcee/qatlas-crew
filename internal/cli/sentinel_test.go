package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// makeAgentFolders puts the settings folders of the other agents into the temporary home, whichever of them this
// machine has.
func makeAgentFolders(t *testing.T) {
	t.Helper()
	for _, dir := range []string{".codex", ".qwen", ".factory", ".kimi-code"} {
		if err := os.MkdirAll(filepath.Join(os.Getenv("HOME"), dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

// wantClaudeProtected reads the rows of the status: Codex is never protected before it trusts the hook.
func wantClaudeProtected(t *testing.T, out string) {
	t.Helper()
	for line := range strings.Lines(out) {
		if strings.HasPrefix(line, "claude") && strings.Contains(line, "not protected") {
			t.Errorf("status %s", out)
		}
	}
	if !strings.Contains(out, "claude") || !strings.Contains(out, "does not trust the hook") {
		t.Errorf("status %s", out)
	}
}

func TestSentinelCommands(t *testing.T) {
	l := newHome(t)
	for _, v := range []string{envSession, envPane} {
		t.Setenv(v, "")
	}
	agents := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", agents)
	makeAgentFolders(t)
	startSession(t, l, "default")
	t.Cleanup(func() { qcrew(t, 0, "stop", "default") })

	// Nothing may be changed unless the server works in the temporary folder.
	out, _ := ctl(t, "", 0, "sentinel", "status", "--output", "json")
	if !strings.Contains(out, `"claude"`) || !strings.Contains(out, "Sentinel is off") {
		t.Fatalf("status %s", out)
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip(err)
	}
	settings := filepath.Join(agents, "settings.json")
	var stdout, stderr strings.Builder
	code := RunControl([]string{"--agent", "sentinel", "on"}, strings.NewReader(""), &stdout, &stderr)
	if _, err := os.Stat(settings); code == 0 || err == nil || !strings.Contains(stderr.String(), settings) {
		t.Fatalf("without --yes: exit %d, %q", code, stderr.String())
	}
	out, _ = ctl(t, "", 0, "sentinel", "on", "--yes", "--output", "json")
	if !strings.Contains(out, jsonText(t, settings)) {
		t.Errorf("on printed %s", out)
	}
	out, _ = ctl(t, "", 0, "sentinel", "status")
	wantClaudeProtected(t, out)
	ctl(t, "", 0, "sentinel", "off", "--yes")
	if _, err := os.Stat(settings); err == nil {
		t.Error("the settings file is still there")
	}
}

// Without a yes the command only tells what it would download, so this test needs no network.
func TestSentinelDownloadAsksFirst(t *testing.T) {
	l := newHome(t)
	for _, v := range []string{envSession, envPane} {
		t.Setenv(v, "")
	}
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir()) // no Node
	startSession(t, l, "default")
	t.Cleanup(func() { qcrew(t, 0, "stop", "default") })

	var stdout, stderr strings.Builder
	code := RunControl([]string{"--agent", "sentinel", "download"}, strings.NewReader(""), &stdout, &stderr)
	for _, want := range []string{"Node.js 26", " MB", "nodejs.org", "tools"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("does not name %q: %q", want, stderr.String())
		}
	}
	if _, err := os.Stat(l.Tools()); code == 0 || !os.IsNotExist(err) {
		t.Errorf("without --yes: exit %d, %v", code, err)
	}
}
