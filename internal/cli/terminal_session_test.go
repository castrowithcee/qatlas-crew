package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// frames returns the output of a terminal session, its escape sequences in one
// string, and the reason it closed.
func frames(t *testing.T, out string) (screen, reason string) {
	t.Helper()
	for line := range strings.Lines(out) {
		var v struct {
			terminalFrame
			Reason string `json:"reason"`
		}
		if err := json.Unmarshal([]byte(line), &v); err != nil {
			t.Fatalf("%v: %s", err, line)
		}
		switch v.Type {
		case "terminal.frame":
			if v.Encoding != "ansi" || v.Width < 1 || v.Height < 1 || v.Seq < 1 {
				t.Errorf("frame: %s", line)
			}
			screen += string(v.Bytes)
		case "terminal.closed":
			reason = v.Reason
		}
	}
	return screen, reason
}

func TestTerminalSessionControl(t *testing.T) {
	_, ids, _ := startAnswering(t, "default")
	t.Setenv(envSession, "default")
	ctl(t, "", 0, "pane", "wait", ids["pane"], "--text", "echo ready", "--timeout", "60s")

	in := `{"type":"terminal.input","text":"one\r"}
nonsense
{"type":"terminal.resize","cols":70,"rows":12}
{"type":"terminal.release"}
`
	out, errs := ctl(t, in, 0, "terminal", "session", "control", "w1:p1", "--cols", "60", "--rows", "10")
	if _, reason := frames(t, out); reason != "detached" || !strings.Contains(errs, "input ignored") {
		t.Errorf("control: %q, stderr %q", out, errs)
	}
	ctl(t, "", 0, "pane", "wait", "w1:p1", "--text", "got: one", "--timeout", "60s")
	// The end of stdin releases the pane as well.
	out, _ = ctl(t, "", 0, "terminal", "session", "control", "w1:p1")
	if _, reason := frames(t, out); reason != "detached" {
		t.Errorf("end of stdin: %q", out)
	}
	ctl(t, "", 1, "terminal", "session", "control", "w1:p1", "--cols", "0")
	ctl(t, "", 1, "terminal", "session", "observe", "nope")
	ctl(t, "", 2, "terminal", "session", "observe")
	out, _ = ctl(t, "", 0, "terminal", "title", "set", "deploy", "--output", "json")
	if !strings.Contains(out, `"reason":"no_client"`) {
		t.Errorf("title: %s", out)
	}
	ctl(t, "", 0, "terminal", "title", "clear")
	ctl(t, "", 2, "terminal", "title", "set")
}
