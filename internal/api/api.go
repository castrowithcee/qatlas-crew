// Package api names the methods and events between a client and a server and
// holds the plain data types of their arguments and results. Both sides use
// it, so that neither depends on the other. Requests and events travel as
// proto messages, screens as proto screen frames.
//
// A connection may call every method that needs no view right away. After
// MethodClientAttach it has a view of its own and also receives events and the
// screens of the panes in its active tab.
package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods. Next to each: arguments, result. A dash means none.
const (
	MethodServerStop   = "server.stop"   // -, -; the connection ends once everything has stopped
	MethodStateGet     = "state.get"     // -, State
	MethodClientAttach = "client.attach" // Size, State
	MethodClientResize = "client.resize" // Size, -
	MethodSpaceCreate  = "space.create"  // SpaceCreate, Created
	MethodSpaceClose   = "space.close"   // Target, -
	MethodSpaceSelect  = "space.select"  // Target, -
	MethodTabCreate    = "tab.create"    // TabCreate, Created
	MethodTabClose     = "tab.close"     // Target, -
	MethodTabSelect    = "tab.select"    // Target, -
	MethodPaneSplit    = "pane.split"    // PaneSplit, Created
	MethodPaneClose    = "pane.close"    // Target, -
	MethodPaneFocus    = "pane.focus"    // Target, -
	MethodPaneInput    = "pane.input"    // PaneInput, -
	// proto.MethodScreenResync takes a Target and has no result.
)

// EventReset replaces events the server no longer has. The client reads the
// whole state again. All other events are the Ev constants of package state,
// with Event as their parameters.
const EventReset = "state.reset"

// Error codes of a failed request.
const (
	CodeNotFound      = "not_found"
	CodeInvalid       = "invalid"
	CodeUnknownMethod = "unknown_method"
	CodeNotAttached   = "not_attached"
	CodeInputFull     = "input_full"  // the program does not read, the input was dropped
	CodeNotRunning    = "not_running" // the pane has no program
	CodeStopping      = "stopping"
	CodeTooLarge      = "too_large"
	CodeInternal      = "internal"
)

// Size is the room a client has for a tab, in character cells.
type Size struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

// Target names the space, tab or pane a method acts on.
type Target struct {
	ID state.ID `json:"id"`
}

// Launch describes the program of a new pane. Paths mean the server's machine.
type Launch struct {
	Command []string `json:"command,omitempty"` // empty for the default shell
	Dir     string   `json:"dir,omitempty"`     // absolute; empty for the server's, or as TabCreate and PaneSplit say
	Env     []string `json:"env,omitempty"`     // KEY=value entries on top of the default environment
}

// SpaceCreate adds a space with one tab and one pane.
type SpaceCreate struct {
	Name string `json:"name,omitempty"`
	// Focus shows the new pane to the calling client, which must be attached.
	Focus bool `json:"focus,omitempty"`
	Launch
}

// TabCreate adds a tab with one pane to a space. Without a directory it starts
// in that of the pane the calling client has focused.
type TabCreate struct {
	Space state.ID `json:"space"`
	Name  string   `json:"name,omitempty"`
	Focus bool     `json:"focus,omitempty"` // as in SpaceCreate
	Launch
}

// Sides of a pane for PaneSplit.
const (
	Left  = "left"
	Right = "right"
	Up    = "up"
	Down  = "down"
)

// PaneSplit adds a pane next to another one. Without a directory it starts in
// that of the other one.
type PaneSplit struct {
	Pane      state.ID `json:"pane"`
	Direction string   `json:"direction"`       // side of the new pane
	Ratio     float64  `json:"ratio,omitempty"` // share of the new pane, 0 for half
	Focus     bool     `json:"focus,omitempty"` // as in SpaceCreate
	Launch
}

// Created names what a method created and where.
type Created struct {
	Space state.ID `json:"space"`
	Tab   state.ID `json:"tab"`
	Pane  state.ID `json:"pane"`
}

// PaneInput sends bytes to the program of a pane.
type PaneInput struct {
	Pane state.ID `json:"pane"`
	Data []byte   `json:"data"`
}

// State is everything a client needs to draw, apart from the screens. Events
// with a number above Seq happened after it. Closing a space, tab or pane and
// creating the first space also move the views of the clients concerned.
type State struct {
	Seq    uint64         `json:"seq"`
	Spaces []*state.Space `json:"spaces"`
	Panes  []Pane         `json:"panes"`
	View   *View          `json:"view,omitempty"` // only for an attached client
}

// View is what the calling client looks at. The IDs are empty while there is
// no space.
type View struct {
	Client state.ClientID `json:"client"`
	Space  state.ID       `json:"space,omitempty"`
	Tab    state.ID       `json:"tab,omitempty"`
	Pane   state.ID       `json:"pane,omitempty"` // focused
}

// Status of the program in a pane. A pane closes when its program ends.
const (
	StatusStarting = "starting"
	StatusRunning  = "running"
	StatusFailed   = "failed" // could not start, see Pane.Error
)

// Pane is what the server knows about a pane beyond its place in the layout.
// Title, Dir and Error come from programs and must be treated as untrusted.
type Pane struct {
	ID     state.ID `json:"id"`
	Status string   `json:"status"`
	Title  string   `json:"title,omitempty"`
	Dir    string   `json:"dir,omitempty"` // last reported, at first the one it started in
	Error  string   `json:"error,omitempty"`
}

// Event holds the parameters of an event. Only the IDs that apply are set.
type Event struct {
	Space  state.ID       `json:"space,omitempty"`
	Tab    state.ID       `json:"tab,omitempty"`
	Pane   state.ID       `json:"pane,omitempty"`
	Group  state.ID       `json:"group,omitempty"`
	Client state.ClientID `json:"client,omitempty"`
	// Code is the exit status for pane.exited, 128 plus the signal number if a
	// signal ended the program.
	Code int `json:"code,omitempty"`
	// Text is the copied text for pane.clipboard.
	Text string `json:"text,omitempty"`
	// Info is the pane as it is now for pane.updated, unset if it is gone.
	Info *Pane `json:"info,omitempty"`
}
