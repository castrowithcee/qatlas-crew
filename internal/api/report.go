package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// MethodPaneReportAgent takes what the integration of an agent reports from a
// hook in the agent's pane. A report that does not fit the pane is dropped
// without an error: it names another agent than the one in the pane, is older
// than one before, or comes with another session for a start that may not
// replace the one of the pane.
const MethodPaneReportAgent = "pane.report_agent" // PaneReportAgent, -

// PaneReportAgent is a report of an integration.
type PaneReportAgent struct {
	Pane        state.ID `json:"pane"`
	Source      string   `json:"source"`
	Agent       string   `json:"agent_name"`
	Seq         uint64   `json:"seq"`
	SessionID   string   `json:"session_id,omitempty"`
	SessionPath string   `json:"session_path,omitempty"`
	Start       string   `json:"start,omitempty"`
	State       string   `json:"state,omitempty"`
	Resume      []string `json:"resume,omitempty"`
}

// MethodPaneClearAgentAuthority forgets what an integration reported about the
// agent of a pane, so that the screen decides again. MethodPaneReleaseAgent is
// the same for the agent that gives up the pane.
const (
	MethodPaneClearAgentAuthority = "pane.clear_agent_authority" // PaneClearAgent, -
	MethodPaneReleaseAgent        = "pane.release_agent"         // PaneReleaseAgent, -
)

// PaneClearAgent names what to forget.
type PaneClearAgent struct {
	Pane   state.ID `json:"pane"`
	Source string   `json:"source,omitempty"`
	Seq    uint64   `json:"seq,omitempty"`
}

// PaneReleaseAgent says which agent gives up the pane.
type PaneReleaseAgent struct {
	Pane   state.ID `json:"pane"`
	Source string   `json:"source"`
	Agent  string   `json:"agent_name"`
	Seq    uint64   `json:"seq,omitempty"`
}
