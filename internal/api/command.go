package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

const (
	// MethodCommandRun runs a line of shell text in the folder of a pane: in
	// the background, in a new pane or in a popup of the client. A popup is a
	// terminal of this client only. It takes the pane methods for input and
	// screen, is no part of the session and ends with its program or client.
	MethodCommandRun  = "command.run"  // CommandRun, CommandStarted
	MethodPopupResize = "popup.resize" // PopupSize, -
	MethodPopupClose  = "popup.close"  // Target, -
)

// EventCommandEnded tells the client that ran a command that its popup has
// closed (Event.Pane), or that a background command failed (Event.Code, with
// the label in Event.Text). It is not part of the event log, like
// EventClipboard.
const EventCommandEnded = "command.ended"

// The values of CommandRun.Type.
const (
	CommandBackground = "shell"
	CommandInPane     = "pane"
	CommandInPopup    = "popup"
)

// CommandRun asks to run a command. Cols and Rows are the room of a popup.
type CommandRun struct {
	Pane    state.ID `json:"pane"`
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Label   string   `json:"label,omitempty"`
	Cols    int      `json:"cols,omitempty"`
	Rows    int      `json:"rows,omitempty"`
}

// CommandStarted names the new pane or popup, empty in the background.
type CommandStarted struct {
	Pane state.ID `json:"pane,omitempty"`
}

// PopupSize changes the room of a popup.
type PopupSize struct {
	Pane state.ID `json:"pane"`
	Cols int      `json:"cols"`
	Rows int      `json:"rows"`
}
