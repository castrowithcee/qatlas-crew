package promptedit

import (
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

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

// ListOpen reports whether the screen of a supported agent shows something
// that Enter answers instead of sending the prompt.
func ListOpen(s vt.Screen, kind Kind) bool {
	f, err := parse(s, kind)
	return errors.Is(err, ErrQuestion) || err == nil && f.menu
}

// Asks reports whether the screen of a supported agent shows a question in
// place of its field. For other agents it reports false.
func Asks(s vt.Screen, kind Kind) bool {
	if !Supports(string(kind)) {
		return false
	}
	_, err := parse(s, kind)
	return errors.Is(err, ErrQuestion)
}
