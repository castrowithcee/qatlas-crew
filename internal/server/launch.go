package server

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// launch is what a new pane starts.
type launch struct {
	api.Launch
	inheritedDir bool // Dir is only a wish: a program reported it
	resume       bool // the holder may have the program already
	restored     bool // from the saved session: nothing starts without Dir
	was          earlier
	scratch      string // a file that is removed with the pane
	// ended, if set, makes the pane that of a popup: its program is a child of
	// the server, not saved, and ended is called in place of closing a pane.
	ended func(pty.Result)
	// each replaces all of this for the panes it names.
	each map[state.ID]launch
	// by is the connection that closes panes, nil if none does.
	by *client
}

// of is what the pane with that ID starts.
func (l launch) of(id state.ID) launch {
	if own, ok := l.each[id]; ok {
		return own
	}
	return l
}
