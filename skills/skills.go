// Package skills holds the instructions for agents that come with qcrew.
package skills

import _ "embed"

// Qcrew tells an agent how to control qcrew from inside a pane.
//
//go:embed qcrew/SKILL.md
var Qcrew string
