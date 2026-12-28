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
}

// hosts are the agents that RunHook knows. All of these read the answer of Claude Code. Only Claude Code asks the
// person on "ask"; the others would run the call.
var hosts = map[string]host{
	"claude": {flag: "--claude-code", deny: claudeDeny, acts: claudeDecides("deny", "ask")},
	"codex":  {flag: "--codex", deny: claudeDeny, acts: claudeDecides("deny")},
	"qwen":   {flag: "--qwen-code", deny: claudeDeny, acts: claudeDecides("deny")},
	"droid":  {flag: "--droid", denyExit: 2, deny: claudeDeny, acts: claudeDecides("deny")},
	"kimi":   {flag: "--kimi-code", deny: claudeDeny, acts: claudeDecides("deny")},
}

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
