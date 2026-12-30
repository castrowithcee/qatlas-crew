package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods on panes and their contents. The server decides everything that
// depends on what a program asked for, so a client needs no emulator. Columns
// and rows count cells of the pane's screen as the client draws it, from 0.
//
// Any input (pane.input, pane.key, pane.paste and what pane.mouse sends to the
// program) returns a scrolled back pane to the end of its output.
const (
	// MethodPaneKey encodes a key for the program. Plain PageUp and PageDown
	// scroll the scrollback instead when the program is at a shell prompt.
	MethodPaneKey   = "pane.key"   // PaneKey, -
	MethodPaneMouse = "pane.mouse" // PaneMouse, MouseResult
	MethodPanePaste = "pane.paste" // PanePaste, -
	// MethodClientFocus reports whether the client's own terminal has the
	// keyboard focus; an attached client starts focused. Programs that asked
	// for focus reports get them.
	MethodClientFocus = "client.focus" // ClientFocus, -

	MethodPaneScroll   = "pane.scroll"    // PaneScroll, -
	MethodPaneScrollTo = "pane.scroll_to" // PaneScrollTo, -

	// A selection is shown in the screen frames. Unless it is being dragged, it
	// is dropped when its text changes, so a result may say that there is none
	// any more.
	MethodPaneSelectBegin  = "pane.select_begin"  // PaneSelectBegin, Selected
	MethodPaneSelectExtend = "pane.select_extend" // PaneCell, Selected
	MethodPaneSelectWord   = "pane.select_word"   // PaneSelectWord, Selected
	MethodPaneSelectClear  = "pane.select_clear"  // Target, -
	MethodPaneSelection    = "pane.selection"     // Target, SelectionText
	MethodPaneLink         = "pane.link_at"       // PaneCell, Link
)

// Methods that change the layout and names. Clients learn of the changes by
// events and read the state again.
const (
	// A tab has one pane, so these act on the stack of its tab.

	// MethodPaneRatio moves the border on one side of the stack of a pane.
	MethodPaneRatio = "pane.ratio" // PaneRatio, -
	// MethodPaneEven gives all stacks of a row the same size.
	MethodPaneEven = "pane.even" // PaneEven, -
	MethodPaneZoom = "pane.zoom" // PaneZoom, -
	// MethodPaneInset keeps columns at the right and rows at the bottom of a pane
	// free, for as long as the client is in the foreground.
	MethodPaneInset = "pane.inset" // PaneInset, -
	MethodPaneRetry = "pane.retry" // Target, -
	// MethodPaneClear empties screen and scrollback but the line of the cursor,
	// nothing on the alternate screen. The program gets no input.
	MethodPaneClear = "pane.clear" // Target, -
	MethodPaneSwap  = "pane.swap"  // PaneSwap, -
	// MethodPaneMove takes a pane with its tab to another stack or space.
	MethodPaneMove = "pane.move" // PaneMove, Created
	// MethodPaneFocusLast focuses the pane the view used before this one.
	MethodPaneFocusLast = "pane.focus_last" // -, -
	// MethodPaneRename sets the pane's name, empty for none.
	MethodPaneRename = "pane.rename" // Rename, -
	// MethodPaneFocusDirection focuses the pane in the stack beside another one and
	// returns the focused pane, the given one at an edge.
	MethodPaneFocusDirection = "pane.focus_direction" // PaneDirection, Target
	MethodTabRename          = "tab.rename"           // Rename, -
	MethodTabMove            = "tab.move"             // TabMove, -
	MethodSpaceRename        = "space.rename"         // Rename, -
	MethodSpaceMove          = "space.move"           // SpaceMove, -
	MethodSpacePin           = "space.pin"            // Target, -
	// MethodSpaceMoveBlock moves several spaces together, pinned ones among
	// the pinned and the others among the others.
	MethodSpaceMoveBlock = "space.move_block" // SpaceMoveBlock, -
	// MethodPaneInputSet says who gets the right mouse button in a pane.
	MethodPaneInputSet = "pane.input.set" // PaneInputSet, -
	MethodSpaceUnpin   = "space.unpin"    // Target, -
)

// EventClipboard carries text a program copied (OSC 52) in Event.Text, with
// the pane in Event.Pane. It goes to the client that acted last and is not
// part of the event log: its number is that of the latest event, and of
// several copies a slow client gets only the last.
const EventClipboard = "pane.clipboard"

// EventBell says that a program rang the bell, with the pane in Event.Pane. It
// goes to the client that acted last and is not part of the event log, like
// EventClipboard. Bells shortly after each other are one.
const EventBell = "pane.bell"

// KeyCode names a key. KeyRune, the zero value, is a character key. KeyF1 to
// KeyF25 are consecutive.
type KeyCode int

// Key codes.
const (
	KeyRune KeyCode = iota
	KeyEnter
	KeyTab
	KeyBackTab
	KeyBackspace
	KeyEscape
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyDelete
	KeyCapsLock
	KeyScrollLock
	KeyNumLock
	KeyPrintScreen
	KeyPause
	KeyMenu
	KeyKeypadBegin
	KeyMediaPlayPause
	KeyMediaStop
	KeyMediaNext
	KeyMediaPrevious
	KeyVolumeDown
	KeyVolumeUp
	KeyVolumeMute
	KeyLeftShift
	KeyRightShift
	KeyLeftCtrl
	KeyRightCtrl
	KeyLeftAlt
	KeyRightAlt
	KeyLeftSuper
	KeyRightSuper
	KeyF1
	KeyF25 = KeyF1 + 24
)

// Mods is a set of modifier keys.
type Mods uint8

// Modifiers.
const (
	ModShift Mods = 1 << iota
	ModCtrl
	ModAlt
	ModSuper
	ModHyper
	ModMeta
)

// KeyAction says whether a key went down, repeats or was let go.
type KeyAction int

// Key actions.
const (
	KeyPress KeyAction = iota
	KeyRepeat
	KeyRelease
)

// Win32Key is a key record as a Windows console reports it.
type Win32Key struct {
	VirtualKey   uint16 `json:"virtual_key"`
	ScanCode     uint16 `json:"scan_code"`
	Unicode      uint16 `json:"unicode"`
	ControlState uint32 `json:"control_state"`
}

// Key is one keyboard event, with as much as the client's terminal reports.
type Key struct {
	Code   KeyCode   `json:"code,omitempty"`
	Rune   rune      `json:"rune,omitempty"` // for KeyRune
	Mods   Mods      `json:"mods,omitempty"`
	Action KeyAction `json:"action,omitempty"`
	Repeat uint16    `json:"repeat,omitempty"` // grouped presses, 0 counts as 1
	// Text is what the key typed on the user's layout.
	Text      string    `json:"text,omitempty"`
	Shifted   rune      `json:"shifted,omitempty"`   // the character with Shift
	Composing bool      `json:"composing,omitempty"` // a dead key
	Win32     *Win32Key `json:"win32,omitempty"`
	FromBytes bool      `json:"from_bytes,omitempty"` // read from terminal input bytes
}

// PaneKey sends a key to a pane.
type PaneKey struct {
	Pane state.ID `json:"pane"`
	Key  Key      `json:"key"`
	// More are keys that follow Key as part of the same input, so that a wait
	// sees all that any of them causes.
	More []Key `json:"more,omitempty"`
}

// MouseAction says what the mouse did. A motion with a button is a drag.
type MouseAction int

// Mouse actions.
const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMotion
)

// MouseButton is the button of a mouse event. A wheel step is a press.
type MouseButton int

// Mouse buttons.
const (
	ButtonNone MouseButton = iota
	ButtonLeft
	ButtonMiddle
	ButtonRight
	WheelUp
	WheelDown
	WheelLeft
	WheelRight
)

// PaneMouse is a mouse event on the screen of a pane.
type PaneMouse struct {
	Pane   state.ID    `json:"pane"`
	Action MouseAction `json:"action,omitempty"`
	Button MouseButton `json:"button,omitempty"`
	Mods   Mods        `json:"mods,omitempty"`
	Col    int         `json:"col"`
	Row    int         `json:"row"`
	// Offset is where in the cell the pointer is, if the client knows.
	Offset *MouseOffset `json:"offset,omitempty"`
}

// MouseOffset is a pixel within a cell, counted from 0, and the size of that
// cell on the client's terminal.
type MouseOffset struct {
	X    int        `json:"x"`
	Y    int        `json:"y"`
	Cell state.Cell `json:"cell"`
}

// Routes of a mouse event.
const (
	// MouseToProgram means the event is the program's: the client does
	// nothing further with it.
	MouseToProgram = "program"
	// MouseScrolled means the server scrolled the scrollback.
	MouseScrolled = "scrolled"
	// MouseToClient means the program does not want it, so the client selects,
	// opens menus and so on.
	MouseToClient = "client"
)

// MouseResult says where a mouse event went.
type MouseResult struct {
	Route string `json:"route"`
}

// PanePaste pastes text, bracketed if the program asked for it.
type PanePaste struct {
	Pane state.ID `json:"pane"`
	Text string   `json:"text"`
	// Path says that Text is a path: the server writes it so that the shell in
	// front reads it as one word, and refuses control characters.
	Path bool `json:"path,omitempty"`
	// NeedBracketed refuses a text with control characters, such as line
	// breaks, unless the program takes bracketed pastes. It needs
	// proto.CapPasteGuard.
	NeedBracketed bool `json:"need_bracketed,omitempty"`
	// NeedPrompt refuses unless the shell of the pane waits for a command. Only
	// for a server that agreed on proto.CapPasteAtPrompt.
	NeedPrompt bool `json:"need_prompt,omitempty"`
}

// ClientFocus is the focus of the client's own terminal.
type ClientFocus struct {
	Focused bool `json:"focused"`
}

// PaneScroll moves the view by Lines rows, positive towards older output.
type PaneScroll struct {
	Pane  state.ID `json:"pane"`
	Lines int      `json:"lines"`
}

// PaneScrollTo places the view Offset rows above the end of the output.
type PaneScrollTo struct {
	Pane   state.ID `json:"pane"`
	Offset int      `json:"offset"`
}

// PaneCell names a cell of a pane's screen.
type PaneCell struct {
	Pane state.ID `json:"pane"`
	Col  int      `json:"col"`
	Row  int      `json:"row"`
}

// PaneSelectBegin sets where a selection starts. Without Lines nothing is
// selected until the selection is extended to another cell, so a click alone
// marks nothing.
type PaneSelectBegin struct {
	PaneCell
	Lines bool `json:"lines,omitempty"` // whole rows
	// Drag keeps the selection while its text changes, until it is cleared,
	// replaced or the client disconnects.
	Drag bool `json:"drag,omitempty"`
}

// PaneSelectWord selects the word at a cell. With Drag the selection is kept as
// for PaneSelectBegin and extends by whole words.
type PaneSelectWord struct {
	PaneCell
	Drag bool `json:"drag,omitempty"`
}

// Selected says whether the pane has a visible selection.
type Selected struct {
	Active bool `json:"active"`
}

// SelectionText is the selected text, empty if there is none.
type SelectionText struct {
	Text string `json:"text,omitempty"`
}

// Link is the http or https address at a cell, empty if there is none. It
// comes from a program and must be treated as untrusted.
type Link struct {
	URL string `json:"url,omitempty"`
	// Spans are the cells of an address written in the text. A hyperlink is in
	// the cells of the screen frames instead.
	Spans []LinkSpan `json:"spans,omitempty"`
}

// LinkSpan is the cells of a row of the screen from Start to End, both
// included.
type LinkSpan struct {
	Row   int `json:"row"`
	Start int `json:"start"`
	End   int `json:"end"`
}

// PaneEven is StackEven for the stack of a pane.
type PaneEven struct {
	Pane state.ID `json:"pane"`
	Side string   `json:"side,omitempty"` // Left, Right, Up or Down
}

// PaneRatio sets the share of the first (left or upper) part of the nearest
// split whose border is on the given side of the stack of the pane. Of the stacks
// in that row only the two at the border change.
type PaneRatio struct {
	Pane  state.ID `json:"pane"`
	Side  string   `json:"side"`  // Left, Right, Up or Down
	Ratio float64  `json:"ratio"` // 0 to 1, kept within the layout's limits
}

// PaneInset takes columns and rows from the program of a pane, for what the
// client shows there. The layout stays, and of several clients the largest inset
// counts. Rows needs proto.CapPaneInsetRows.
type PaneInset struct {
	Pane state.ID `json:"pane"`
	Cols int      `json:"cols"` // 0 for none
	Rows int      `json:"rows,omitempty"`
}

// PaneSwap exchanges the stack of a pane with another one of its space, named
// either by a pane in it or as the neighbor in Direction. At an edge nothing
// happens. Two panes in the same stack are refused, tab.move is for their order.
type PaneSwap struct {
	Pane      state.ID `json:"pane"`
	With      state.ID `json:"with,omitempty"`
	Direction string   `json:"direction,omitempty"`
}

// PaneMove takes a pane with its tab into the stack of Tab, right behind that, to
// Space, or with NewSpace to a new space. Exactly one of them is given. With a
// Direction or Ratio it goes into a new stack beside that of Tab. In the space it
// is in already it leaves a stack that it has for itself.
type PaneMove struct {
	Pane      state.ID `json:"pane"`
	Tab       state.ID `json:"tab,omitempty"`
	Space     state.ID `json:"space,omitempty"`
	NewSpace  bool     `json:"new_space,omitempty"`
	Target    state.ID `json:"target,omitempty"`
	Direction string   `json:"direction,omitempty"`
	Ratio     float64  `json:"ratio,omitempty"`
	Name      string   `json:"name,omitempty"`
	TabName   string   `json:"tab_name,omitempty"`
	Focus     bool     `json:"focus,omitempty"`
}

// PaneDirection names a pane and a side of it.
type PaneDirection struct {
	Pane      state.ID `json:"pane"`
	Direction string   `json:"direction"`
}

// Rename names a space, tab or pane.
type Rename struct {
	ID   state.ID `json:"id"`
	Name string   `json:"name"`
}

// TabMove puts a tab at an index in a space.
type TabMove struct {
	ID    state.ID `json:"id"`
	Space state.ID `json:"space"`
	Index int      `json:"index"`
}

// SpaceMove puts a space at an index in the space list.
type SpaceMove struct {
	ID    state.ID `json:"id"`
	Index int      `json:"index"`
}

// SpaceMoveBlock moves spaces in front of another one, or to the end.
type SpaceMoveBlock struct {
	Spaces []state.ID `json:"spaces"`
	Before state.ID   `json:"before,omitempty"`
}

// The targets of the right button.
const (
	RightClickMenu = "menu"
	RightClickPane = "pane"
)

// PaneInputSet sends the right button to the menu or the program of a pane.
type PaneInputSet struct {
	Pane       state.ID `json:"pane"`
	RightClick string   `json:"right_click"`
}
