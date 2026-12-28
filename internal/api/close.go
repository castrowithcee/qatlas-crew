package api

// CloseCheck is what closing a tab or a pane would end. A shell that waits for
// a command does not count.
type CloseCheck struct {
	// Programs names what runs, at most one per pane. The names are untrusted.
	Programs []string `json:"programs,omitempty"`
	// Unknown means that for a pane it cannot be told whether something runs.
	Unknown bool `json:"unknown,omitempty"`
	// Detached are processes that left the terminals, which Programs does not
	// name. Empty if the search failed.
	Detached []Leftover `json:"detached,omitempty"`
}

func init() {
	fieldDocs["api.CloseCheck.programs"] = "what runs, at most one program or agent per pane, untrusted"
	fieldDocs["api.CloseCheck.unknown"] = "it cannot be told whether something runs in one of the panes"
	fieldDocs["api.CloseCheck.detached"] = "processes that detached from the panes, known services marked as such"
}
