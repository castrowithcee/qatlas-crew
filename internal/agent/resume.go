package agent

import (
	"slices"
	"strings"

	saved "github.com/castrowithcee/qatlas-crew/internal/state"
)

// The commands that continue a session follow herdr (src/agent_resume.rs),
// Apache-2.0, see THIRD_PARTY_NOTICES.md.

// resumeFlags is what stands before the session, joined with it if it ends in =.
var resumeFlags = map[string]string{
	"claude": "--resume", "codex": "resume", "copilot": "--resume=", "devin": "--resume", "droid": "--resume",
	"qodercli": "--resume", "qwen": "--resume", "cursor": "--resume", "agy": "--conversation", "grok": "--resume",
	"letta": "--conversation", "pi": "--session", "omp": "--resume=", "hermes": "--resume", "kimi": "--session",
	"opencode": "--session", "kilo": "--session", "mastracode": "--thread",
}

// ResumeCommand returns the command that continues a session on goos, nil for
// none. The session is data from outside and is checked again. A session that
// would be read as an option is not continued.
func ResumeCommand(s *saved.AgentSession, goos string) []string {
	if s == nil || CheckSession(s) != nil {
		return nil
	}
	if len(s.Resume) > 0 { // what the agent says itself comes first
		return slices.Clone(s.Resume)
	}
	ref := s.ID
	if (s.Agent == "pi" || s.Agent == "omp") && s.Path != "" {
		ref = s.Path
	}
	if ref == "" || ref[0] == '-' {
		return nil
	}
	return resumeWith(s.Agent, ref, goos)
}

// resumeWith writes the command of an agent for the session ref.
func resumeWith(agent, ref, goos string) []string {
	name, flag := agent, resumeFlags[agent]
	switch {
	case name == "cursor" && goos == "windows":
		name = "cursor-agent.cmd"
	case name == "cursor":
		name = "cursor-agent"
	case name == "letta":
		if id, ok := strings.CutPrefix(ref, "default:"); ok {
			if id == "" || id[0] == '-' {
				return nil
			}
			return []string{name, flag, "default", "--agent", id}
		}
	}
	if strings.HasSuffix(flag, "=") {
		return []string{name, flag + ref}
	}
	return []string{name, flag, ref}
}
