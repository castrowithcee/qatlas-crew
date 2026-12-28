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
	// EndsDetached says which of Detached closing ends by itself, "" for none.
	EndsDetached string `json:"ends_detached,omitempty"`
}

// The values of CloseCheck.EndsDetached.
const (
	// EndsAll is the case on Windows, where known services end too.
	EndsAll = "all"
	// EndsOthers is the case with the setting close_ends_leftovers: known services stay.
	EndsOthers = "others"
)

func init() {
	fieldDocs["api.CloseCheck.programs"] = "what runs, at most one program or agent per pane, untrusted"
	fieldDocs["api.CloseCheck.unknown"] = "it cannot be told whether something runs in one of the panes"
	fieldDocs["api.CloseCheck.detached"] = "processes that detached from the panes, known services marked as such"
	fieldDocs["api.CloseCheck.ends_detached"] = "which of detached closing ends by itself: all, or all but known services; empty for none"
}
