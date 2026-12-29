package cli

import (
	"strings"
	"testing"
)

func TestAgentInstallAsksFirst(t *testing.T) {
	l := newHome(t)
	for _, v := range []string{envSession, envPane} {
		t.Setenv(v, "")
	}
	t.Setenv("PATH", t.TempDir()) // no agent, and nothing could install one
	startSession(t, l, "default")
	t.Cleanup(func() { qcrew(t, 0, "stop", "default") })

	var stdout, stderr strings.Builder
	code := RunControl([]string{"--agent", "agent", "install", "claude"}, strings.NewReader(""), &stdout, &stderr)
	for _, want := range []string{"Claude Code on ", "Source: https://", "claude"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("does not name %q: %q", want, stderr.String())
		}
	}
	if code == 0 || strings.Contains(stderr.String(), "runs in tab") {
		t.Errorf("without --yes: exit %d, %q", code, stderr.String())
	}
}
