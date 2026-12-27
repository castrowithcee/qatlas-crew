package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStackCommands(t *testing.T) {
	l := newHome(t)
	t.Setenv(envSession, "")
	t.Setenv(envPane, "")
	startSession(t, l, "default")
	ctl(t, "", 0, "space", "create", "--name", "one")
	ctl(t, "", 0, "space", "create", "--name", "two")
	ctl(t, "", 0, "stack", "split", "w1:s1", "--direction", "right", "--name", "right")
	ctl(t, "", 0, "tab", "create", "--stack", "w1:s2")
	ctl(t, "", 0, "stack", "resize", "w1:s1", "--side", "right", "--ratio", "0.7")
	ctl(t, "", 0, "stack", "move-tab", "w1:t3", "1", "--stack", "w1:s1")
	ctl(t, "", 0, "stack", "split-tab", "w1:t1", "--stack", "w1:s1", "--direction", "down")
	ctl(t, "", 0, "stack", "even", "w1:s1")
	ctl(t, "", 0, "stack", "swap", "w1:s1", "--with", "w1:s2")
	ctl(t, "", 0, "stack", "zoom", "w1", "--mode", "on")
	ctl(t, "", 0, "stack", "zoom", "w1")

	out, _ := ctl(t, "", 0, "stack", "list", "w1", "--output", "json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 3 {
		t.Fatalf("%v: %s", err, out)
	}
	for _, args := range [][]string{
		{"tab", "create", "w2", "--stack", "w1:s1"},
		{"stack", "split", "w1:t1", "--direction", "up"},
		{"stack", "focus-last"}, // there is no view
		{"stack", "resize", "w1:s1", "--side", "up", "--ratio", "0.5"},
	} {
		if _, msg := ctl(t, "", 1, args...); strings.TrimSpace(msg) == "" {
			t.Errorf("%v: no reason", args)
		}
	}
	qcrew(t, 0, "stop")
}
