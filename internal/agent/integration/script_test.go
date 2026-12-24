package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestHookScripts runs the script of this system with a program in place of
// qcrew that records what it gets.
func TestHookScripts(t *testing.T) {
	shell := "bash"
	if runtime.GOOS == "windows" {
		shell = "powershell"
	}
	if _, err := exec.LookPath(shell); err != nil {
		t.Skip("no", shell)
	}
	dir := filepath.Join(t.TempDir(), "it's a dir")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(dir, "record")
	fake := fakeProgram(t, dir, record)
	for _, agent := range targets {
		if !agent.supported(runtime.GOOS) || agent.plugin != nil {
			continue
		}
		id, reply := agent.id, ""
		if agent.replies != nil && agent.replies(runtime.GOOS) {
			reply = "{}"
		}
		script := filepath.Join(dir, id+filepath.Ext(scriptName(runtime.GOOS)))
		data, err := agent.asset(runtime.GOOS)
		if err != nil {
			t.Fatal(err)
		}
		write(t, script, string(data))
		args, want := scriptRun(agent, script)
		run := func(env ...string) string {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, shell, args...)
			cmd.Env = append(os.Environ(), env...)
			cmd.Stdin = strings.NewReader(`{"session_id":"abc"}` + "\n")
			out, err := cmd.CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != reply {
				t.Fatalf("%s: %v, output %q", id, err, out)
			}
			got, _ := os.ReadFile(record)
			_ = os.Remove(record)
			return string(got)
		}
		if got := run("QCREW_PANE_ID=", "QCREW_SESSION=s", "QCREW_BIN_PATH="+fake); got != "" {
			t.Errorf("%s without a pane: %q", id, got)
		}
		got := run("QCREW_PANE_ID=p", "QCREW_SESSION=s", "QCREW_BIN_PATH="+fake)
		if !strings.Contains(got, want) || !strings.Contains(got, `"session_id":"abc"`) {
			t.Errorf("%s: %q", id, got)
		}
	}
}

// scriptRun returns how to run the script and what qcrew must be called with.
func scriptRun(agent target, script string) (args []string, want string) {
	args, want = []string{script}, "pane report-agent --hook "+agent.id
	if runtime.GOOS == "windows" {
		args = []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script}
	}
	if agent.actions {
		args, want = append(args, "blocked"), want+" blocked"
	}
	return args, want
}

// fakeProgram writes its arguments and its input to record.
func fakeProgram(t *testing.T, dir, record string) string {
	t.Helper()
	name, content := "fake", "#!/bin/sh\n{ echo \"$@\"; cat; } > \""+record+"\"\necho noise\necho noise >&2\nexit 1\n"
	if runtime.GOOS == "windows" {
		name, content = "fake.cmd", "@echo off\r\necho %* > \""+record+"\"\r\nfindstr \"^\" >> \""+record+"\"\r\necho noise\r\nexit /b 1\r\n"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}
