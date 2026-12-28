package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSentinelCommands(t *testing.T) {
	l := newHome(t)
	for _, v := range []string{envSession, envPane} {
		t.Setenv(v, "")
	}
	agents := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", agents)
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
	if !strings.Contains(out, "protected") || strings.Contains(out, "not protected") {
		t.Errorf("status %s", out)
	}
	ctl(t, "", 0, "sentinel", "off", "--yes")
	if _, err := os.Stat(settings); err == nil {
		t.Error("the settings file is still there")
	}
}
