package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Scripts say things about a pane or a space of their own, such as a title or a
// named value. All of it is foreign text: the server drops control characters
// and cuts it. Reports are per source. A report with a number that is not higher
// than the last one of its source is dropped, and a time to live removes what
// the report set once it passes.
const (
	MethodPaneReportMetadata  = "pane.report_metadata"  // PaneReportMetadata, -
	MethodSpaceReportMetadata = "space.report_metadata" // SpaceReportMetadata, -
)

// PaneReportMetadata sets or clears what a script says about a pane.
type PaneReportMetadata struct {
	Pane   state.ID `json:"pane"`
	Source string   `json:"source"`
	// Agent and AppliesToSource hide title, display agent and state labels
	// while the pane has another agent or session.
	Agent           string            `json:"agent_name,omitempty"`
	AppliesToSource string            `json:"applies_to_source,omitempty"`
	Title           string            `json:"title,omitempty"`
	DisplayAgent    string            `json:"display_agent,omitempty"`
	StateLabels     map[string]string `json:"state_labels,omitempty"`
	// Tokens sets named values; null or blank removes one.
	Tokens            map[string]*string `json:"tokens,omitempty"`
	ClearTitle        bool               `json:"clear_title,omitempty"`
	ClearDisplayAgent bool               `json:"clear_display_agent,omitempty"`
	ClearStateLabels  bool               `json:"clear_state_labels,omitempty"`
	Seq               *uint64            `json:"seq,omitempty"`
	TTL               *uint64            `json:"ttl_ms,omitempty"`
}

// SpaceReportMetadata sets or clears named values of a space.
type SpaceReportMetadata struct {
	Space  state.ID           `json:"space"`
	Source string             `json:"source"`
	Tokens map[string]*string `json:"tokens"`
	Seq    *uint64            `json:"seq,omitempty"`
	TTL    *uint64            `json:"ttl_ms,omitempty"`
}

// Reported is what scripts say about a pane and what counts right now.
type Reported struct {
	Title        string            `json:"title,omitempty"`
	DisplayAgent string            `json:"display_agent,omitempty"`
	StateLabels  map[string]string `json:"state_labels,omitempty"`
	Tokens       map[string]string `json:"tokens,omitempty"`
}
