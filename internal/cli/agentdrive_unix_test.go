//go:build unix

// Test cases follow herdr (tests/cli/agents.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// startReviewer starts an agent with this name in the shell of a new pane.
func startReviewer(t *testing.T) {
	t.Helper()
	l := newHome(t)
	for _, v := range []string{envSession, envPane} {
		t.Setenv(v, "")
	}
	bin := shortDir(t)
	exe, err := os.Executable()
	if err == nil {
		err = os.Symlink(exe, filepath.Join(bin, "claude"))
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	tr := track(t)
	startSession(t, l, session.Default)
	t.Cleanup(func() {
		qcrew(t, 0, "stop", session.Default)
		tr.waitLive(t, 0)
		log := readLog(t, l, session.Default)
		for _, text := range []string{"first task", "answer nothing", "standard input"} {
			if strings.Contains(log, text) {
				t.Errorf("the log holds %q", text)
			}
		}
	})
	ctl(t, "", 0, "space", "create", "--name", "work", "--", "/bin/sh")
	out, _ := ctl(t, "", 0, "agent", "start", "reviewer", "--kind", "claude", "--pane", "w1:p1", "--timeout", "2m",
		"--output", "json", "--", "test-agent", tr.addr)
	says(t, out, `"agent_name":"reviewer"`, `"agent":"claude"`)
}

// promptReviewer sends a prompt and waits for its end.
func promptReviewer(t *testing.T, stdin string, code int, args ...string) string {
	t.Helper()
	out, _ := ctl(t, stdin, code, append([]string{"agent", "prompt", "reviewer", "--wait", "--timeout", "2m"}, args...)...)
	return out
}

// The whole chain without a pause between the commands: a new pane, an agent
// in its shell, a prompt, its result.
func TestAgentStartPromptWait(t *testing.T) {
	startReviewer(t)
	says(t, promptReviewer(t, "", 0, "first task"), "done")
	out, _ := ctl(t, "", 0, "agent", "read", "reviewer")
	says(t, out, "worked on: first task")
	_, msg := ctl(t, "", 1, "agent", "start", "reviewer", "--kind", "claude", "--pane", "w1:p1")
	says(t, msg, "taken")

	says(t, promptReviewer(t, "", 0, "ask"), "blocked")
	promptReviewer(t, "", ExitAgentBlocked, "answer nothing")
	if out, _ = ctl(t, "", 0, "agent", "read", "reviewer"); strings.Contains(out, "answer nothing") {
		t.Errorf("a blocked agent got text: %s", out)
	}
}

func TestAgentNameStaysThroughMoveAndRestart(t *testing.T) {
	startReviewer(t)
	ctl(t, "", 0, "pane", "move", "w1:p1", "--new-space")
	promptReviewer(t, "", 0, "--", "--moved")
	qcrew(t, 0, "restart")
	testutil.WaitFor(t, deadline, "the agent under the next server", func() bool {
		var sink strings.Builder
		return RunControl([]string{"agent", "get", "reviewer"}, strings.NewReader(""), &sink, &sink) == 0
	})
	promptReviewer(t, "from standard input\n", 0)
	out, _ := ctl(t, "", 0, "agent", "read", "reviewer")
	says(t, out, "worked on: --moved", "worked on: from standard input")

	ctl(t, "", 0, "agent", "rename", "reviewer", "planner")
	ctl(t, "", 1, "agent", "get", "reviewer")
	out, _ = ctl(t, "", 0, "agent", "list")
	says(t, out, "planner")
	ctl(t, "", 0, "agent", "rename", "planner", "--clear")
	ctl(t, "", 1, "agent", "get", "planner")
}
