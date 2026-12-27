package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// promptSize is what the user dragged the window of an agent to, zero for the default. It lasts as long as this
// client, also while the window is closed.
type promptSize struct {
	below  int  // rows of the window under the terminal
	beside int  // columns of the window beside it
	free   Rect // of a free window, from the top left of the room of its terminal
}

type promptSizeKey struct {
	home home
	pane state.ID
}

func (m *Model) promptSizeOf(at home, pane state.ID) *promptSize {
	key := promptSizeKey{at, pane}
	if m.promptSizes == nil {
		m.promptSizes = map[promptSizeKey]*promptSize{}
	}
	if m.promptSizes[key] == nil {
		m.promptSizes[key] = &promptSize{}
	}
	return m.promptSizes[key]
}

type promptEdge int

const (
	edgeNone   promptEdge = iota
	edgeTop               // of a window below, which makes it higher
	edgeLeft              // of a window beside, which makes it wider
	edgeMove              // the upper line of a free window
	edgeCorner            // the lower right one of a free window
)

// promptDrag is what the held button moves of a window. dx and dy are where in the window it was taken.
type promptDrag struct {
	w      *promptWindow
	edge   promptEdge
	dx, dy int
}

// edgeAt is what of the window at the cell x, y can be dragged.
func (p promptPlace) edgeAt(x, y int) promptEdge {
	switch {
	case !p.box.contains(x, y):
	case p.as == config.PromptBelow && y == p.box.Y:
		return edgeTop
	case p.as == config.PromptBeside && x == p.box.X:
		return edgeLeft
	case p.as != config.PromptFree:
	case y == p.box.Y+p.box.Height-1 && x >= p.box.X+p.box.Width-2:
		return edgeCorner
	case y == p.box.Y:
		return edgeMove
	}
	return edgeNone
}

// onPromptButton reports that a button or the close sign is at x, y.
func onPromptButton(w *promptWindow, targets []tui.Target, x, y int) bool {
	if w.closeSign.contains(x, y) {
		return true
	}
	click := tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}
	_, ok := look.Clicked(tui.NewMouseMap(targets, true, nil).Handle(click))
	return ok
}

// dragPrompt takes a gesture that moves or resizes a window and reports that it did. A window beside its terminal
// tells the program its new width only when the button is let go.
func (m *Model) dragPrompt(place promptPlace, targets []tui.Target, g Gesture) bool {
	w := place.w
	switch g.Kind {
	case DragStart:
		m.drag.prompt = promptDrag{}
		edge := place.edgeAt(g.StartX, g.StartY)
		if g.Button != Left || edge == edgeNone || onPromptButton(w, targets, g.StartX, g.StartY) {
			return false
		}
		m.drag.prompt = promptDrag{w, edge, g.StartX - place.box.X, g.StartY - place.box.Y}
		if place.as == config.PromptFree { // it stays where it is while it grows
			w.size.free = Rect{place.box.X - place.room.X, place.box.Y - place.room.Y, place.box.Width, place.box.Height}
		}
	case DragMove, DragEnd, DragCancel:
		if m.drag.prompt.w != w {
			return false
		}
	default:
		return false
	}
	if g.Kind != DragCancel {
		m.sizePrompt(place, g.X, g.Y)
	}
	if g.Kind == DragEnd || g.Kind == DragCancel {
		m.drag.prompt = promptDrag{}
	}
	m.relayout()
	return true
}

// sizePrompt follows the pointer at x, y, within the room of the terminal.
func (m *Model) sizePrompt(place promptPlace, x, y int) {
	d, r, box, size := m.drag.prompt, place.room, place.box, place.w.size
	switch d.edge {
	case edgeTop:
		size.below = min(max(r.Y+r.Height-y, promptRows), r.Height-promptOutput)
	case edgeLeft:
		size.beside = min(max(r.X+r.Width-x, promptCols), r.Width-promptCols)
	case edgeMove:
		size.free.X = min(max(x-d.dx-r.X, 0), r.Width-box.Width)
		size.free.Y = min(max(y-d.dy-r.Y, 0), r.Height-box.Height)
	case edgeCorner:
		size.free.Width = min(max(x-box.X+1, promptCols), r.X+r.Width-box.X)
		size.free.Height = min(max(y-box.Y+1, promptRows), r.Y+r.Height-box.Y)
	}
}
