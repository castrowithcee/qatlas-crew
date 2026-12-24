package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods on the agents in the panes. A target is the ID or short form of a
// pane with an agent, else the name of an agent, else the name of a pane with
// one, else the id of an agent, if only one pane has it.
const (
	MethodAgentList     = "agent.list"      // -, Agents
	MethodAgentGet      = "agent.get"       // AgentTarget, AgentInfo
	MethodAgentFocus    = "agent.focus"     // AgentTarget, AgentInfo
	MethodAgentRead     = "agent.read"      // AgentRead, PaneText
	MethodAgentSendKeys = "agent.send_keys" // AgentSendKeys, -
	// MethodAgentWait is answered when the wait ends, like MethodPaneWait.
	MethodAgentWait = "agent.wait" // AgentWait, AgentInfo
	// MethodAgentExplain returns what the detection rules look at, so that the
	// caller can tell which of them decides.
	MethodAgentExplain = "agent.explain" // AgentTarget, AgentDetection
)

// Error codes of the methods on agents, besides CodeNotFound and CodeTimeout.
const (
	CodeAmbiguous  = "ambiguous"   // a target that names several agents
	CodeAgentEnded = "agent_ended" // the agent of a wait is gone, or another one is there
)

// Sources of AgentRead.
const (
	AgentSourceVisible         = "visible"          // the screen at the end of the output
	AgentSourceRecent          = "recent"           // the last lines of scrollback and screen
	AgentSourceRecentUnwrapped = "recent-unwrapped" // the same with wrapped lines joined
	AgentSourceDetection       = "detection"        // what the detection rules look at
)

// AgentTarget names an agent.
type AgentTarget struct {
	Target string `json:"target"`
}

// AgentRead asks for the text of the pane of an agent.
type AgentRead struct {
	Target string `json:"target"`
	Source string `json:"source,omitempty"` // AgentSourceRecent if empty
	// Lines keeps only the last so many, at most 1000. Without it the recent
	// sources keep 80 and the others all of them.
	Lines int `json:"lines,omitempty"`
}

// AgentSendKeys sends keys to the program of an agent.
type AgentSendKeys struct {
	Target string `json:"target"`
	Keys   []Key  `json:"keys"`
}

// AgentWait waits until an agent has one of the statuses in Until, without
// any AgentIdle, AgentDone or AgentBlocked.
type AgentWait struct {
	Target    string   `json:"target"`
	Until     []string `json:"until,omitempty"`
	TimeoutMS int64    `json:"timeout_ms,omitempty"` // 0 to wait without limit
}

// AgentInfo is an agent and the pane it runs in. AgentName was given to the
// agent and ends with it, Name is that of the pane. Dir and Title come from programs and must be treated as untrusted.
type AgentInfo struct {
	Pane      state.ID `json:"pane"`
	Short     string   `json:"short"`
	Name      string   `json:"name,omitempty"`
	AgentName string   `json:"agent_name,omitempty"`
	Agent     string   `json:"agent"`
	Status    string   `json:"status"`
	Space     state.ID `json:"space"`
	Tab       state.ID `json:"tab"`
	Focused   bool     `json:"focused,omitempty"`
	Dir       string   `json:"dir,omitempty"`
	Title     string   `json:"title,omitempty"`
}

// Reasons why the screen of an agent says nothing about its status.
const (
	SkipSelfReport = "self_report"                   // the program reports it itself
	SkipHooks      = "full_lifecycle_hook_authority" // its integration reports every change
)

// AgentDetection is what the detection of an agent looks at. Screen, Title and
// Progress come from programs and must be treated as untrusted.
type AgentDetection struct {
	Agent    string `json:"agent"`
	State    string `json:"state"` // blocked, working, idle or unknown
	Screen   string `json:"screen"`
	Title    string `json:"title,omitempty"`
	Progress string `json:"progress,omitempty"`
	Skipped  string `json:"skipped,omitempty"` // a Skip reason, empty if the screen counts
}

// Agents are the agents of the session.
type Agents struct {
	Agents []AgentInfo `json:"agents"`
}
