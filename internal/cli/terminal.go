package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// The size of "terminal session" without flags, as in herdr.
const (
	defaultSessionCols = 120
	defaultSessionRows = 40
)

// terminalSession is the session of the command, for one that connects itself.
func (c *control) terminalSession() (*session.Session, error) {
	layout, err := store.Home()
	if err != nil {
		return nil, err
	}
	return session.Open(layout, c.sessionName())
}

// openTerminal resolves the pane and connects to its terminal. args makes the
// arguments of the method from the ID of the pane.
func (c *control) openTerminal(pane, method string, args func(state.ID) any) (*client.Terminal, state.ID, error) {
	l, err := c.open()
	if err != nil {
		return nil, "", err
	}
	id, err := l.target(api.KindPane, pane)
	l.close()
	if err != nil {
		return nil, "", err
	}
	s, err := c.terminalSession()
	if err != nil {
		return nil, "", err
	}
	conn, err := s.Connect(proto.CapScreenDelta, proto.CapScreenLinks)
	if err != nil {
		return nil, "", err
	}
	t, err := client.OpenTerminal(conn, id, method, args(id))
	if err != nil {
		var refused *proto.Error
		if errors.As(err, &refused) {
			err = errors.New(visible(refused.Message, ""))
		}
		return nil, "", err
	}
	return t, id, nil
}

// sizeFlags adds --cols and --rows and returns how to read them.
func sizeFlags(cmd *cobra.Command) func() (api.Size, error) {
	cols := cmd.Flags().Int("cols", defaultSessionCols, "width in character cells")
	rows := cmd.Flags().Int("rows", defaultSessionRows, "height in character cells")
	return func() (api.Size, error) {
		if *cols < 1 || *rows < 1 || *cols > proto.MaxDim || *rows > proto.MaxDim {
			return api.Size{}, fmt.Errorf("--cols and --rows are from 1 to %d", proto.MaxDim)
		}
		return api.Size{Cols: *cols, Rows: *rows}, nil
	}
}
