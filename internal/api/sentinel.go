package api

// The methods of Sentinel work on the machine of the server, where the agents are.
const (
	MethodSentinelStatus  = "sentinel.status"  // -, Sentinel
	MethodSentinelPreview = "sentinel.preview" // SentinelPlan, IntegrationFiles
	MethodSentinelEnable  = "sentinel.enable"  // -, IntegrationFiles
	MethodSentinelDisable = "sentinel.disable" // -, IntegrationFiles
)

// sentinel.node.download starts downloading Node.js, which only an explicit consent to its version allows, and
// sentinel.node.read follows it. The download goes on when its connection ends.
const (
	MethodSentinelNodeDownload = "sentinel.node.download" // SentinelNodeConsent, SentinelDownload
	MethodSentinelNodeRead     = "sentinel.node.read"     // -, SentinelDownload
)

// The rules on top of the built-in protection.
const (
	MethodSentinelRule = "sentinel.rule" // SentinelRuleSwitch, SentinelRulebook
	MethodSentinelHint = "sentinel.hint" // SentinelHint, SentinelHint
	MethodSentinelCopy = "sentinel.copy" // -, SentinelRulebook
)

// SentinelRules are the rulebooks of Sentinel.
type SentinelRules struct {
	Hint  string             `json:"hint"`  // what an agent reads when a test run is refused
	Tests SentinelRulebook   `json:"tests"` // the rulebook of Crew that refuses test runs
	Own   []SentinelRulebook `json:"own,omitempty"`
	// Problem says why none of the rulebooks is active.
	Problem string `json:"problem,omitempty"`
}

// SentinelRulebook is one rulebook. Problem says why it is not taken, or why that is unknown.
type SentinelRulebook struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	On      bool   `json:"on,omitempty"`
	Problem string `json:"problem,omitempty"`
	Note    string `json:"note,omitempty"` // what to know about a valid one
}

// SentinelRuleSwitch switches one rulebook on or off.
type SentinelRuleSwitch struct {
	Name string `json:"name"`
	On   bool   `json:"on,omitempty"`
}

// SentinelHint is what an agent reads when a test run is refused; empty asks for the default.
type SentinelHint struct {
	Hint string `json:"hint,omitempty"`
}

// Sentinel is how the protection against dangerous commands stands.
type Sentinel struct {
	Enabled bool            `json:"enabled"`
	Problem string          `json:"problem,omitempty"` // the switch cannot be read
	Node    SentinelNode    `json:"node"`
	Agents  []SentinelAgent `json:"agents"`
	Rules   SentinelRules   `json:"rules"`
}

// SentinelNode is the Node.js that runs the check.
type SentinelNode struct {
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
	Problem string `json:"problem,omitempty"` // why it cannot be used
	Own     bool   `json:"own,omitempty"`     // Crew downloaded it
	// Release is what Crew can download, nil if it has nothing for the system.
	Release *SentinelRelease `json:"release,omitempty"`
	// Download is the download that runs, or the last one if it failed.
	Download *SentinelDownload `json:"download,omitempty"`
}

// SentinelRelease is the Node.js that Crew can download.
type SentinelRelease struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Size    int64  `json:"size"`
	Dir     string `json:"dir"`
}

// Megabytes rounds a size in bytes, as questions and progress show it.
func Megabytes(size int64) int64 { return (size + 500_000) / 1_000_000 }

// SentinelNodeConsent is the yes to the download of one version.
type SentinelNodeConsent struct {
	Version string `json:"version"`
}

// SentinelDownload is how a download stands. Total is -1 while unknown.
type SentinelDownload struct {
	Running bool   `json:"running,omitempty"`
	Done    int64  `json:"done,omitempty"`
	Total   int64  `json:"total,omitempty"`
	Problem string `json:"problem,omitempty"` // why it failed
}

// SentinelAgent is an agent that Sentinel can protect.
type SentinelAgent struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Found     bool   `json:"found"`
	Protected bool   `json:"protected"`
	Hook      string `json:"hook"`
	Reason    string `json:"reason,omitempty"` // why it is not protected
	// Unknown says that Crew cannot tell whether the agent runs its hook.
	Unknown bool   `json:"unknown,omitempty"`
	Note    string `json:"note,omitempty"` // what to know about this agent
}

// SentinelPlan asks for what switching would change.
type SentinelPlan struct {
	Off bool `json:"off,omitempty"`
}
