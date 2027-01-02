package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods to edit the prompt in the input field of an agent. A client opens the
// prompt, lets the user edit it and writes it back. The fields of Claude Code
// and Codex are read and replaced. For every other agent and after a failed
// read, PromptInsert pastes new text instead.
// Only PromptSend sends the prompt to the model. The methods are answered when
// they are done, further requests meanwhile in any order. As long as one of them
// works, other input to the pane fails with CodePaneBusy. In between the pane
// is free, and PromptWrite fails if the field has changed. A message that the
// server sends by itself makes way for all of them and for input, or they wait a
// moment for its end, see MethodPromptDrafts.
//
// PromptInsert pastes at the cursor in one paste and keeps what the field holds.
// Text with a line break is refused if the program does not take bracketed
// pastes.
//
// PromptSend writes like PromptWrite, or pastes like PromptInsert if it has no
// state, and then sends the prompt off with Enter. While the agent asks
// something it touches nothing.
const (
	MethodPromptOpen  = "prompt.open"  // PromptOpen, PromptOpened
	MethodPromptWrite = "prompt.write" // PromptWrite, PromptWritten
	// PromptInsert, no result.
	MethodPromptInsert = "prompt.insert"
	// PromptSend, no result.
	MethodPromptSend = "prompt.send"
)

// PromptFolded is the message of a prompt_refused error for a block whose text
// is not known.
const PromptFolded = "a folded text or an image in the prompt cannot be shown here. " +
	"To edit a text, delete its block in the agent and paste the text again"

// Error codes about prompts.
const (
	CodeNoAgent = "no_agent" // the pane has no agent whose prompt can be edited
	// CodePromptRefused comes with a message for the user that says why. If a
	// text was to be written, the message of this and of every other error
	// also names the file the server keeps it in.
	CodePromptRefused = "prompt_refused"
	// CodePromptUnsent comes with a message like CodePromptRefused. The text
	// has reached the input field, but Enter was not pressed: do not paste it
	// again.
	CodePromptUnsent = "prompt_unsent"
	// CodePaneBusy says that a prompt is read or written, so the input was
	// dropped, or for MethodAgentStart that no shell waits for a command.
	CodePaneBusy = "pane_busy"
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
	// Insert is set if the field of this agent cannot be read. Text and State
	// are empty then, and PromptInsert takes the new text.
	Insert bool `json:"insert,omitempty"`
}

// PromptSend sends the text off as the prompt.
type PromptSend struct {
	Pane  state.ID `json:"pane"`
	State string   `json:"state,omitempty"` // of PromptOpened, empty to paste at the cursor
	Text  string   `json:"text"`
}

// PromptInsert pastes text into the input field without sending it.
type PromptInsert struct {
	Pane state.ID `json:"pane"`
	Text string   `json:"text"`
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

// MethodPromptDrafts says for which panes the client holds text in an editor of its own, shown or not. The client sends
// it after every connect, also with no panes, and whenever that changes. While an attached client has not said it, or
// has text for an agent, the server sends that agent nothing by itself. A server without proto.CapLargeTell lacks it.
const MethodPromptDrafts = "prompt.drafts" // PromptDrafts, no result

// PromptDrafts are all panes for which the client holds text. They replace those named before.
type PromptDrafts struct {
	// Client names the one who has the text, the same after a new connection. Text that was there when a connection
	// ended counts until its owner says otherwise or the agent is gone.
	Client string `json:"client"`
	// Before are the names of clients whose text this one has taken over.
	Before []string   `json:"before,omitempty"`
	Panes  []state.ID `json:"panes,omitempty"`
}
