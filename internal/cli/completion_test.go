package cli

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/sentinel"
	"github.com/castrowithcee/qatlas-crew/internal/session"
)

// complete returns what "qcrew __complete args" offers, values and lines.
func complete(t *testing.T, args ...string) (values, lines []string) {
	t.Helper()
	out, _ := ctl(t, "", 0, append([]string{cobra.ShellCompRequestCmd}, args...)...)
	lines = strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	lines = lines[:len(lines)-1] // the directive
	for _, line := range lines {
		v, _, _ := strings.Cut(line, "\t")
		values = append(values, v)
	}
	return values, lines
}

func wantValues(t *testing.T, args []string, want ...string) {
	t.Helper()
	got, _ := complete(t, args...)
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("%q offers %q, without %q", args, got, w)
		}
	}
}

// emptyHome is a data directory that nothing may appear in.
func emptyHome(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("QCREW_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv(envSession, "")
	t.Cleanup(func() {
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Errorf("the home is not empty: %v %v", entries, err)
		}
	})
}

func TestEveryCommandIsCompleted(t *testing.T) {
	emptyHome(t)
	c := &control{stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	root, err := c.tree()
	if err != nil {
		t.Fatal(err)
	}
	var walk func(cmd *cobra.Command, path []string)
	walk = func(cmd *cobra.Command, path []string) {
		got, _ := complete(t, append(slices.Clone(path), "")...)
		for _, sub := range cmd.Commands() {
			if sub.Hidden {
				continue
			}
			if !slices.Contains(got, sub.Name()) {
				t.Errorf("%q does not offer %q", path, sub.Name())
			}
			walk(sub, append(slices.Clone(path), sub.Name()))
		}
	}
	walk(root, nil)
	for _, m := range api.Methods {
		if m.Command == nil {
			continue
		}
		words := strings.Fields(m.Command.Path)
		wantValues(t, append(words[:len(words)-1:len(words)-1], ""), words[len(words)-1])
	}
	top, _ := complete(t, "")
	for _, internal := range []string{session.ServerCommand, session.HolderCommand, WatchdogCommand, sentinel.HookCommand, "transition"} {
		if slices.Contains(top, internal) {
			t.Errorf("%q is offered", internal)
		}
	}
}

func TestCompletionOfFixedValuesWithoutServer(t *testing.T) {
	emptyHome(t)
	wantValues(t, []string{"pane", "split", "--direction", ""}, "left", "right", "up", "down")
	wantValues(t, []string{"pane", "focus", "--direction", ""}, "left")
	wantValues(t, []string{"agent", "wait", "claude", "--until", ""}, "idle", "done")
	wantValues(t, []string{"pane", "read", "--source", ""}, "screen", "history")
	wantValues(t, []string{"pane", "split", "--"}, "--direction") // required ones first
	wantValues(t, []string{"pane", "zoom", "--"}, "--session")
	wantValues(t, []string{"session", "list", "--output", ""}, "json")
	wantValues(t, []string{"--"}, "--default-config", "--version")
	wantValues(t, []string{"help", "pane", ""}, "split")
	wantValues(t, []string{"integration", "install", ""}, "claude", "codex")
	wantValues(t, []string{"update", "--"}, "--check", "--yes")
	wantValues(t, []string{"--remote", "host", "--"}, "--session", "--remote-keybindings")
	wantValues(t, []string{"--remote", "host", "--remote-keybindings", ""}, "local", "server")
	wantValues(t, []string{"machine", "add", "host", "--"}, "--name", "--session")
	for _, args := range [][]string{{"pane", "focus", ""}, {"agent", "get", ""}, {"session", "attach", ""}, {"machine", "remove", ""}} {
		if got, _ := complete(t, args...); len(got) != 0 {
			t.Errorf("%q without a server offers %q", args, got)
		}
	}
	for _, args := range [][]string{{"session", "attach", "--"}, {"machine", "list", "--"}, {"--"}} {
		if got, _ := complete(t, args...); slices.Contains(got, "--session") || slices.Contains(got, "--agent") {
			t.Errorf("%q offers flags that fail there: %q", args, got)
		}
	}
	wantValues(t, []string{"tab", "create", "--"}, "--name")
	paths, _ := ctl(t, "", 0, cobra.ShellCompRequestCmd, "space", "create", "--dir", "")
	program, _ := ctl(t, "", 0, cobra.ShellCompRequestCmd, "pane", "split", "--", "")
	if paths != ":0\n" || program != ":0\n" {
		t.Errorf("the shell does not complete paths: %q %q", paths, program)
	}
}

// Adapted from herdr's test
// completion_command_prints_zsh_script_without_session_startup
// (tests/cli/surface.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.
func TestCompletionPrintsZshScriptWithoutSessionStartup(t *testing.T) {
	emptyHome(t)
	out, _ := ctl(t, "", 0, "completion", "zsh")
	if !strings.Contains(out, "#compdef qcrew") {
		t.Errorf("no zsh script: %s", out)
	}
	for _, unwanted := range []string{"--cwd=[]", "--direction=[]", "transition"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("the script has %q", unwanted)
		}
	}
}

func TestCompletionScripts(t *testing.T) {
	emptyHome(t)
	for shell, mark := range map[string]string{
		"bash": "__start_qcrew", "zsh": "#compdef qcrew", "fish": "complete -c qcrew",
		"powershell": "Register-ArgumentCompleter", "elvish": "edit:completion:arg-completer[qcrew]",
	} {
		if out, _ := ctl(t, "", 0, "completion", shell); !strings.Contains(out, mark) {
			t.Errorf("%s: %q lacks %q", shell, out, mark)
		}
	}
	if strings.Contains(elvishScript, "eval") {
		t.Error("the elvish script evaluates")
	}
}

func TestSuggestionsAreHarmless(t *testing.T) {
	var s suggestions
	for _, v := range []string{"", "-x", "a b", "$(x)", "`x`", "a;b", `a"b`, "a'b", "a\tb"} {
		s.add(v, "d")
	}
	s.add("w1:p1", "a\tb\nc\x1b[31m\u202ed\u2028e")
	s.add("w1:p1", "again")
	if want := []string{"w1:p1\ta b c [31m d e"}; !slices.Equal(s.list, want) {
		t.Errorf("got %q, want %q", s.list, want)
	}
}

func TestCommandsOutsideTakeNoFlagsInFront(t *testing.T) {
	emptyHome(t)
	for _, args := range [][]string{{"session", "stop"}, {"machine", "list"}, {"version"}, {"update", "--check"}} {
		if _, said := ctl(t, "", 2, append([]string{"--machine", "build"}, args...)...); said == "" {
			t.Errorf("%q does not say why", args)
		}
	}
}

func TestCompletionOfMachines(t *testing.T) {
	l := newHome(t)
	t.Setenv(envSession, "")
	build, err := remote.Add(l, "build", "dev@example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := remote.Add(l, hostile[0], "dev@example.org", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"status", "reconnect", "rename", "remove", "enable", "disable"} {
		got, _ := complete(t, "machine", name, "")
		if want := []string{"build", build.ID, other.ID}; !slices.Equal(got, want) {
			t.Errorf("machine %s offers %q, want %q", name, got, want)
		}
	}
	wantValues(t, []string{"--machine", ""}, "build")
	wantValues(t, []string{"pane", "list", "--machine", ""}, "build")
	wantValues(t, []string{"--machine", "build", "--"}, "--session")
	if got, _ := complete(t, "status", "--"); slices.Contains(got, "--machine") {
		t.Errorf("status offers --machine: %q", got)
	}
	if got, _ := complete(t, "pane", "focus", "--machine", "build", ""); len(got) != 0 {
		t.Errorf("panes of another machine: %q", got)
	}
	if got, _ := complete(t, "machine", "add", ""); len(got) != 0 {
		t.Errorf("add offers %q", got)
	}
	for name := range machineCommands {
		if machineShorts[name] == "" {
			t.Errorf("%s has no description", name)
		}
	}
}

// hostile are names that a shell must not run.
var hostile = []string{"$(touch pwned1)", "`touch pwned2`", "; touch pwned3", `"; touch pwned4; "`, "'; touch pwned5; '"}

func TestCompletionFromRunningSession(t *testing.T) {
	l := newHome(t)
	t.Setenv(envSession, "")
	t.Setenv(envPane, "")
	startSession(t, l, "work")
	t.Cleanup(func() { qcrew(t, 0, "stop", "work") })
	wantValues(t, []string{"session", "attach", ""}, "work")
	wantValues(t, []string{"--session", ""}, "work")
	if got, _ := complete(t, "pane", "focus", ""); len(got) != 0 {
		t.Errorf("the default session does not run, but offers %q", got)
	}
	ctl(t, "", 0, "space", "create", "--session", "work", "--name", hostile[0], "--", os.Args[0], "test-echo")
	for _, name := range hostile {
		ctl(t, "", 0, "tab", "create", "w1", "--session", "work", "--name", name, "--", os.Args[0], "test-echo")
	}

	wantValues(t, []string{"space", "focus", "--session", "work", ""}, "w1")
	t.Setenv(envSession, "work")
	wantValues(t, []string{"pane", "focus", ""}, "w1:p1")
	wantValues(t, []string{"pane", "list", "--tab", ""}, "w1:t1")
	wantValues(t, []string{"tab", "get", ""}, "w1:t1")
	wantValues(t, []string{"space", "move-block", "w1", "--before", ""}, "w1")
	wantValues(t, []string{"terminal", "attach", ""}, "w1:p1")
	wantValues(t, []string{"tab", "move", "w1:t1", "1", "--space", ""}, "w1")
	values, lines := complete(t, "tab", "focus", "")
	if len(lines) != 2*(len(hostile)+1) {
		t.Errorf("lines: %q", lines)
	}
	for i, v := range values {
		if !plainValue(v) || strings.Count(lines[i], "\t") != 1 {
			t.Errorf("not harmless: %q", lines[i])
		}
	}
	if !strings.Contains(strings.Join(lines, "\n"), "$(touch pwned1)") {
		t.Errorf("no descriptions: %q", lines)
	}
}

// A server that accepts and never answers must not hold up the Tab key.
func TestCompletionGivesUpOnSilentServer(t *testing.T) {
	l := newHome(t)
	s, err := session.Open(l, "mute")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	addr, err := s.Address()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		if rw, err := listener.Accept(); err == nil {
			t.Cleanup(func() { _ = rw.Close() })
		}
	}()
	start := time.Now()
	got, _ := complete(t, "pane", "focus", "--session", "mute", "")
	// Well below the 15 seconds that a connection waits otherwise.
	if len(got) != 0 || time.Since(start) > 10*time.Second {
		t.Errorf("offered %q after %s", got, time.Since(start))
	}
}
