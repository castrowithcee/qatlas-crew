package api

import "github.com/castrowithcee/qatlas-crew/internal/proto"

// ViewNeed says whose view a method works on.
type ViewNeed string

// The needs of a method.
const (
	NoView  ViewNeed = ""
	OwnView ViewNeed = "own" // the connection has to be attached
	AnyView ViewNeed = "any" // the caller's view, without one that of the client that acted last
)

// Kind is what the ID argument of a command names.
type Kind string

// The kinds of IDs.
const (
	KindSpace Kind = "space"
	KindTab   Kind = "tab"
	KindPane  Kind = "pane"
)

// Method describes a method of the server. Args and Result are zero values of
// their types, nil for none. A new method needs one entry here, and fieldDocs
// entries for fields that are new.
type Method struct {
	Name    string
	Summary string
	Args    any
	Result  any
	View    ViewNeed
	Command *Command // nil without a command of qcrew
}

// Command is the command of a method. The field IDField of the arguments is its
// positional argument. A field "command" takes what follows "--". All other
// fields become flags named after them, with dashes for underscores.
type Command struct {
	Path     string // such as "pane split"
	Target   Kind   // empty without IDField
	IDField  string // JSON name
	Explicit bool   // the target has no default, for commands that destroy
	Required []string
	Choices  map[string][]string // allowed values of string fields
	Example  string
}

var sides = map[string][]string{"direction": {Left, Right, Up, Down}}

// Methods lists every method of the server.
var Methods = []Method{
	{Name: MethodServerStop, Summary: "Stop the server with all its programs"},
	{Name: MethodStateGet, Summary: "Read the spaces, tabs and panes of the session", Result: State{}},
	{Name: MethodClientAttach, Summary: "Give the connection a view of its own, with screens and events",
		Args: Size{}, Result: State{}},
	{Name: MethodClientResize, Summary: "Change the size of the view", Args: Size{}, View: OwnView},
	{Name: proto.MethodScreenResync, Summary: "Ask for the full screen of a pane", Args: Target{}, View: OwnView},
	{Name: MethodSpaceCreate, Summary: "Create a space with one tab and pane", Args: SpaceCreate{}, Result: Created{},
		Command: &Command{Path: "space create", Example: "qcrew space create --name build -- make watch"}},
	{Name: MethodSpaceClose, Summary: "Close a space and end its programs", Args: Target{},
		Command: &Command{Path: "space close", Target: KindSpace, IDField: "id", Explicit: true,
			Example: "qcrew space close w2"}},
	{Name: MethodSpaceSelect, Summary: "Show a space in the view", Args: Target{}, View: AnyView,
		Command: &Command{Path: "space focus", Target: KindSpace, IDField: "id", Example: "qcrew space focus w2"}},
	{Name: MethodTabCreate, Summary: "Create a tab with one pane", Args: TabCreate{}, Result: Created{},
		Command: &Command{Path: "tab create", Target: KindSpace, IDField: "space",
			Example: "qcrew tab create w1 --name logs"}},
	{Name: MethodTabClose, Summary: "Close a tab and end its programs", Args: Target{},
		Command: &Command{Path: "tab close", Target: KindTab, IDField: "id", Explicit: true,
			Example: "qcrew tab close w1:t2"}},
	{Name: MethodTabSelect, Summary: "Show a tab in the view", Args: Target{}, View: AnyView,
		Command: &Command{Path: "tab focus", Target: KindTab, IDField: "id", Example: "qcrew tab focus w1:t2"}},
	{Name: MethodPaneSplit, Summary: "Add a pane next to another one", Args: PaneSplit{}, Result: Created{},
		Command: &Command{Path: "pane split", Target: KindPane, IDField: "pane", Required: []string{"direction"},
			Choices: sides, Example: "qcrew pane split w1:p1 --direction down -- htop"}},
	{Name: MethodPaneClose, Summary: "Close a pane and end its program", Args: Target{},
		Command: &Command{Path: "pane close", Target: KindPane, IDField: "id", Explicit: true,
			Example: "qcrew pane close w1:p2"}},
	{Name: MethodPaneFocus, Summary: "Focus a pane in the view", Args: Target{}, View: AnyView,
		Command: &Command{Path: "pane focus", Target: KindPane, IDField: "id", Example: "qcrew pane focus w1:p2"}},
	{Name: MethodPaneInput, Summary: "Send input to the program of a pane", Args: PaneInput{},
		Command: &Command{Path: "pane send", Target: KindPane, IDField: "pane",
			Example: "qcrew pane send w1:p2 'make test' --enter"}},
	{Name: MethodPaneRead, Summary: "Read the text of a pane", Args: PaneRead{}, Result: PaneText{},
		Command: &Command{Path: "pane read", Target: KindPane, IDField: "pane",
			Choices: map[string][]string{"source": {SourceScreen, SourceHistory}},
			Example: "qcrew pane read w1:p2 --source history --lines 100"}},
	{Name: MethodPaneWait, Summary: "Wait for a line of output", Args: PaneWait{}, Result: PaneMatch{},
		Command: &Command{Path: "pane wait", Target: KindPane, IDField: "pane",
			Example: "qcrew pane wait w1:p2 --regex 'PASS|FAIL' --timeout 5m"}},
	{Name: MethodEventsSubscribe, Summary: "Receive the events of the session", Args: EventsSubscribe{},
		Result: Subscribed{}, Command: &Command{Path: "events", Example: "qcrew events --after 120"}},
	{Name: MethodSpaceRename, Summary: "Rename a space", Args: Rename{}},
	{Name: MethodSpaceMove, Summary: "Move a space to a position in the list", Args: SpaceMove{}},
	{Name: MethodTabRename, Summary: "Rename a tab", Args: Rename{}},
	{Name: MethodTabMove, Summary: "Move a tab to a position, in its space or another one", Args: TabMove{}},
	{Name: MethodPaneFocusDirection, Summary: "Focus the pane next to another one", Args: PaneDirection{},
		Result: Target{}, View: AnyView},
	{Name: MethodPaneRename, Summary: "Name a pane, empty for no name", Args: Rename{}},
	{Name: MethodPaneSwap, Summary: "Swap a pane with another one of its tab", Args: PaneSwap{}},
	{Name: MethodPaneRatio, Summary: "Move the border on one side of a pane", Args: PaneRatio{}},
	{Name: MethodPaneZoom, Summary: "Zoom a pane to the whole tab, or back", Args: Target{}},
	{Name: MethodPaneKey, Summary: "Send key presses to a pane", Args: PaneKey{}},
	{Name: MethodPanePaste, Summary: "Paste text into a pane", Args: PanePaste{}},
	{Name: MethodPaneMouse, Summary: "Send a mouse event to a pane", Args: PaneMouse{}, Result: MouseResult{}},
	{Name: MethodPaneScroll, Summary: "Scroll the view of a pane by lines", Args: PaneScroll{}},
	{Name: MethodPaneScrollTo, Summary: "Scroll the view of a pane to an offset", Args: PaneScrollTo{}},
	{Name: MethodPaneSelectBegin, Summary: "Start a selection", Args: PaneSelectBegin{}, Result: Selected{}},
	{Name: MethodPaneSelectExtend, Summary: "Extend the selection", Args: PaneCell{}, Result: Selected{}},
	{Name: MethodPaneSelectWord, Summary: "Select a word", Args: PaneCell{}, Result: Selected{}},
	{Name: MethodPaneSelectClear, Summary: "Drop the selection", Args: Target{}},
	{Name: MethodPaneSelection, Summary: "Read the selected text", Args: Target{}, Result: SelectionText{}},
	{Name: MethodPaneLink, Summary: "Read the link at a cell", Args: PaneCell{}, Result: Link{}},
	{Name: MethodClientFocus, Summary: "Report whether the client's terminal has the focus",
		Args: ClientFocus{}, View: OwnView},
}
