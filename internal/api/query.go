package api

import (
	"regexp"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Methods that ask about panes and wait for events, for commands and scripts.
// Next to each: arguments, result.
const (
	// MethodPaneNeighbor names the pane next to another one, none at an edge.
	MethodPaneNeighbor = "pane.neighbor" // PaneDirection, Neighbor
	// MethodPaneEdges tells on which sides a pane reaches the edge of its tab.
	MethodPaneEdges     = "pane.edges"     // Target, Edges
	MethodPaneProcesses = "pane.processes" // Target, Processes
	// MethodEventsWait is answered like MethodPaneWait, with the first event
	// that matches, or with EventReset if events were lost.
	MethodEventsWait = "events.wait" // EventsWait, EventMatch
)

// Modes of PaneZoom.
const (
	ZoomToggle = "toggle"
	ZoomOn     = "on"
	ZoomOff    = "off"
)

// PaneZoom zooms a pane to its whole tab. ZoomOff ends the zoom of the tab of
// the pane, whichever pane fills it.
type PaneZoom struct {
	ID   state.ID `json:"id"`
	Mode string   `json:"mode,omitempty"` // ZoomToggle if empty
}

// StyleSequence matches the escape sequences for colors and text styles, the
// only ones PaneText holds, and only if PaneRead.Colors is set.
var StyleSequence = regexp.MustCompile("\x1b\\[[0-9;:]*m")

// Neighbor is the pane on one side of another one, empty at an edge.
type Neighbor struct {
	Pane state.ID `json:"pane"`
}

// Edges says on which sides a pane reaches the edge of its tab, whether or not
// a pane is zoomed.
type Edges struct {
	Left  bool `json:"left"`
	Right bool `json:"right"`
	Up    bool `json:"up"`
	Down  bool `json:"down"`
}

// Processes are the programs of a pane, as far as the system tells: both lists
// are empty if it does not.
type Processes struct {
	Foreground []Process `json:"foreground"` // parents first
	Background []Process `json:"background"`
}

// Process is one program. Name and Args are untrusted.
type Process struct {
	PID  int      `json:"pid,omitempty"`
	Name string   `json:"name"`
	Args []string `json:"args"`
	// Own is set for the program the pane was started with.
	Own bool `json:"own,omitempty"`
}

// EventsWait waits for an event of one kind. The IDs that are set must be
// those of the event.
type EventsWait struct {
	Event string   `json:"event"`
	Space state.ID `json:"space,omitempty"`
	Tab   state.ID `json:"tab,omitempty"`
	Pane  state.ID `json:"pane,omitempty"`
	// AgentStatus is for "pane.updated" of a Pane: wait until its agent has
	// this status. Without After a pane that has it already counts.
	AgentStatus string  `json:"agent_status,omitempty"`
	After       *uint64 `json:"after,omitempty"`      // as in EventsSubscribe
	TimeoutMS   int64   `json:"timeout_ms,omitempty"` // 0 for none
}

// EventMatch ends a wait for an event. Event is EventReset, without Data, if
// events after the start of the wait were lost.
type EventMatch struct {
	Seq   uint64 `json:"seq"`
	Event string `json:"event"`
	Data  Event  `json:"data"`
}
