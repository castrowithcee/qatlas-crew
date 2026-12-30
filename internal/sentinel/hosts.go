package sentinel

import (
	"encoding/json"
	"slices"
)

// host is how Crew and cc-safety-net understand one agent.
type host struct {
	// flag selects the agent in cc-safety-net.
	flag string
	// denyExit is the exit code with which cc-safety-net denies for this agent, 0 if it always ends with 0.
	denyExit int
	// deny is the answer of Crew that denies with reason, as the agent reads it.
	deny func(reason string) []byte
	// acts reports whether the agent holds back the call for this answer of the check.
	acts func(answer []byte) bool
	// passes reports whether the check lets the call through with this answer, nil if it then gives none.
	passes func(answer []byte) bool
}

// hosts are the agents that RunHook knows. Only Claude Code asks the person on "ask"; the others would run the call.
var hosts = map[string]host{
	"claude": {flag: "--claude-code", deny: claudeDeny, acts: claudeDecides("deny", "ask")},
	"codex":  {flag: "--codex", deny: claudeDeny, acts: claudeDecides("deny")},
	"qwen":   {flag: "--qwen-code", deny: claudeDeny, acts: claudeDecides("deny")},
	"droid":  {flag: "--droid", denyExit: 2, deny: claudeDeny, acts: claudeDecides("deny")},
	"kimi":   {flag: "--kimi-code", deny: claudeDeny, acts: claudeDecides("deny")},

	"copilot": {
		flag: "--copilot-cli",
		deny: answerWith(func(reason string) map[string]string {
			return map[string]string{"permissionDecision": "deny", "permissionDecisionReason": reason}
		}),
		acts: says("permissionDecision", "deny"),
	},
	// Crew drops an answer that allows: it might skip the question of the agent to the person.
	"cursor": {
		flag: "--cursor",
		deny: answerWith(func(reason string) map[string]string {
			return map[string]string{"permission": "deny", "user_message": reason, "agent_message": reason}
		}),
		acts:   says("permission", "deny"),
		passes: says("permission", "allow"),
	},
	"grok": {
		flag: "--grok-build", deny: decisionDeny("deny"), acts: says("decision", "deny"),
		passes: says("decision", "allow"),
	},
	"devin": {flag: "--devin", deny: decisionDeny("block"), acts: says("decision", "block")},
	"agy":   {flag: "--agy-cli", deny: decisionDeny("deny"), acts: says("decision", "deny")},
	"gemini": {
		flag: "--gemini-cli", deny: decisionDeny("deny"), acts: says("decision", "deny"),
	},
	// The plugins of these hand over the call in the shape of Codex: its "Bash" takes any shell.
	"opencode": {flag: "--codex", deny: claudeDeny, acts: claudeDecides("deny")},
	"pi":       {flag: "--codex", deny: claudeDeny, acts: claudeDecides("deny")},
	"amp":      {flag: "--codex", deny: claudeDeny, acts: claudeDecides("deny")},
	"hermes": {
		flag: "--hermes-agent",
		deny: answerWith(func(reason string) map[string]string {
			return map[string]string{"action": "block", "message": reason}
		}),
		acts: says("action", "block"),
	},
}

func answerWith(shape func(reason string) map[string]string) func(string) []byte {
	return func(reason string) []byte {
		b, _ := json.Marshal(shape(reason)) // strings only
		return append(b, '\n')
	}
}

func decisionDeny(decision string) func(string) []byte {
	return answerWith(func(reason string) map[string]string {
		return map[string]string{"decision": decision, "reason": reason}
	})
}

// says reports whether the answer holds value under key.
func says(key, value string) func([]byte) bool {
	return func(answer []byte) bool {
		var a map[string]any
		return json.Unmarshal(answer, &a) == nil && a[key] == value
	}
}

// claudeDeny names PreToolUse for every event: Claude Code takes that answer for the shell commands of a skill too.
func claudeDeny(reason string) []byte {
	b, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":            "PreToolUse",
		"permissionDecision":       "deny",
		"permissionDecisionReason": reason,
	}}) // strings only
	return append(b, '\n')
}

func claudeDecides(decisions ...string) func([]byte) bool {
	return func(answer []byte) bool {
		var a struct {
			Output struct {
				Decision string `json:"permissionDecision"`
			} `json:"hookSpecificOutput"`
		}
		return json.Unmarshal(answer, &a) == nil && slices.Contains(decisions, a.Output.Decision)
	}
}
