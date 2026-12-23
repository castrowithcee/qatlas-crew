package promptedit

// Kind is the agent whose input field is read, by the id it has in the
// detection.
type Kind string

// The agents whose input field is known.
const (
	Claude Kind = "claude"
	Codex  Kind = "codex"
)

// Supports reports whether the prompt of an agent can be edited.
func Supports(agent string) bool { return Kind(agent) == Claude || Kind(agent) == Codex }
