package api

// The methods of Sentinel work on the machine of the server, where the agents are.
const (
	MethodSentinelStatus  = "sentinel.status"  // -, Sentinel
	MethodSentinelPreview = "sentinel.preview" // SentinelPlan, IntegrationFiles
	MethodSentinelEnable  = "sentinel.enable"  // -, IntegrationFiles
	MethodSentinelDisable = "sentinel.disable" // -, IntegrationFiles
)

// Sentinel is how the protection against dangerous commands stands.
type Sentinel struct {
	Enabled bool            `json:"enabled"`
	Problem string          `json:"problem,omitempty"` // the switch cannot be read
	Node    SentinelNode    `json:"node"`
	Agents  []SentinelAgent `json:"agents"`
}

// SentinelNode is the Node.js that runs the check.
type SentinelNode struct {
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
	Problem string `json:"problem,omitempty"` // why it cannot be used
}

// SentinelAgent is an agent that Sentinel can protect.
type SentinelAgent struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Found     bool   `json:"found"`
	Protected bool   `json:"protected"`
	Hook      string `json:"hook"`
	Reason    string `json:"reason,omitempty"` // why it is not protected
}

// SentinelPlan asks for what switching would change.
type SentinelPlan struct {
	Off bool `json:"off,omitempty"`
}
