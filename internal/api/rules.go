package api

// Methods on the detection rules of the agents.
const (
	MethodAgentRules       = "agent.rules"        // -, AgentRules
	MethodAgentReloadRules = "agent.reload_rules" // -, AgentRules
)

// AgentRules are the detection rules in use.
type AgentRules struct {
	Rules []AgentRule `json:"rules"`
}

// AgentRule says which rules are in use for an agent. Path and Warning name
// files of the user and can quote them.
type AgentRule struct {
	Agent   string `json:"agent"`
	Source  string `json:"source"` // bundled, downloaded or override
	Version string `json:"version,omitempty"`
	Path    string `json:"path,omitempty"`
	Warning string `json:"warning,omitempty"`
}
