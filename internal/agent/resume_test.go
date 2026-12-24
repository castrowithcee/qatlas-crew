package agent

import (
	"path/filepath"
	"slices"
	"testing"

	saved "github.com/castrowithcee/qatlas-crew/internal/state"
)

func sessionOf(agent, id, path string) *saved.AgentSession {
	return &saved.AgentSession{Source: "qcrew:" + agent, Agent: agent, ID: id, Path: path}
}

// The cases are those of herdr (planner_allows_supported_agents in
// src/agent_resume.rs, Apache-2.0, see THIRD_PARTY_NOTICES.md).
func TestResumeCommandAllowsSupportedAgents(t *testing.T) {
	file, err := filepath.Abs("pi-session.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		agent, id, path string
		want            []string
	}{
		{"claude", "s", "", []string{"claude", "--resume", "s"}},
		{"codex", "s", "", []string{"codex", "resume", "s"}},
		{"copilot", "s", "", []string{"copilot", "--resume=s"}},
		{"devin", "s", "", []string{"devin", "--resume", "s"}},
		{"droid", "s", "", []string{"droid", "--resume", "s"}},
		{"kimi", "s", "", []string{"kimi", "--session", "s"}},
		{"mastracode", "s", "", []string{"mastracode", "--thread", "s"}},
		{"pi", "s", file, []string{"pi", "--session", file}},
		{"pi", "s", "", []string{"pi", "--session", "s"}},
		{"omp", "", file, []string{"omp", "--resume=" + file}},
		{"hermes", "s", "", []string{"hermes", "--resume", "s"}},
		{"opencode", "s", "", []string{"opencode", "--session", "s"}},
		{"qodercli", "s", "", []string{"qodercli", "--resume", "s"}},
		{"qwen", "s", "", []string{"qwen", "--resume", "s"}},
		{"kilo", "s", "", []string{"kilo", "--session", "s"}},
		{"cursor", "s", "", []string{"cursor-agent", "--resume", "s"}},
		{"agy", "s", "", []string{"agy", "--conversation", "s"}},
		{"grok", "s", "", []string{"grok", "--resume", "s"}},
		{"letta", "conversation-123", "", []string{"letta", "--conversation", "conversation-123"}},
		{"letta", "default:agent-123", "", []string{"letta", "--conversation", "default", "--agent", "agent-123"}},
	}
	agents := map[string]bool{}
	for _, c := range cases {
		agents[c.agent] = true
		for _, goos := range []string{"linux", "windows"} {
			want := slices.Clone(c.want)
			if c.agent == "cursor" && goos == "windows" {
				want[0] = "cursor-agent.cmd"
			}
			if got := ResumeCommand(sessionOf(c.agent, c.id, c.path), goos); !slices.Equal(got, want) {
				t.Errorf("%s on %s: %q, want %q", c.agent, goos, got, want)
			}
		}
	}
	if len(agents) != 18 || len(resumeFlags) != 18 {
		t.Errorf("%d agents and %d flags, want 18", len(agents), len(resumeFlags))
	}
}

func TestResumeCommandRefuses(t *testing.T) {
	file, err := filepath.Abs("session")
	if err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]*saved.AgentSession{
		"none":           nil,
		"custom source":  {Source: "custom:claude", Agent: "claude", ID: "s"},
		"path":           sessionOf("claude", "", file),
		"relative path":  sessionOf("pi", "", "session"),
		"option":         sessionOf("claude", "--dangerously-skip-permissions", ""),
		"control":        sessionOf("claude", "a\nb", ""),
		"too long":       sessionOf("claude", string(make([]byte, maxSessionID+1)), ""),
		"letta nothing":  sessionOf("letta", "default:", ""),
		"letta option":   sessionOf("letta", "default:-x", ""),
		"reported path":  {Source: "qcrew:claude", Agent: "claude", Resume: []string{"/bin/claude"}},
		"reported quote": {Source: "qcrew:claude", Agent: "claude", Resume: []string{"claude", "it's"}},
	} {
		if got := ResumeCommand(s, "linux"); got != nil {
			t.Errorf("%s: %q", name, got)
		}
	}
	reported := sessionOf("claude", "s", "")
	reported.Resume = []string{"my-claude", "--continue"}
	if got := ResumeCommand(reported, "linux"); !slices.Equal(got, reported.Resume) {
		t.Errorf("reported: %q", got)
	}
}
