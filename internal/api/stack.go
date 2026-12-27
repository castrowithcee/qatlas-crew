package api

import (
	"maps"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Methods on the stacks of a space, the areas that each show one of its tabs.
// Next to each: arguments, result.
const (
	MethodStackList = "stack.list" // StackList, Stacks
	// MethodStackSplit adds a stack beside another one, with one new tab and pane.
	MethodStackSplit = "stack.split" // StackSplit, StackCreated
	MethodStackFocus = "stack.focus" // Target, -
	// MethodStackFocusLast goes to the stack used before the active one, in
	// whatever space that is.
	MethodStackFocusLast = "stack.focus_last" // -, -
	// MethodStackSwap exchanges the places of two stacks of a space.
	MethodStackSwap = "stack.swap" // StackSwap, -
	// MethodStackZoom shows each client its active stack of a space alone.
	MethodStackZoom = "stack.zoom" // StackZoom, -
	// MethodStackMoveTab puts a tab at an index among those of a stack.
	MethodStackMoveTab = "stack.move_tab" // StackMoveTab, -
	// MethodStackSplitTab moves a tab into a new stack beside another one.
	MethodStackSplitTab = "stack.split_tab" // StackSplitTab, StackCreated
	// MethodStackResize moves the border on one side of a stack.
	MethodStackResize = "stack.resize" // StackRatio, -
	// MethodStackEven gives all stacks of a row the same size.
	MethodStackEven = "stack.even" // StackEven, -
)

// StackList names a space, without one the space used last.
type StackList struct {
	Space state.ID `json:"space,omitempty"`
}

// Stacks are the stacks of a space.
type Stacks struct {
	Space  state.ID    `json:"space"`
	Stacks []StackInfo `json:"stacks"`
}

// StackInfo is one stack. Its place is in cells of the space, all of it while
// one stack shows alone. A stack that is not at the top has its tabs in its first
// row, for one at the top that row is above the space. One with another on its
// right leaves the last column to the line between them. Active and Tab are
// those of the caller's view, without one of the client that acted last, and
// unset without any.
type StackInfo struct {
	ID     state.ID   `json:"id"`
	X      int        `json:"x"`
	Y      int        `json:"y"`
	Cols   int        `json:"cols"`
	Rows   int        `json:"rows"`
	Active bool       `json:"active,omitempty"`
	Tab    state.ID   `json:"tab,omitempty"`
	Tabs   []state.ID `json:"tabs"`
}

// StackSplit adds a stack on a side of another one. The program of its tab
// starts as that of PaneSplit does, next to the focused pane of the tab shown
// in the other stack, and the tab belongs to the same worktree group.
type StackSplit struct {
	Stack     state.ID `json:"stack"`
	Direction string   `json:"direction"`
	Ratio     float64  `json:"ratio,omitempty"` // as in PaneSplit
	Name      string   `json:"name,omitempty"`
	Focus     bool     `json:"focus,omitempty"` // as in SpaceCreate
	Launch
}

// StackSwap names two stacks of a space.
type StackSwap struct {
	Stack state.ID `json:"stack"`
	With  state.ID `json:"with"`
}

// StackZoom is a switch of the space, which all clients share. Splitting a stack
// ends it. With one stack nothing happens.
type StackZoom struct {
	Space state.ID `json:"space"`
	Mode  string   `json:"mode,omitempty"` // as in PaneZoom
}

// StackMoveTab moves a tab into a stack, also of another space.
type StackMoveTab struct {
	Tab   state.ID `json:"tab"`
	Stack state.ID `json:"stack"`
	Index int      `json:"index"`
}

// StackSplitTab moves a tab into a new stack on a side of another one.
type StackSplitTab struct {
	Tab       state.ID `json:"tab"`
	Stack     state.ID `json:"stack"`
	Direction string   `json:"direction"`
	Ratio     float64  `json:"ratio,omitempty"`
}

// StackCreated names a new stack and its tab. Pane is set if it is new too.
type StackCreated struct {
	Space state.ID `json:"space"`
	Stack state.ID `json:"stack"`
	Tab   state.ID `json:"tab"`
	Pane  state.ID `json:"pane,omitempty"`
}

// StackRatio sets the share of the first (left or upper) part of the nearest split
// whose border is on the given side of the stack. Of the stacks in that row only
// the two at the border change.
type StackRatio struct {
	Stack state.ID `json:"stack"`
	Side  string   `json:"side"`
	Ratio float64  `json:"ratio"`
}

// StackEven names the row of the border on a side of a stack, or without a side the
// row the stack is in.
type StackEven struct {
	Stack state.ID `json:"stack"`
	Side  string   `json:"side,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, stackDocs)
	for _, key := range []string{"api.StackSplit.direction", "api.StackSplitTab.direction",
		"api.StackRatio.side", "api.StackEven.side"} {
		values[key] = sides
	}
	values["api.StackZoom.mode"] = values["api.PaneZoom.mode"]
}

var stackDocs = map[string]string{
	"api.StackList.space": "space whose stacks are listed",

	"api.Stacks.space":  "the space",
	"api.Stacks.stacks": "its stacks, from left to right and top to bottom",

	"api.StackInfo.id":     "the stack",
	"api.StackInfo.x":      "column of its left edge in the space",
	"api.StackInfo.y":      "row of its upper edge in the space",
	"api.StackInfo.cols":   "width in character cells",
	"api.StackInfo.rows":   "height in character cells, with the row of its tabs unless it is at the top",
	"api.StackInfo.active": "it is the active stack of the view",
	"api.StackInfo.tab":    "its active tab in the view",
	"api.StackInfo.tabs":   "its tabs in their order",

	"api.StackSplit.stack":     "stack to split",
	"api.StackSplit.direction": "side of the new stack: left, right, up or down",
	"api.StackSplit.ratio":     "share of the split stack for the new one; 0 evens out the row, or halves the stack in a dragged row",
	"api.StackSplit.name":      "name of the new tab",
	"api.StackSplit.focus":     "show the new pane in the view",

	"api.StackSwap.stack": "stack to swap",
	"api.StackSwap.with":  "stack to swap with",
	"api.StackZoom.space": "space whose active stack shows alone",
	"api.StackZoom.mode":  "toggle (default), on or off",

	"api.StackMoveTab.tab":   "tab to move",
	"api.StackMoveTab.stack": "stack it goes to",
	"api.StackMoveTab.index": "position in the stack, from 0",

	"api.StackSplitTab.tab":       "tab to move",
	"api.StackSplitTab.stack":     "stack to split",
	"api.StackSplitTab.direction": "side of the new stack: left, right, up or down",
	"api.StackSplitTab.ratio":     "share of the split stack for the new one, 0 for the default",

	"api.StackCreated.space": "space of the new stack",
	"api.StackCreated.stack": "the new stack",
	"api.StackCreated.tab":   "its tab",
	"api.StackCreated.pane":  "the new pane",

	"api.StackRatio.stack": "stack whose border moves",
	"api.StackRatio.side":  "side of the border: left, right, up or down",
	"api.StackRatio.ratio": "share of the left or upper part, 0 to 1",

	"api.StackEven.stack": "stack whose row is evened out",
	"api.StackEven.side":  "side of a border of that row: left, right, up or down; default the row the stack is in",
}
