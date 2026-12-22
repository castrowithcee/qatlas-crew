package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods to edit the prompt in the input field of an agent, so far of Claude
// Code. A client opens the prompt, lets the user edit it and writes it back.
// The prompt is never sent to the model. Both methods are answered when they
// are done, further requests meanwhile in any order. As long as one of them
// works, other input to the pane fails with CodePaneBusy. Between the two the
// pane is free, and PromptWrite fails if the field has changed.
const (
	MethodPromptOpen  = "prompt.open"  // PromptOpen, PromptOpened
	MethodPromptWrite = "prompt.write" // PromptWrite, PromptWritten
)

// Error codes about prompts.
const (
	CodeNoAgent = "no_agent" // the pane has no agent whose prompt can be edited
	// CodePromptRefused comes with a message for the user that says why. If a
	// text was to be written, the message of this and of every other error
	// also names the file the server keeps it in.
	CodePromptRefused = "prompt_refused"
	CodePaneBusy      = "pane_busy" // a prompt is read or written, the input was dropped
)

// PromptOpen asks for the prompt of the agent in a pane.
type PromptOpen struct {
	Pane state.ID `json:"pane"`
}

// PromptOpened is a complete prompt. It comes from a program and must be
// treated as untrusted.
type PromptOpened struct {
	Text  string `json:"text"`
	State string `json:"state"` // for PromptWrite
	// Unsure counts the places where a line break of the user would look the
	// same as one the agent made to fit its field. Text has none there.
	Unsure int `json:"unsure,omitempty"`
}

// PromptWrite replaces the prompt.
type PromptWrite struct {
	Pane  state.ID `json:"pane"`
	State string   `json:"state"`
	Text  string   `json:"text"`
}

// PromptWritten is the answer once the agent shows the text.
type PromptWritten struct {
	Unchanged bool `json:"unchanged,omitempty"` // the text is as it was opened, nothing was sent
}
