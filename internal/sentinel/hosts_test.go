package sentinel

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// askAs hands the text of a command to the hook of an agent as data; nothing runs it.
func askAs(t *testing.T, agent, tool, cwd, command string) string {
	t.Helper()
	input, err := json.Marshal(map[string]any{
		"session_id": "s", "hook_event_name": "PreToolUse", "cwd": cwd, "tool_name": tool,
		"tool_input": map[string]string{"command": command},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := RunHook([]string{agent}, bytes.NewReader(input), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	return out.String()
}

func TestCheckPerAgent(t *testing.T) {
	needNode(t)
	for agent, tool := range map[string]string{
		"codex": "Bash", "qwen": "run_shell_command", "droid": "Execute", "kimi": "Bash",
	} {
		t.Run(agent, func(t *testing.T) {
			crew(t, true)
			cwd := t.TempDir()
			wantDenied(t, askAs(t, agent, tool, cwd, "git reset --hard"), `"hookEventName":"PreToolUse"`, "git reset")
			if answer := askAs(t, agent, tool, cwd, "git status"); answer != "" {
				t.Errorf("git status: %q", answer)
			}
		})
	}
}

func TestAnswersOfTheCheck(t *testing.T) {
	for _, c := range []struct {
		agent, mode, part string
		passed            bool
	}{
		{"claude", "ask", `"ask"`, true},
		{"codex", "ask", "not understood", false}, // Codex would run the call
		{"qwen", "ask", "not understood", false},
		{"droid", "deny-exit", `"deny"`, true},
		{"droid", "silent-exit", "the check failed", false},
		{"codex", "deny-exit", "the check failed", false},
	} {
		t.Run(c.agent+"/"+c.mode, func(t *testing.T) {
			_, home := crew(t, true)
			useFakeNode(t, c.mode)
			answer := askAs(t, c.agent, "Bash", home, "git status")
			ours := strings.Contains(answer, "Qatlas Crew Sentinel")
			if !strings.Contains(answer, c.part) || ours == c.passed {
				t.Errorf("answer %q", answer)
			}
		})
	}
}
