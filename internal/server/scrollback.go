package server

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// scrollbackFolder holds the files the editor opens, below the state folder.
const scrollbackFolder = "scrollback"

func init() { methods[api.MethodPaneEditScrollback] = handle((*client).editScrollback) }

// editScrollback writes the output of a pane into a file of the server and
// opens it in a pane beside it. The file goes with that pane.
func (c *client) editScrollback(p api.PaneScrollback) (any, error) {
	command, reason := editorCommand(paneGetenv(c.s.opts.Version))
	if reason != "" {
		return api.ScrollbackEditing{Reason: reason}, nil
	}
	var text string
	err := c.onEmulator(p.Pane, func(emu *vt.Emulator) (err error) {
		text, err = emu.Text(true, true)
		return err
	})
	if err != nil {
		return nil, err
	}
	space, err := c.spaceOf(p.Pane)
	if err != nil {
		return nil, err
	}
	file, err := c.s.writeScrollback(text)
	if err != nil {
		c.s.log.Warn("the output of a pane could not be written", "err", cause(err))
		return nil, errors.New("the output cannot be written to a file")
	}
	res, err := c.create(launch{Launch: api.Launch{Command: append(command, file)}}, p.Focus, c.besideSpace(space))
	if err != nil {
		_ = os.Remove(file)
		return nil, err
	}
	made := res.(api.Created)
	if pane, err := c.find(made.Pane); err == nil {
		pane.scratch.Store(file)
	} else {
		_ = os.Remove(file)
	}
	return api.ScrollbackEditing{Pane: made.Pane}, nil
}

// spaceOf returns the space of a pane.
func (c *client) spaceOf(id state.ID) (state.ID, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	sp, _, err := c.s.session.FindPane(id)
	if err != nil {
		return "", err
	}
	return sp.ID, nil
}

// writeScrollback writes text into a new file only the user can read.
func (s *Server) writeScrollback(text string) (string, error) {
	dir := ""
	if s.opts.StateDir != "" {
		var err error
		if dir, err = filepath.Abs(filepath.Join(s.opts.StateDir, scrollbackFolder)); err != nil {
			return "", err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
	}
	f, err := os.CreateTemp(dir, "scrollback-*.txt")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(text)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
