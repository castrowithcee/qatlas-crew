package cli

import (
	"strings"
	"testing"
)

func TestControlPaneQueriesAndEventWait(t *testing.T) {
	_, ids, _ := startAnswering(t, "default")
	t.Setenv(envPane, ids["pane"])
	t.Setenv(envSession, "default")
	ctl(t, "", 0, "pane", "wait", "--text", "echo ready", "--timeout", "60s")
	ctl(t, "", 0, "pane", "split", "--direction", "right")

	out, _ := ctl(t, "", 0, "pane", "neighbor", "--direction", "right", "--output", "json")
	if !strings.Contains(out, `"pane":"pn_`) {
		t.Errorf("neighbor: %s", out)
	}
	out, _ = ctl(t, "", 0, "pane", "edges", "--output", "json")
	if !strings.Contains(out, `"right":false`) || !strings.Contains(out, `"left":true`) {
		t.Errorf("edges: %s", out)
	}
	ctl(t, "", 0, "pane", "zoom", "--mode", "on")
	ctl(t, "", 0, "pane", "zoom", "--mode", "off")
	ctl(t, "", 2, "pane", "zoom", "--mode", "maybe")
	ctl(t, "", 0, "pane", "processes")
	out, _ = ctl(t, "", 0, "pane", "read", "--colors")
	if !strings.Contains(out, "echo ready") {
		t.Errorf("read: %q", out)
	}

	out, _ = ctl(t, "", 0, "events", "wait", "--event", "pane.created", "--after", "0", "--space", "w1",
		"--output", "json")
	if !strings.Contains(out, `"event": "pane.created"`) {
		t.Errorf("events wait: %s", out)
	}
	ctl(t, "", ExitTimeout, "events", "wait", "--event", "session.notice", "--timeout", "1ms")
	ctl(t, "", 2, "events", "wait")
	ctl(t, "", 1, "events", "wait", "--event", "nothing")
}
