package sentinel

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// samples are the inputs of the agents with a shape of their own; they hand a command over as data.
var samples = map[string]struct {
	input func(cwd, command string) map[string]any
	deny  string
}{
	"copilot": {func(cwd, command string) map[string]any {
		args, _ := json.Marshal(map[string]string{"command": command})
		return map[string]any{"sessionId": "s", "timestamp": 1, "cwd": cwd, "toolName": "bash", "toolArgs": string(args)}
	}, `"permissionDecision":"deny"`},
	"cursor": {func(cwd, command string) map[string]any {
		return map[string]any{"conversation_id": "s", "hook_event_name": "preToolUse", "cwd": cwd,
			"workspace_roots": []string{cwd}, "tool_name": "Shell", "tool_input": map[string]string{"command": command}}
	}, `"permission":"deny"`},
	"grok": {func(cwd, command string) map[string]any {
		return map[string]any{"sessionId": "s", "hookEventName": "pre_tool_use", "cwd": cwd, "workspaceRoot": cwd,
			"toolName": "run_terminal_command", "toolInput": map[string]string{"command": command}}
	}, `"decision":"deny"`},
	"devin": {func(_, command string) map[string]any {
		return map[string]any{"session_id": "s", "hook_event_name": "PreToolUse", "tool_name": "exec",
			"tool_input": map[string]string{"command": command}}
	}, `"decision":"block"`},
	"agy": {func(cwd, command string) map[string]any {
		return map[string]any{"conversationId": "s", "workspacePaths": []string{cwd}, "toolCall": map[string]any{
			"name": "run_command", "args": map[string]string{"CommandLine": command, "Cwd": cwd}}}
	}, `"decision":"deny"`},
	"gemini": {func(cwd, command string) map[string]any {
		return map[string]any{"session_id": "s", "hook_event_name": "BeforeTool", "cwd": cwd,
			"tool_name": "run_shell_command", "tool_input": map[string]string{"command": command}}
	}, `"decision":"deny"`},
}

func askRaw(t *testing.T, agent string, input map[string]any) string {
	t.Helper()
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := RunHook([]string{agent}, bytes.NewReader(data), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	return out.String()
}

func TestCheckPerShape(t *testing.T) {
	needNode(t)
	for agent, s := range samples {
		t.Run(agent, func(t *testing.T) {
			crew(t, true)
			cwd := t.TempDir()
			if answer := askRaw(t, agent, s.input(cwd, "git reset --hard")); !strings.Contains(answer, s.deny) ||
				!strings.Contains(answer, "git reset") {
				t.Errorf("git reset --hard: %q", answer)
			}
			if answer := askRaw(t, agent, s.input(cwd, "git status")); answer != "" {
				t.Errorf("git status: %q", answer)
			}
		})
	}
}

func TestShapeOfAFailureAndOfSwitchedOff(t *testing.T) {
	for agent, s := range samples {
		t.Run(agent, func(t *testing.T) {
			_, home := crew(t, true)
			useFakeNode(t, "crash")
			answer := askRaw(t, agent, s.input(home, "git status"))
			if !strings.Contains(answer, s.deny) || !strings.Contains(answer, "Qatlas Crew Sentinel") {
				t.Errorf("failure: %q", answer)
			}
			crew(t, false)
			if answer := askRaw(t, agent, s.input(home, "git status")); answer != "" {
				t.Errorf("off: %q", answer)
			}
		})
	}
}

// Grok runs the hooks of Claude Code and Cursor too; only its own entry answers.
func TestForeignHooksInGrok(t *testing.T) {
	_, home := crew(t, true)
	useFakeNode(t, "crash")
	t.Setenv("GROK_HOOK_EVENT", "pre_tool_use")
	input := samples["grok"].input(home, "git status")
	for _, agent := range []string{"claude", "cursor"} {
		if answer := askRaw(t, agent, input); answer != "" {
			t.Errorf("%s: %q", agent, answer)
		}
	}
	if answer := askRaw(t, "grok", input); !strings.Contains(answer, `"decision":"deny"`) {
		t.Errorf("grok: %q", answer)
	}
}

// The plugins of OpenCode, Pi and Amp hand the call over in the shape of Codex, that of Hermes in its own.
func TestCheckOfThePlugins(t *testing.T) {
	needNode(t)
	for _, agent := range []string{"opencode", "pi", "amp", "hermes"} {
		t.Run(agent, func(t *testing.T) {
			crew(t, true)
			cwd := t.TempDir()
			tool, event, deny := "Bash", "PreToolUse", `"permissionDecision":"deny"`
			if agent == "hermes" {
				tool, event, deny = "terminal", "pre_tool_call", `"action":"block"`
			}
			input := func(tool string, args map[string]string) map[string]any {
				return map[string]any{"hook_event_name": event, "cwd": cwd, "tool_name": tool, "tool_input": args}
			}
			answer := askRaw(t, agent, input(tool, map[string]string{"command": "git reset --hard"}))
			if !strings.Contains(answer, deny) || !strings.Contains(answer, "git reset") {
				t.Errorf("git reset --hard: %q", answer)
			}
			if answer := askRaw(t, agent, input(tool, map[string]string{"command": "git status"})); answer != "" {
				t.Errorf("git status: %q", answer)
			}
			read := input("read", map[string]string{"path": ".env"})
			if answer := askRaw(t, agent, read); !strings.Contains(answer, deny) {
				t.Errorf("read .env: %q", answer)
			}
		})
	}
}
