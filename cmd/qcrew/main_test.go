package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	t.Setenv("QCREW_HOME", t.TempDir())
	t.Setenv("QCREW", "") // the tests may run in a pane themselves
	tests := []struct {
		args     []string
		code     int
		out, err string
	}{
		{[]string{"version"}, 0, "qcrew dev (libghostty-vt ", ""},
		{[]string{"help"}, 0, "Usage:", ""},
		{nil, 1, "", "only be opened in a terminal"},
		{[]string{"agent"}, 0, "explain", ""},
		{[]string{"help", "agent", "wait"}, 0, "4 the agent ended", ""},
		{[]string{"session"}, 2, "", "qcrew session attach"},
		{[]string{"server"}, 2, "", "usage: qcrew server NAME"},
		{[]string{"holder"}, 2, "", "usage: qcrew holder NAME"},
		{[]string{"pane"}, 0, "wait", ""},
		{[]string{"stack"}, 0, "split-tab", ""},
		{[]string{"help", "pane", "wait"}, 0, "Exit codes: 0 found", ""},
		{[]string{"help", "update"}, 0, "--check", ""},
		{[]string{"update"}, 1, "", "development build"},
		{[]string{"update", "extra"}, 2, "", "usage"},
		{[]string{"transition", "v0.0.1"}, 0, "", ""},
		{[]string{"status"}, 0, "not_running", ""},
		{[]string{"skill"}, 0, "name: qcrew", ""},
		{[]string{"config", "check"}, 0, "config: ok", ""},
		{[]string{"--default-config"}, 0, "format: 1", ""},
		{[]string{"session", "list", "--output", "json"}, 0, "[]", ""},
		{[]string{"completion", "bash"}, 0, "__start_qcrew", ""},
		{[]string{"help", "completion"}, 0, "elvish", ""},
		{[]string{"__complete", "server", ""}, 0, ":", ""},
		{[]string{"help", "machine"}, 0, "qcrew machine add", ""},
		{[]string{"machine", "list"}, 0, "No saved machines.", ""},
		{[]string{"--remote"}, 2, "", "missing value"},
		{[]string{"remote-bridge"}, 2, "", "run by qcrew on another machine"},
		{[]string{"nope"}, 2, "", "unknown command"},
	}
	for _, tt := range tests {
		var out, errb bytes.Buffer
		if code := run(tt.args, &out, &errb); code != tt.code {
			t.Errorf("run(%v) code = %d, want %d", tt.args, code, tt.code)
		}
		if !strings.Contains(out.String(), tt.out) || !strings.Contains(errb.String(), tt.err) {
			t.Errorf("run(%v) out=%q err=%q", tt.args, out.String(), errb.String())
		}
	}
}

func TestUsageCommandsAreCompleted(t *testing.T) {
	t.Setenv("QCREW_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"__complete", ""}, &out, &errb); code != 0 {
		t.Fatal(code, errb.String())
	}
	for _, line := range strings.Split(usage, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "qcrew" || !strings.HasPrefix(line, "  qcrew ") {
			continue
		}
		name := fields[1]
		if strings.HasPrefix(name, "--") || name == "open" {
			continue // a flag of the root, or the words of the line without a command
		}
		if !strings.Contains(out.String(), "\n"+name+"\t") && !strings.HasPrefix(out.String(), name+"\t") {
			t.Errorf("%q is not completed: %s", name, out.String())
		}
	}
}
