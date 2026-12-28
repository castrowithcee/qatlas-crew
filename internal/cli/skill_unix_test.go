//go:build unix

// The commands of the skill are lines of sh, so this test is for Unix only.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/skills"
)

// skillTimeout is the limit of a wait, minutes in the skill.
var skillTimeout = regexp.MustCompile(`--timeout \d+m`)

// skillShell runs lines of the skill the way an agent in a pane does.
type skillShell struct {
	t        *testing.T
	exe, dir string
	pane     string // what PANE stands for
}

func (s *skillShell) run(line string) string {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	quick := skillTimeout.ReplaceAllString(line, "--timeout 20s")
	script := `qcrew() { "$QCREW_TEST_PROGRAM" test-control "$@"; }` + "\n" + strings.ReplaceAll(quick, "PANE ", s.pane+" ")
	if rest, ok := strings.CutSuffix(script, "PANE"); ok {
		script = rest + s.pane
	}
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", script)
	cmd.Dir = s.dir
	cmd.Env = append(os.Environ(), "PWD="+s.dir, "QCREW_TEST_PROGRAM="+s.exe)
	out, err := cmd.CombinedOutput()
	if err != nil {
		var screen bytes.Buffer
		if s.pane != "" {
			RunControl([]string{"pane", "read", s.pane}, strings.NewReader(""), &screen, &screen)
		}
		s.t.Fatalf("%s: %v: %s\nthe pane shows:\n%s", line, err, out, screen.String())
	}
	return string(out)
}

// split runs the split of the skill and makes its pane the one PANE stands for.
func (s *skillShell) split(line string) {
	s.t.Helper()
	var made api.Created
	if out := s.run(line); json.Unmarshal([]byte(out), &made) != nil || made.Pane == "" {
		s.t.Fatalf("%s: no pane in %s", line, out)
	}
	s.pane = string(made.Pane)
}

// skillSession starts a session with one pane, puts the test into it and
// provides the programs that the examples of the skill call.
func skillSession(t *testing.T) *skillShell {
	t.Helper()
	l := newHome(t)
	// A login shell of macOS would put the programs of the system first.
	bin, shell := shortDir(t), filepath.Join(shortDir(t), "sh")
	settings := "format: 1\nagent_rules_update: false\ndefault_shell: " + shell + "\nshell_mode: non_login\n"
	exe, err := os.Executable()
	if err == nil {
		// What is sent right after a split arrives before this shell shows its prompt.
		err = os.WriteFile(shell, []byte("#!/bin/sh\nsleep 0.3\nexec /bin/sh \"$@\"\n"), 0o700)
	}
	if err == nil {
		err = os.WriteFile(l.ConfigFile(), []byte(settings), 0o600)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(bin, "make"), []byte("#!/bin/sh\necho PASS\n"), 0o700)
	}
	if err == nil {
		err = os.Symlink(exe, filepath.Join(bin, "claude"))
	}
	if err != nil {
		t.Fatal(err)
	}
	tr := track(t)
	t.Setenv(envAgentTracker, tr.addr)
	t.Setenv("ENV", "")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(envSession, "")
	t.Setenv(envPane, "")
	startSession(t, l, session.Default)
	t.Cleanup(func() {
		qcrew(t, 0, "stop", session.Default)
		tr.waitLive(t, 0)
	})
	s := &skillShell{t: t, exe: exe, dir: shortDir(t)}
	out, _ := ctl(t, "", 0, "space", "create", "--dir", s.dir, "--output", "json")
	var own api.Created
	if err := json.Unmarshal([]byte(out), &own); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envSession, session.Default)
	t.Setenv(envPane, string(own.Pane))
	return s
}

// Every command of the shell blocks of the skill runs as it is written, in the
// order of the text, and so do those that the text names to follow up.
func TestSkillWalkThrough(t *testing.T) {
	var lines []string
	for _, block := range skillBlock.FindAllStringSubmatch(skills.Qcrew, -1) {
		lines = append(lines, strings.Split(strings.TrimSpace(block[1]), "\n")...)
	}
	named := func(line string) string {
		t.Helper()
		if !slices.Contains(skillCommands(skills.Qcrew), line) {
			t.Fatalf("the skill does not name %q", line)
		}
		return line
	}
	at := func(start string) string {
		t.Helper()
		i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, start) })
		if i < 0 {
			t.Fatalf("the skill has no line that starts with %q", start)
		}
		return lines[i]
	}
	split, closePane := at("qcrew pane split --direction"), named("qcrew pane close PANE")
	for _, start := range []string{"qcrew pane send", "qcrew pane wait", "qcrew pane read", "qcrew agent start reviewer"} {
		at(start)
	}

	s := skillSession(t)
	for _, line := range lines {
		switch {
		case line == split:
			s.split(line)
		case strings.HasPrefix(line, "qcrew agent start") && !strings.HasSuffix(line, "--help"):
			s.run(closePane)
			s.split(split) // the agent gets a pane of its own
			s.run(line)
		default:
			out := s.run(line)
			if strings.HasPrefix(line, "qcrew pane read") && !strings.Contains(out, "PASS") {
				t.Errorf("%s: %q", line, out)
			}
			if strings.HasPrefix(line, "qcrew agent read") {
				says(t, out, "worked on: Review the current diff")
			}
		}
	}
	for _, line := range []string{"qcrew stack list", "qcrew agent wait reviewer --timeout 10m",
		"qcrew agent get reviewer", "qcrew agent send-keys reviewer esc"} {
		s.run(named(line))
	}
	s.run(closePane)
	out, _ := ctl(t, "", 0, "pane", "list", "--output", "json")
	if strings.Contains(out, s.pane) {
		t.Errorf("the pane is still there: %s", out)
	}
}
