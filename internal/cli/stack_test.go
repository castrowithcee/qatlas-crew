package cli

import (
	"encoding/json"
	"path/filepath"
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

// realDir is a new folder by the name the system gives it, which is another one on macOS.
func realDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestTabsWithoutATerminal(t *testing.T) {
	l := newHome(t)
	t.Setenv(envSession, "")
	t.Setenv(envPane, "")
	startSession(t, l, "default")
	dir := realDir(t)
	ctl(t, "", 0, "space", "create", "--name", "one", "--dir", dir)
	rows := func(args ...string) (rows []map[string]any) {
		t.Helper()
		out, _ := ctl(t, "", 0, append(args, "--output", "json")...)
		if err := json.Unmarshal([]byte(out), &rows); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return rows
	}
	ctl(t, "", 0, "tab", "open", "w1", "files")
	if out, _ := ctl(t, "", 0, "tab", "open", "files", "--output", "json"); !strings.Contains(out, `"already_open":true`) {
		t.Errorf("opened again: %s", out)
	}
	tabs := rows("tab", "list")
	if len(tabs) != 2 || tabs[1]["kind"] != "files" || tabs[1]["dir"] != dir || tabs[1]["name"] != "files" || tabs[1]["panes"] != 0.0 {
		t.Errorf("tabs %v", tabs)
	}
	if panes, spaces := rows("pane", "list"), rows("space", "list"); len(panes) != 1 || spaces[0]["panes"] != 1.0 {
		t.Errorf("panes %v, spaces %v", panes, spaces)
	}
	for _, name := range []string{"w1:p2", "w1:t2", tabs[1]["id"].(string)} {
		for _, args := range [][]string{{"pane", "send", name, "x"}, {"pane", "get", name}, {"pane", "close", name}} {
			if _, msg := ctl(t, "", 1, args...); !strings.Contains(msg, "shows files and has no terminal") {
				t.Errorf("%v: %s", args, msg)
			}
		}
	}
	if _, msg := ctl(t, "", 1, "tab", "open", "w1", "terminal"); !strings.Contains(msg, "overview, files, git") {
		t.Errorf("another kind: %s", msg)
	}
	ctl(t, "", 0, "tab", "close", "w1:t2")
	qcrew(t, 0, "stop")
}

func TestMirrorFromTheCommandLine(t *testing.T) {
	l := newHome(t)
	t.Setenv(envSession, "")
	t.Setenv(envPane, "")
	startSession(t, l, "default")
	ctl(t, "", 0, "space", "create", "--name", "here", "--dir", realDir(t))
	ctl(t, "", 0, "space", "create", "--name", "agents", "--dir", realDir(t))
	ctl(t, "", 0, "tab", "open", "w1", "mirror", "--of", "w2:p1", "--side", "right")
	out, _ := ctl(t, "", 0, "tab", "list", "--output", "json")
	var tabs []map[string]any
	if err := json.Unmarshal([]byte(out), &tabs); err != nil {
		t.Fatal(err)
	}
	out, _ = ctl(t, "", 0, "pane", "get", "w2:p1", "--output", "json")
	if len(tabs) != 3 || tabs[1]["kind"] != "mirror" || tabs[1]["name"] != "agents" || tabs[1]["panes"] != 0.0 ||
		!strings.Contains(out, `"id":"`+tabs[1]["of"].(string)+`"`) {
		t.Errorf("tabs %v, pane %s", tabs, out)
	}
	if _, msg := ctl(t, "", 1, "pane", "close", "w1:p2"); !strings.Contains(msg, "of another space and has no terminal of its own") {
		t.Errorf("closing its pane: %s", msg)
	}
	if _, msg := ctl(t, "", 1, "tab", "open", "w2", "mirror", "--of", "w2:p1"); !strings.Contains(msg, "in this space already") {
		t.Errorf("its own space: %s", msg)
	}
	ctl(t, "", 0, "tab", "close", "w1:t2")
	ctl(t, "", 0, "pane", "get", "w2:p1")
	qcrew(t, 0, "stop")
}

func TestFileInATab(t *testing.T) {
	l := newHome(t)
	t.Setenv(envSession, "")
	t.Setenv(envPane, "")
	startSession(t, l, "default")
	dir := realDir(t)
	ctl(t, "", 0, "space", "create", "--name", "one", "--dir", dir)
	ctl(t, "", 0, "tab", "open", "w1", "file", "--path", "cmd/main.go")
	out, _ := ctl(t, "", 0, "tab", "list", "--output", "json")
	var tabs []map[string]any
	if err := json.Unmarshal([]byte(out), &tabs); err != nil {
		t.Fatal(err)
	}
	if len(tabs) != 2 || tabs[1]["name"] != "main.go" || tabs[1]["path"] != "cmd/main.go" || tabs[1]["dir"] != dir {
		t.Errorf("tabs %v", tabs)
	}
	qcrew(t, 0, "stop")
}
