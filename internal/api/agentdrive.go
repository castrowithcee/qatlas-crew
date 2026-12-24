package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods that name agents, start them and give them work. They are answered
// when they are done, like MethodPaneWait.
const (
	MethodAgentRename = "agent.rename" // AgentRename, AgentInfo
	// MethodAgentStart types the command of an agent into the shell of a pane
	// and waits until the agent is ready for a prompt.
	MethodAgentStart = "agent.start" // AgentStart, AgentInfo
	// MethodAgentPrompt pastes a prompt into the input field of an agent and
	// sends it off. An agent at work gets it too. A blocked one gets nothing.
	MethodAgentPrompt = "agent.prompt" // AgentPrompt, AgentInfo
)

// Error codes of these methods, besides those of the methods on agents and
// prompts.
const (
	CodeNameTaken     = "name_taken"      // another agent of the session has the name
	CodeAgentBlocked  = "agent_blocked"   // the agent asks something, which only an answer ends
	CodeAgentNotReady = "agent_not_ready" // it is starting, or another program is in front of it
	CodeAgentKind     = "agent_kind"      // another agent than the wanted one has started
	CodePromptStalled = "prompt_stalled"  // the agent did not react to the prompt
)

// AgentRename names an agent.
type AgentRename struct {
	Target string `json:"target"`
	Name   string `json:"name,omitempty"` // empty for no name
}

// AgentStart starts an agent in a pane whose shell waits for a command.
type AgentStart struct {
	Name string   `json:"name"`
	Kind string   `json:"kind"` // id of the agent, such as claude
	Pane state.ID `json:"pane"`
	Args []string `json:"args,omitempty"` // of the agent, without control characters
	// TimeoutMS bounds the wait for the agent, 30 seconds without it and at
	// most five minutes. After it the name is free again.
	TimeoutMS int64 `json:"timeout_ms,omitempty"`
}

// AgentPrompt gives an agent a prompt. With Wait the answer comes once the
// agent has reacted to it and then has one of the statuses in Until, without
// any AgentIdle, AgentDone or AgentBlocked. Turns are not told apart: with an
// agent at work it can be the end of what it did before.
type AgentPrompt struct {
	Target    string   `json:"target"`
	Text      string   `json:"text"`
	Wait      bool     `json:"wait,omitempty"`
	Until     []string `json:"until,omitempty"`      // only with Wait
	TimeoutMS int64    `json:"timeout_ms,omitempty"` // only with Wait, 0 to wait without limit
}
