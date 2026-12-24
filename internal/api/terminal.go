package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods on the terminal of a single pane, for a connection without a view.
// Opening one gives the connection the screens of that pane only. Observing
// changes nothing and takes no input. Attaching or controlling sets the size of
// the pane and writes to its program. Only one connection does so at a time,
// and the pane gets the size the other clients ask for back once it releases
// the pane or ends.
const (
	MethodTerminalObserve = "terminal.observe" // Target, -
	MethodTerminalAttach  = "terminal.attach"  // TerminalOpen, -
	MethodTerminalControl = "terminal.control" // TerminalOpen, -
	MethodTerminalInput   = "terminal.input"   // TerminalInput, -
	MethodTerminalResize  = "terminal.resize"  // Size, -
	MethodTerminalScroll  = "terminal.scroll"  // TerminalScroll, -
	MethodTerminalMouse   = "terminal.mouse"   // TerminalMouse, -
	MethodTerminalRelease = "terminal.release" // -, -

	MethodWindowTitleSet   = "client.window_title.set"   // WindowTitle, WindowTitleResult
	MethodWindowTitleClear = "client.window_title.clear" // -, WindowTitleResult
)

// EventTerminalClosed ends what terminal.observe, attach and control opened,
// with the reason in Event.Text.
const EventTerminalClosed = "terminal.closed"

// Sources of a terminal.scroll.
const (
	ScrollWheel   = "wheel"
	ScrollPageKey = "page_key"
)

// TerminalOpen takes over the terminal of a pane.
type TerminalOpen struct {
	Pane     state.ID `json:"pane"`
	Takeover bool     `json:"takeover,omitempty"`
	Cols     int      `json:"cols"`
	Rows     int      `json:"rows"`
}

// TerminalInput is what the controlling connection typed. Exactly one
// bracketed paste is pasted as the program asked for.
type TerminalInput struct {
	Data []byte `json:"data"`
}

// TerminalScroll is a turn of the wheel or a page key.
type TerminalScroll struct {
	Direction string `json:"direction"`
	Lines     int    `json:"lines"`
	Source    string `json:"source,omitempty"`
	Col       int    `json:"col,omitempty"`
	Row       int    `json:"row,omitempty"`
	Mods      Mods   `json:"mods,omitempty"`
}

// TerminalMouse is a mouse event at a cell of the pane.
type TerminalMouse struct {
	Action MouseAction `json:"action,omitempty"`
	Button MouseButton `json:"button,omitempty"`
	Col    int         `json:"col"`
	Row    int         `json:"row"`
	Mods   Mods        `json:"mods,omitempty"`
}

// WindowTitle is a title for the window of the terminals of the clients.
type WindowTitle struct {
	Title string `json:"title"`
}

// Reasons of a WindowTitleResult.
const (
	TitleSet      = "set"
	TitleCleared  = "cleared"
	TitleNoClient = "no_client"
)

// WindowTitleResult says whether a client was there to take the title.
type WindowTitleResult struct {
	Changed bool   `json:"changed"`
	Reason  string `json:"reason"`
}
