package server

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// scrollbackFolder holds the files the editor opens, below the state folder.
const scrollbackFolder = "scrollback"

func init() { methods[api.MethodPaneEditScrollback] = handle((*client).editScrollback) }

// errScratchOver ends a pane whose editor did not outlive the last server: its
// file is not worth another start.
var errScratchOver = errors.New("the editor has ended")

// editScrollback writes the output of a pane into a file of the server and
// opens it in a tab of its own. The file goes with the editor.
func (c *client) editScrollback(p api.PaneScrollback) (any, error) {
	command, reason := scrollbackEditor(paneGetenv(c.s.opts.Version), runtime.GOOS)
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
	file, err := c.s.writeScrollback(text)
	if err != nil {
		c.s.log.Warn("the output of a pane could not be written", "err", cause(err))
		return nil, errors.New("the output cannot be written to a file")
	}
	l := c.inherit(api.Launch{Command: append(command, file)}, p.Pane)
	l.scratch = file
	res, err := c.create(l, p.Focus, func(s *state.Session) (*state.Tab, state.ID, error) {
		_, t, err := s.FindPane(p.Pane)
		if err != nil {
			return nil, "", err
		}
		return tabFrom(s, t.ID)
	})
	if err != nil {
		_ = os.Remove(file)
		return nil, err
	}
	return api.ScrollbackEditing{Pane: res.(api.Created).Pane}, nil
}

// tabFrom opens a tab from another one, for create.
func tabFrom(s *state.Session, from state.ID) (*state.Tab, state.ID, error) {
	id, err := s.NewTabFrom(from)
	if err != nil {
		return nil, "", err
	}
	_, t, err := s.FindTab(id)
	if err != nil {
		return nil, "", err
	}
	return t, t.PaneIDs()[0], nil
}

// scrollbackEditor is the editor of the user, else the one every system has.
func scrollbackEditor(getenv func(string) string, goos string) (command []string, reason string) {
	return editorCommand(func(name string) string {
		set := getenv(name)
		if name != "EDITOR" || strings.TrimSpace(set) != "" {
			return set
		}
		if goos == "windows" {
			return "notepad.exe"
		}
		return "vi"
	})
}

// scrollbackDir is the folder of the files, empty without a state folder.
func (s *Server) scrollbackDir() (string, error) {
	if s.opts.StateDir == "" {
		return "", nil
	}
	return filepath.Abs(filepath.Join(s.opts.StateDir, scrollbackFolder))
}

// scrollbackOf returns the file that a saved command has open for
// editScrollback, empty if it is another command.
func (s *Server) scrollbackOf(command []string) string {
	dir, err := s.scrollbackDir()
	if err != nil || dir == "" || len(command) < 2 {
		return ""
	}
	if file := command[len(command)-1]; filepath.Dir(file) == dir {
		return file
	}
	return ""
}

// dropScrollbacks removes what a server that was killed has left, but not the
// files of editors that may still run, nor what those keep beside them.
func (s *Server) dropScrollbacks() {
	dir, err := s.scrollbackDir()
	if err != nil || dir == "" {
		return
	}
	var used []string
	s.mu.Lock()
	for _, p := range s.panes {
		if p.launch.scratch != "" {
			used = append(used, filepath.Base(p.launch.scratch))
		}
	}
	s.mu.Unlock()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !slices.ContainsFunc(used, func(name string) bool { return strings.Contains(e.Name(), name) }) {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// writeScrollback writes text into a new file only the user can read.
func (s *Server) writeScrollback(text string) (string, error) {
	dir, err := s.scrollbackDir()
	if err != nil {
		return "", err
	}
	if dir != "" {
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
