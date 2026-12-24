package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods for commands and scripts, which need no view. Next to each:
// arguments, result.
const (
	MethodPaneRead = "pane.read" // PaneRead, PaneText
	// MethodPaneWait is answered when the wait ends. The connection stays
	// usable meanwhile: further requests are answered in any order. Closing it
	// ends the wait.
	MethodPaneWait = "pane.wait" // PaneWait, PaneMatch
	// MethodEventsSubscribe sends the events of the session to a client that
	// is not attached, without screens. EventReset tells it that events are
	// lost. A connection subscribes once and cannot attach afterwards.
	MethodEventsSubscribe = "events.subscribe" // EventsSubscribe, Subscribed
)

// Error codes of MethodPaneWait.
const (
	CodeTimeout   = "timeout"
	CodePaneEnded = "pane_ended" // the program ended or the pane was closed
)

// Sources of PaneRead.
const (
	SourceScreen  = "screen"  // the screen at the end of the output, however a client has scrolled
	SourceHistory = "history" // the scrollback and the screen
)

// PaneRead asks for the text of a pane.
type PaneRead struct {
	Pane   state.ID `json:"pane"`
	Source string   `json:"source,omitempty"` // SourceScreen if empty
	Lines  int      `json:"lines,omitempty"`  // only the last so many, 0 for all
	Unwrap bool     `json:"unwrap,omitempty"` // join lines the terminal wrapped
	Colors bool     `json:"colors,omitempty"` // keep StyleSequence
}

// PaneText is plain text without control characters except line breaks and
// tabs, and with PaneRead.Colors those of StyleSequence. It comes from a program and must be treated as untrusted.
type PaneText struct {
	Text string `json:"text"`
	// Truncated means the beginning was cut because the answer would be too
	// large.
	Truncated bool `json:"truncated,omitempty"`
	// Position is where the output stands now, for PaneWait.After.
	Position uint64 `json:"position"`
}

// PaneWait waits for a line of output that contains Text or matches Regex.
// Exactly one of the two is set.
//
// Without After the wait looks at everything printed since a command or script
// last sent input to the pane, or created it, and at lines of the screen that
// have changed since. Without either, the screen as it is counts too.
type PaneWait struct {
	Pane      state.ID `json:"pane"`
	Text      string   `json:"text,omitempty"`
	Regex     string   `json:"regex,omitempty"` // RE2
	After     *uint64  `json:"after,omitempty"`
	TimeoutMS int64    `json:"timeout_ms,omitempty"` // 0 for none
}

// PaneMatch ends a wait. Line is untrusted, as PaneText.
type PaneMatch struct {
	Matched bool   `json:"matched"`
	Line    string `json:"line,omitempty"`
	// Position is where to go on with PaneWait.After.
	Position uint64 `json:"position"`
	// Lost means output after the start of the wait was dropped before it
	// could be searched. Without a match in what is left the wait ends at once
	// with Matched unset.
	Lost bool `json:"lost,omitempty"`
}

// EventsSubscribe asks for events.
type EventsSubscribe struct {
	After *uint64 `json:"after,omitempty"` // events with a higher number, unset for new ones only
}

// Subscribed tells where the events start: all with a higher number follow.
type Subscribed struct {
	Seq uint64 `json:"seq"`
}
