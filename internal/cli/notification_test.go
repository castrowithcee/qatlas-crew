package cli

import (
	"strings"
	"testing"
)

func TestNotificationCommand(t *testing.T) {
	l := newHome(t)
	for _, v := range []string{envSession, envPane} {
		t.Setenv(v, "")
	}
	startSession(t, l, "default")
	t.Cleanup(func() { qcrew(t, 0, "stop", "default") })

	out, _ := ctl(t, "", 0, "notification", "show", "Build failed", "--body", "api", "--position", "top-left",
		"--sound", "request", "--output", "json")
	if !strings.Contains(out, "no_foreground_client") || !strings.Contains(out, "false") {
		t.Errorf("without a client: %s", out)
	}
	ctl(t, "", 1, "notification", "show", "\t")
	ctl(t, "", 2, "notification", "show")
	ctl(t, "", 2, "notification", "show", "a", "--sound", "loud")
}
