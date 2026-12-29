package integration

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var testGuard = Guard{Command: "sentinel-hook", Timeout: 30 * time.Second}

func guardState(t *testing.T, e Env) GuardState {
	t.Helper()
	s := guardStatus(t, e, "claude")
	if s.Problem != "" {
		t.Fatalf("status %+v", s)
	}
	return s.State
}

// parts are the two things that put entries into the settings of Claude Code.
var parts = map[string]struct {
	add, drop func(Env) ([]Change, error)
	mark      string
}{
	"integration": {
		add:  func(e Env) ([]Change, error) { return Install(e, "claude") },
		drop: func(e Env) ([]Change, error) { return Remove(e, "claude") },
		mark: "qcrew-agent-state",
	},
	"guard": {
		add:  func(e Env) ([]Change, error) { return SetGuards(e, testGuard, false) },
		drop: func(e Env) ([]Change, error) { return SetGuards(e, testGuard, true) },
		mark: `"onFailure": "block"`,
	},
}

func TestGuardAndIntegrationLeaveEachOther(t *testing.T) {
	for _, content := range []string{foreign, "{}\n", ""} {
		for _, added := range [][2]string{{"integration", "guard"}, {"guard", "integration"}} {
			removeInTurn(t, content, added, [2]string{"integration", "guard"})
			removeInTurn(t, content, added, [2]string{"guard", "integration"})
		}
	}
}

func removeInTurn(t *testing.T, content string, added, removed [2]string) {
	t.Helper()
	e := sandbox(t)
	path := settingsPath(e, "claude")
	if content != "" {
		write(t, path, content)
	}
	must(t)(parts[added[0]].add(e))
	must(t)(parts[added[1]].add(e))
	must(t)(parts[removed[0]].drop(e))
	got := read(t, path)
	if strings.Contains(got, parts[removed[0]].mark) || !strings.Contains(got, parts[removed[1]].mark) {
		t.Errorf("%v, removed %s: %s", added, removed[0], got)
	}
	if content == foreign && (!strings.Contains(got, "say done") || !strings.Contains(got, "herdr-agent-state")) {
		t.Errorf("foreign hooks are gone: %s", got)
	}
	must(t)(parts[removed[1]].drop(e))
	data, err := os.ReadFile(path)
	switch {
	case content == foreign && string(data) != foreign:
		t.Errorf("%v, removed %v: %s", added, removed, data)
	case content == "" && err == nil && strings.Contains(string(data), "qcrew"):
		t.Errorf("an entry is left: %s", data)
	}
}

func TestGuardStates(t *testing.T) {
	e := claudeOnly(t)
	path := settingsPath(e, "claude")
	write(t, path, foreign)
	if guardState(t, e) != GuardMissing {
		t.Fatal("not missing")
	}
	preview := must(t)(PreviewGuards(e, testGuard, false))
	if read(t, path) != foreign || len(preview) != 1 || preview[0].Backup == "" {
		t.Fatalf("preview %v", preview)
	}
	must(t)(SetGuards(e, testGuard, false))
	installed := read(t, path)
	if guardState(t, e) != GuardPresent || !strings.Contains(installed, `"PreToolUse"`) ||
		!strings.Contains(installed, `"timeout": 30`) {
		t.Fatalf("installed %s", installed)
	}
	if again := must(t)(SetGuards(e, testGuard, false)); len(again) != 0 {
		t.Errorf("a second time changes %v", again)
	}
	// An entry of another version is replaced, not doubled.
	write(t, path, strings.Replace(installed, `"timeout": 30`, `"timeout": 5`, 1))
	if guardState(t, e) != GuardOutdated {
		t.Fatal("not outdated")
	}
	must(t)(SetGuards(e, testGuard, false))
	if got := read(t, path); strings.Count(got, "onFailure") != 1 || guardState(t, e) != GuardPresent {
		t.Errorf("updated %s", got)
	}
	// The command of the other system counts as ours too.
	for _, goos := range []string{"linux", "windows"} {
		if !ownGuard(guardCommand(goos, "sentinel-hook", "claude")) {
			t.Errorf("%s: not recognised", goos)
		}
	}
	if ownGuard("qcrew sentinel-hook claude") {
		t.Error("a hook of the user counts as ours")
	}
}

// The entry for the shell commands of skills follows the version of Claude Code.
func TestGuardOfSkills(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script as agent")
	}
	e := claudeOnly(t)
	path := settingsPath(e, "claude")
	write(t, path, foreign)
	for _, c := range []struct {
		output string
		before GuardState
		skills bool
		note   string
	}{
		{"unknown", GuardMissing, false, "cannot tell"},
		{"2.1.331 (Claude Code)", GuardPresent, false, "2.1.332 or newer, this is 2.1.331"},
		{"2.1.332 (Claude Code)", GuardOutdated, true, ""}, // after an update
		{"unknown", GuardPresent, true, ""},
		{"2.1.331 (Claude Code)", GuardOutdated, false, "this is 2.1.331"},
		{"3.0.0 (Claude Code)", GuardOutdated, true, ""},
	} {
		fakeAgent(t, e, "claude", c.output)
		if got := guardState(t, e); got != c.before {
			t.Errorf("%s: %s before", c.output, got)
		}
		must(t)(SetGuards(e, testGuard, false))
		s, got := guardStatus(t, e, "claude"), read(t, path)
		if s.State != GuardPresent || !strings.Contains(s.Note, c.note) || (s.Note == "") != (c.note == "") {
			t.Errorf("%s: %+v", c.output, s)
		}
		if !strings.Contains(got, `"PreToolUse"`) || strings.Contains(got, `"PreSkillShellCommand"`) != c.skills {
			t.Errorf("%s: %s", c.output, got)
		}
	}
	must(t)(SetGuards(e, testGuard, true))
	if got := read(t, path); got != foreign {
		t.Errorf("removed: %s", got)
	}
}

func TestGuardWithoutTheAgent(t *testing.T) {
	e := claudeOnly(t)
	if err := os.Remove(e.Vars["CLAUDE_CONFIG_DIR"]); err != nil {
		t.Fatal(err)
	}
	if done := must(t)(SetGuards(e, testGuard, false)); len(done) != 0 {
		t.Errorf("without Claude Code: %v", done)
	}
	write(t, filepath.Join(e.Vars["PATH"], executableName("claude")), "")
	if err := os.Chmod(filepath.Join(e.Vars["PATH"], executableName("claude")), 0o700); err != nil {
		t.Fatal(err)
	}
	// It must not keep the other agents unprotected.
	if done := must(t)(SetGuards(e, testGuard, false)); len(done) != 0 {
		t.Errorf("found without a settings folder: %v", done)
	}
	if g := GuardStatuses(e, testGuard)[0]; !g.Found || g.HasDir || g.State != GuardMissing || g.Problem != "" {
		t.Errorf("found without a settings folder: %+v", g)
	}
}

// The entry is run as an agent runs it: with sh, or as it stands on Windows.
func TestGuardCommandRuns(t *testing.T) {
	e := Env{GOOS: runtime.GOOS}
	commands := map[string]string{
		"claude": guardCommand(runtime.GOOS, "sentinel-hook", "claude"),
		"codex":  codexSpec(e, testGuard).command,
	}
	for _, id := range []string{"cursor", "grok", "devin"} {
		commands[id] = shGuardCommand(runtime.GOOS, "sentinel-hook", id)
	}
	for _, id := range []string{"copilot", "agy", "gemini"} {
		commands[id] = guardCommand(runtime.GOOS, "sentinel-hook", id)
	}
	for id, command := range commands {
		t.Run(id, func(t *testing.T) { runGuardCommand(t, id, command) })
	}
}

func runGuardCommand(t *testing.T, id, command string) {
	t.Helper()
	var argv []string
	if runtime.GOOS == "windows" {
		argv = strings.Fields(command)
	} else {
		argv = []string{"/bin/sh", "-c", command}
	}
	program, err := exec.LookPath(argv[0])
	if err != nil {
		t.Skip(err)
	}
	dir := filepath.Join(t.TempDir(), `it's a "$dir" & more`)
	name, script := "qcrew", "#!/bin/sh\necho \"$@\"\n/bin/cat\n"
	if runtime.GOOS == "windows" {
		dir = filepath.Join(t.TempDir(), "it's a $dir & more")
		name, script = "qcrew.cmd", "@echo off\r\necho %*\r\n%SystemRoot%\\System32\\findstr.exe \"^\"\r\n"
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(dir, name)
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(dir, "moved", name)
	run := func(pane, bin, input string) (string, string, int) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, program, argv[1:]...)
		cmd.Env = append(os.Environ(), "QCREW_PANE_ID="+pane, "QCREW_SESSION=s", "QCREW_BIN_PATH="+bin,
			"PATH="+t.TempDir())
		var out, errOut strings.Builder
		cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(input), &out, &errOut
		err := cmd.Run()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
	}
	checkWithoutQcrew(t, guardDenials[id], gone, run)
	out, errOut, code := run("p", fake, `{"tool_name":"Bash"}`+"\n")
	if code != 0 || !strings.Contains(out, "sentinel-hook "+id) || !strings.Contains(out, `{"tool_name":"Bash"}`) {
		t.Errorf("in Crew: %d %q %q", code, out, errOut)
	}
}

// checkWithoutQcrew runs a guard command where qcrew cannot be found.
func checkWithoutQcrew(t *testing.T, deny, gone string, run func(pane, bin, input string) (string, string, int)) {
	t.Helper()
	if out, errOut, code := run("", gone, "{}"); code != 0 || out != "" {
		t.Errorf("outside of Crew without qcrew: %d %q %q", code, out, errOut)
	}
	out, errOut, code := run("p", gone, "{}")
	if deny != "" {
		if code != 0 || strings.TrimSpace(out) != deny || !json.Valid([]byte(out)) {
			t.Errorf("in Crew without qcrew: %d %q %q", code, out, errOut)
		}
	} else if code != 2 || !strings.Contains(errOut, "qcrew sentinel off") {
		t.Errorf("in Crew without qcrew: %d %q", code, errOut)
	}
}
