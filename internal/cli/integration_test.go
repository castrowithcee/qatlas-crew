package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIntegrationCommands(t *testing.T) {
	l := newHome(t)
	for _, v := range []string{envSession, envPane} {
		t.Setenv(v, "")
	}
	agents := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", agents)
	t.Setenv("CODEX_HOME", filepath.Join(agents, "codex"))
	startSession(t, l, "default")
	t.Cleanup(func() { qcrew(t, 0, "stop", "default") })

	// Nothing may be changed unless the server works in the temporary folder.
	out, _ := ctl(t, "", 0, "integration", "list", "--output", "json")
	if !strings.Contains(out, jsonText(t, agents)) || !strings.Contains(out, `"not found"`) {
		t.Fatalf("list %s", out)
	}
	settings := filepath.Join(agents, "settings.json")
	changed := func() bool {
		_, err := os.Stat(settings)
		return err == nil
	}

	var stdout, stderr strings.Builder
	code := RunControl([]string{"--agent", "integration", "install", "claude"}, strings.NewReader(""), &stdout, &stderr)
	if code == 0 || changed() || !strings.Contains(stderr.String(), settings) || !strings.Contains(stderr.String(), "--yes") {
		t.Errorf("without --yes: exit %d, %q", code, stderr.String())
	}

	out, _ = ctl(t, "", 0, "integration", "install", "claude", "--yes", "--output", "json")
	if !changed() || !strings.Contains(out, jsonText(t, settings)) {
		t.Errorf("install printed %s", out)
	}
	out, _ = ctl(t, "", 0, "integration", "list", "--output", "json")
	if !strings.Contains(out, `"installed"`) {
		t.Errorf("list %s", out)
	}
	out, _ = ctl(t, "", 0, "integration", "list")
	if !strings.Contains(out, "found, connected") || strings.Contains(out, "installed") {
		t.Errorf("list for people %s", out)
	}
	ctl(t, "", 0, "integration", "remove", "claude", "--yes")
	if changed() {
		t.Error("the settings file is still there")
	}
	ctl(t, "", 1, "integration", "install", "nobody", "--yes")
}

// jsonText is s as it stands within a JSON string.
func jsonText(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Trim(string(b), `"`)
}
