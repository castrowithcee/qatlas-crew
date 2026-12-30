package sentinel

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// crew sets up a pane of Crew with a home of its own, switched on as asked. It writes the switch directly, so
// that no test of a failing Node needs a working one.
func crew(t *testing.T, on bool) (l store.Layout, home string) {
	t.Helper()
	home = t.TempDir()
	l = store.Layout{Root: filepath.Join(home, ".qatlas", "crew")}
	for name, value := range map[string]string{
		"HOME": home, "USERPROFILE": home, store.EnvHome: l.Root, "QCREW_PANE_ID": "p1", "QCREW_SESSION": "default",
	} {
		t.Setenv(name, value)
	}
	if on {
		if _, err := ownDir(l); err != nil {
			t.Fatal(err)
		}
		if err := store.WriteState(filepath.Join(l.Sentinel(), stateFile), stateFormat, saved{Enabled: true}); err != nil {
			t.Fatal(err)
		}
	}
	return l, home
}

// hook hands the text of a command to the hook as data; nothing runs it.
func hook(t *testing.T, cwd, command string) string {
	t.Helper()
	return hookOn(t, "PreToolUse", cwd, command)
}

func hookOn(t *testing.T, event, cwd, command string) string {
	t.Helper()
	input, err := json.Marshal(map[string]any{
		"session_id": "s", "hook_event_name": event, "cwd": cwd, "tool_name": "Bash",
		"tool_input": map[string]string{"command": command},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := RunHook([]string{"claude"}, bytes.NewReader(input), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	return out.String()
}

func wantDenied(t *testing.T, answer string, parts ...string) {
	t.Helper()
	for _, part := range append(parts, `"permissionDecision":"deny"`) {
		if !strings.Contains(answer, part) {
			t.Errorf("no %q in the answer %q", part, answer)
		}
	}
}

func TestCheck(t *testing.T) {
	needNode(t)
	_, home := crew(t, true)
	cwd := t.TempDir()
	// What could loosen or redirect the check must not reach it.
	t.Setenv("NODE_OPTIONS", "--require /nonexistent")
	t.Setenv("CC_SAFETY_NET_WORKTREE", "1")
	t.Setenv("CC_SAFETY_NET_HOME", filepath.Join(home, "other"))

	wantDenied(t, hook(t, cwd, "git reset --hard"))
	if answer := hook(t, cwd, "git status"); answer != "" {
		t.Errorf("git status: %q", answer)
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 1 || entries[0].Name() != ".qatlas" {
		t.Errorf("the home holds more than the folder of Crew: %v %v", entries, err)
	}
	logs := 0
	_ = filepath.WalkDir(filepath.Join(home, ".qatlas", "crew", "sentinel", ".cc-safety-net", "logs"),
		func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				logs++
			}
			return nil
		})
	if logs == 0 {
		t.Error("no log in the folder of Sentinel")
	}
}

// The shell commands of a skill of Claude Code come with an event of their own.
func TestSkillCommands(t *testing.T) {
	const event = "PreSkillShellCommand"
	t.Run("check", func(t *testing.T) {
		needNode(t)
		_, home := crew(t, true)
		wantDenied(t, hookOn(t, event, home, "git reset --hard"), "git reset")
		if answer := hookOn(t, event, home, "git status"); answer != "" {
			t.Errorf("git status: %q", answer)
		}
	})
	t.Run("failure", func(t *testing.T) {
		_, home := crew(t, true)
		useFakeNode(t, "crash")
		// Claude Code takes the name of the other event here, but no unknown one.
		wantDenied(t, hookOn(t, event, home, "git status"), "boom", `"hookEventName":"PreToolUse"`)
	})
	t.Run("off", func(t *testing.T) {
		_, home := crew(t, false)
		if answer := hookOn(t, event, home, "git reset --hard"); answer != "" {
			t.Errorf("off: %q", answer)
		}
	})
}

func TestRepositoryCannotLoosen(t *testing.T) {
	node := needNode(t)
	l, _ := crew(t, true)
	cwd := t.TempDir()
	policy := filepath.Join(cwd, ".cc-safety-net", "policy.json")
	if err := os.MkdirAll(filepath.Dir(policy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(policy, []byte(`{"destructive_command_protection":{"enabled":false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	wantDenied(t, hook(t, cwd, "git reset --hard"))

	// Without tighten-only the same policy does loosen, so the check above means something.
	program, err := install(l.Sentinel())
	if err != nil {
		t.Fatal(err)
	}
	input, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": cwd, "tool_name": "Bash",
		"tool_input": map[string]string{"command": "git reset --hard"}})
	cmd := exec.Command(node, filepath.Join(program, gateFile), "hook", "--claude-code")
	cmd.Env = nodeEnv("CC_SAFETY_NET_HOME="+l.Sentinel(), "CC_SAFETY_NET_AUDIT_HOME="+l.Sentinel())
	cmd.Stdin = bytes.NewReader(input)
	if out, err := cmd.Output(); err != nil || len(out) != 0 {
		t.Errorf("the policy does not loosen: %q %v", out, err)
	}
}

func TestOutsideCrewAndOff(t *testing.T) {
	for _, missing := range []string{"QCREW_PANE_ID", "QCREW_SESSION"} {
		_, home := crew(t, false)
		t.Setenv(missing, "")
		t.Setenv("PATH", "")
		if answer := hook(t, home, "git reset --hard"); answer != "" {
			t.Errorf("without %s: %q", missing, answer)
		}
		if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
			t.Errorf("without %s something was created: %v %v", missing, entries, err)
		}
	}
	l, home := crew(t, false)
	t.Setenv("PATH", "")
	if answer := hook(t, home, "git reset --hard"); answer != "" {
		t.Errorf("never switched on: %q", answer)
	}
	if err := SetEnabled(t.Context(), l, false); err != nil {
		t.Fatal(err)
	}
	if answer := hook(t, home, "git reset --hard"); answer != "" {
		t.Errorf("off: %q", answer)
	}
}

func TestFailuresDeny(t *testing.T) {
	cases := map[string]string{
		"old": "older than version 22", "crash": "boom", "garbage": "not understood", "allow": "not understood",
		"error": "reported an error", "missing": "not found",
	}
	for mode, part := range cases {
		t.Run(mode, func(t *testing.T) {
			_, home := crew(t, true)
			if mode == "missing" {
				t.Setenv("PATH", "")
			} else {
				useFakeNode(t, mode)
			}
			wantDenied(t, hook(t, home, "git status"), part, "qcrew sentinel off")
		})
	}
}

func TestDeadlineEndsAllProcesses(t *testing.T) {
	_, home := crew(t, true)
	useFakeNode(t, "hang")
	pidFile := filepath.Join(t.TempDir(), "pid")
	t.Setenv(fakeNode+"_PID", pidFile)
	old := hookDeadline
	hookDeadline = 3 * time.Second
	t.Cleanup(func() { hookDeadline = old })

	wantDenied(t, hook(t, home, "git status"), "did not answer")
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(string(b))
	if err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, 10*time.Second, "the child to end", func() bool { return !testutil.Alive(pid) })
}

func TestUnreadableSwitch(t *testing.T) {
	l, home := crew(t, true)
	file := filepath.Join(l.Sentinel(), stateFile)
	later := []byte(`{"format":99,"data":{}}`)
	if err := os.WriteFile(file, later, 0o600); err != nil {
		t.Fatal(err)
	}
	wantDenied(t, hook(t, home, "git status"), "format 99")
	var format *store.FormatError
	if err := SetEnabled(t.Context(), l, false); !errors.As(err, &format) {
		t.Errorf("switching: %v", err)
	}
	if b, err := os.ReadFile(file); err != nil || !slices.Equal(b, later) {
		t.Errorf("the file was changed: %q %v", b, err)
	}
}

func TestSwitchNeedsNode(t *testing.T) {
	l, _ := crew(t, false)
	useFakeNode(t, "old")
	if err := SetEnabled(t.Context(), l, true); !errors.Is(err, ErrNodeTooOld) {
		t.Errorf("old: %v", err)
	}
	if n := FindNode(t.Context(), store.Layout{Root: t.TempDir()}); n.Version != "v18.19.0" || n.Path == "" {
		t.Errorf("found %+v", n)
	}
	t.Setenv("PATH", "")
	if err := SetEnabled(t.Context(), l, true); !errors.Is(err, ErrNodeMissing) {
		t.Errorf("missing: %v", err)
	}
	if on, err := Enabled(l); on || err != nil {
		t.Errorf("switched on: %t %v", on, err)
	}
}
