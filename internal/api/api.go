// Package api names the methods and events between a client and a server and
// holds the plain data types of their arguments and results. Both sides use
// it, so that neither depends on the other. Requests and events travel as
// proto messages, screens as proto screen frames.
//
// A connection may call every method that needs no view right away. After
// MethodClientAttach it has a view of its own and also receives events and the
// screens of the panes in its active tab. In the background it gets only events,
// see MethodClientBackground.
package api

import (
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Methods. Next to each: arguments, result. A dash means none.
const (
	MethodServerStop = "server.stop" // -, -; the connection ends once everything has stopped
	// MethodServerHandover ends the server but not the programs. Like after a
	// stop, the connection ends once that is done.
	MethodServerHandover = "server.handover" // Handover, -

	MethodStateGet     = "state.get"     // -, State
	MethodClientAttach = "client.attach" // ClientAttach, State
	MethodClientResize = "client.resize" // Size, -
	MethodSpaceCreate  = "space.create"  // SpaceCreate, Created
	MethodSpaceClose   = "space.close"   // Target, -
	MethodSpaceSelect  = "space.select"  // Target, -
	MethodTabCreate    = "tab.create"    // TabCreate, Created
	MethodTabClose     = "tab.close"     // Target, -
	MethodTabSelect    = "tab.select"    // Target, -
	MethodPaneSplit    = "pane.split"    // PaneSplit, Created
	MethodCloseCheck   = "close.check"   // Target, CloseCheck
	MethodPaneClose    = "pane.close"    // Target, -
	MethodPaneFocus    = "pane.focus"    // Target, -
	MethodPaneInput    = "pane.input"    // PaneInput, -
	// proto.MethodScreenResync takes a Target and has no result.
)

// EventReset replaces events the server no longer has. The client reads the
// whole state again. All other events are the Ev constants of package state,
// with Event as their parameters.
const EventReset = "state.reset"

// EventHandover says that another server is about to take over the session. Its
// Event is empty, it is not part of the event log and only goes to clients with
// proto.CapHandover.
const EventHandover = proto.CapHandover

// Handover is how a server leaves its programs to another one. An older server
// ignores it.
type Handover struct {
	// KeepAll refuses if something would end that does not outlive the server: a
	// popup or a command in the background.
	KeepAll bool `json:"keep_all,omitempty"`
}

// Error codes of a failed request.
const (
	CodeNotFound      = "not_found"
	CodeInvalid       = "invalid"
	CodeUnknownMethod = "unknown_method"
	CodeNotAttached   = "not_attached"
	CodeInputFull     = "input_full"  // the program does not read, the input was dropped
	CodeNotRunning    = "not_running" // the pane has no program
	CodeStopping      = "stopping"
	CodeBusy          = "busy" // the server cannot leave now, something runs that would end with it
	CodeTooLarge      = "too_large"
	CodeInternal      = "internal"
)

// Size is the room a client has for a tab, in character cells.
type Size struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
	// Cell is the size of a cell in pixels, zero if the client does not know it.
	Cell state.Cell `json:"cell,omitempty,omitzero"`
	// OneTab says that the client shows only the active tab of the active stack,
	// as where there is no room for more. While its size counts, that is the size
	// of every tab.
	OneTab bool `json:"one_tab,omitempty"`
}

// ClientAttach is the room of a client and, from one with a person at it,
// what it knows about their surroundings.
type ClientAttach struct {
	Size
	Env *ClientEnv `json:"env,omitempty"` // unset to change nothing
	// Background starts the client in the background, see MethodClientBackground.
	Background bool `json:"background,omitempty"`
}

// ClientEnv holds the variables of the client that came to the foreground last,
// which connecting does. An empty one is one the client lacks.
type ClientEnv struct {
	SSHAuthSock    string `json:"ssh_auth_sock,omitempty"` // socket of the SSH agent
	Display        string `json:"display,omitempty"`
	WaylandDisplay string `json:"wayland_display,omitempty"`
}

// Target names the space, tab or pane a method acts on.
type Target struct {
	ID state.ID `json:"id"`
}

// Launch describes the program of a new pane. Paths mean the server's machine.
type Launch struct {
	Command []string `json:"command,omitempty"` // empty for the default shell
	Dir     string   `json:"dir,omitempty"`     // absolute; empty as the setting new_cwd says
	Env     []string `json:"env,omitempty"`     // KEY=value entries on top of the default environment
}

// SpaceCreate adds a space with one tab and one pane. Without a directory
// new_cwd says where it starts: by default in that of the pane used last.
type SpaceCreate struct {
	Name string `json:"name,omitempty"`
	// AutoName makes the space follow its folder, Name is then only for a
	// server that does not know this. Without Name a space does so anyway.
	AutoName bool `json:"auto_name,omitempty"`
	// Focus shows the new pane to the calling client, without a view of its own
	// to the client in the foreground that acted last.
	Focus bool `json:"focus,omitempty"`
	Launch
}

// TabCreate adds a tab with one pane to a space, without one to the space used
// last. Without a directory new_cwd says where it starts: by default in that of
// the pane used last in the space.
type TabCreate struct {
	Space state.ID `json:"space,omitempty"`
	Name  string   `json:"name,omitempty"`
	Focus bool     `json:"focus,omitempty"` // as in SpaceCreate
	// Group puts the tab into a worktree group of the space, and it starts in the folder of that worktree.
	Group state.ID `json:"group,omitempty"`
	// Stack puts the tab into this stack of the space, without one into the active one.
	Stack state.ID `json:"stack,omitempty"`
	Launch
}

// Sides of a pane for PaneSplit.
const (
	Left  = "left"
	Right = "right"
	Up    = "up"
	Down  = "down"
)

// PaneSplit adds a stack beside that of a pane, with one new tab and pane in the
// same worktree group. Without a directory new_cwd says
// where it starts: by default in that of the other one.
type PaneSplit struct {
	Pane      state.ID `json:"pane"`
	Direction string   `json:"direction"`       // side of the new stack
	Ratio     float64  `json:"ratio,omitempty"` // share of the new stack, 0 for half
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
	View   *View          `json:"view,omitempty"` // only for a client in the foreground
	// AgentStatus holds the most urgent status of the agents in each space and
	// tab that has any.
	AgentStatus map[state.ID]string `json:"agent_status"`
	// SpaceTokens are the named values reported for spaces.
	SpaceTokens map[state.ID]map[string]string `json:"space_tokens,omitempty"`
	// Git holds the spaces whose directory is in a repository.
	Git map[state.ID]Git `json:"git,omitempty"`
	// Folders holds the spaces whose directory is in no repository but has
	// some in it.
	Folders map[state.ID]GitFolder `json:"folders,omitempty"`
	// PaneGit is that of the focused pane, only for a client in the foreground and
	// once the server has looked.
	PaneGit *PaneGit `json:"pane_git,omitempty"`
	// Notice tells people about trouble with the saved session, if there is
	// any. It names files and must be treated as untrusted.
	Notice string `json:"notice,omitempty"`
	// WindowTitle wins over the configured title of the client's window.
	WindowTitle string `json:"window_title,omitempty"`
	// Framing is how the server frames panes, by which their programs have their size.
	Framing state.Framing `json:"framing,omitempty,omitzero"`
}

// View is what the calling client looks at. The IDs are empty while there is
// no space.
type View struct {
	Client state.ClientID `json:"client"`
	Space  state.ID       `json:"space,omitempty"`
	Tab    state.ID       `json:"tab,omitempty"`
	Pane   state.ID       `json:"pane,omitempty"` // focused, see state.Tab.Terminal: that of a mirror is in another space
	// Terminal is set in place of Pane: the pane used last in the space, if it has any.
	Terminal state.ID `json:"terminal,omitempty"`
	// Stack is the active stack, Tab is the active one of it. Active lists the
	// active tabs of all stacks of the space in their order. Shown lists those in
	// sight: all, or only Tab while one stack shows alone.
	Stack  state.ID   `json:"stack,omitempty"`
	Active []state.ID `json:"active,omitempty"`
	Shown  []state.ID `json:"shown,omitempty"`
}

// Status of the program in a pane. A pane closes when its program ends.
const (
	StatusStarting = "starting"
	StatusRunning  = "running"
	StatusFailed   = "failed" // could not start, see Pane.Error
)

// Status of an agent, the most urgent first: it needs an answer, has finished
// work that the client has not looked at, works, rests, or shows something
// that says nothing about it. Whether an agent is done depends on the client:
//
//   - A client sees an agent as done from the moment it comes to rest after
//     work until the client has its pane in view. If the pane is in view
//     already, the agent is idle right away.
//   - A client that attaches takes over what others have seen. It finds as done
//     what nobody has looked at.
//   - The same holds for a client that is not attached, such as a command. It
//     never counts as having looked.
const (
	AgentBlocked = "blocked"
	AgentDone    = "done"
	AgentWorking = "working"
	AgentIdle    = "idle"
	AgentUnknown = "unknown"
)

var urgency = map[string]int{AgentUnknown: 1, AgentIdle: 2, AgentWorking: 3, AgentDone: 4, AgentBlocked: 5}

// MoreUrgent returns the status of an agent that deserves attention first. An
// empty status stands for no agent.
func MoreUrgent(a, b string) string {
	if urgency[b] > urgency[a] {
		return b
	}
	return a
}

// Pane is what the server knows about a pane beyond its place in the layout.
// Title, Dir and Error come from programs and must be treated as untrusted.
type Pane struct {
	ID     state.ID `json:"id"`
	Status string   `json:"status"`
	Title  string   `json:"title,omitempty"`
	Dir    string   `json:"dir,omitempty"` // last reported, at first the one it started in
	Error  string   `json:"error,omitempty"`
	// Retry says that pane.retry may start the failed program again.
	Retry bool `json:"retry,omitempty"`
	// Agent is the id of the agent in the pane, such as "claude", or "agent"
	// for an unknown program that reports a status for itself. AgentStatus
	// belongs to it. Both are empty without an agent.
	Agent       string `json:"agent,omitempty"`
	AgentStatus string `json:"agent_status,omitempty"`
	// Program is the name of the program in front, such as "vim", as far as
	// the server has looked. It is untrusted.
	Program string `json:"program,omitempty"`
	// PassRight is set by pane.input.set.
	PassRight bool `json:"pass_right,omitempty"`
	// Reported is a pointer so that Pane stays comparable.
	Reported *Reported `json:"reported,omitempty"`
}

// Event holds the parameters of an event. Only the IDs that apply are set.
type Event struct {
	Space  state.ID       `json:"space,omitempty"`
	Tab    state.ID       `json:"tab,omitempty"`
	Stack  state.ID       `json:"stack,omitempty"`
	Pane   state.ID       `json:"pane,omitempty"`
	Group  state.ID       `json:"group,omitempty"`
	Client state.ClientID `json:"client,omitempty"`
	// Code is the exit status for pane.exited, 128 plus the signal number if a
	// signal ended the program.
	Code int `json:"code,omitempty"`
	// Text is the copied text for pane.clipboard, and State.Notice as it is now
	// for session.notice.
	Text string `json:"text,omitempty"`
	// Tokens are the named values of Space for space.metadata.
	Tokens map[string]string `json:"tokens,omitempty"`
	// View is that of the receiver as it is now, for client.view and client.focus
	// about itself.
	View *View `json:"view,omitempty"`
	// Info is the pane as it is now for pane.updated, unset if it is gone.
	Info *Pane `json:"info,omitempty"`
	// SpaceAgents and TabAgents are the most urgent status of the agents in
	// Space and Tab as they are now, empty without any.
	SpaceAgents string `json:"space_agents,omitempty"`
	TabAgents   string `json:"tab_agents,omitempty"`
	// Large says what client.large is about, in Space.
	Large *OverviewLargeNews `json:"large,omitempty"`
	// Told says what client.told is about.
	Told *LargeTold `json:"told,omitempty"`
	// Git is that of Space as it is now for space.git, unset if it has none.
	Git *Git `json:"git,omitempty"`
	// Folder is that of Space as it is now for space.git, unset if it has none.
	Folder *GitFolder `json:"folder,omitempty"`
	// PaneGit is State.PaneGit as it is now for client.git.
	PaneGit *PaneGit `json:"pane_git,omitempty"`
	// Notification is that of client.notification.
	Notification *Notification `json:"notification,omitempty"`
}
