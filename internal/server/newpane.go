// Where a new pane starts follows herdr (src/app/creation.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// terminalSettings are those of new panes.
func (s *Server) terminalSettings() config.Terminal {
	if s.settings == nil {
		return config.DefaultTerminal()
	}
	return s.settings.Config().Terminal
}

// program is what the pane runs and its environment. A pane without a command of
// its own runs the shell of the settings, also after a restore.
func (p *pane) program() (command, env []string) {
	command, env = p.launch.Command, p.environment()
	if len(command) == 0 {
		set := p.s.terminalSettings()
		shell, more := pty.ConfiguredShell(set.DefaultShell, set.ShellMode)
		command, env = shell, append(env, more...)
	} else {
		command = p.s.resolveProgram(command)
	}
	return command, p.s.withToolPath(env)
}

// newDir is the folder of a new pane that names none. followed is the folder of
// the pane it comes from, "" for none. A folder that is not there gives way to
// the home folder.
func (s *Server) newDir(followed string) string {
	home, _ := os.UserHomeDir()
	dir := followed
	switch set := s.terminalSettings().NewCwd; set {
	case config.CwdFollow:
	case config.CwdHome:
		dir = home
	case config.CwdCurrent:
		dir, _ = os.Getwd()
	default:
		dir = expandHome(set, home, runtime.GOOS)
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
	}
	if st, err := os.Stat(dir); dir == "" || err != nil || !st.IsDir() || !validDir(dir) {
		return home
	}
	return dir
}

// expandHome puts the home folder in place of a leading ~.
func expandHome(path, home, goos string) string {
	if path == "~" && home != "" {
		return home
	}
	rest, ok := strings.CutPrefix(path, "~/")
	if !ok && goos == "windows" {
		rest, ok = strings.CutPrefix(path, `~\`)
	}
	if !ok || home == "" {
		return path
	}
	return filepath.Join(home, rest)
}

// place starts a program without a folder where the settings say, following the
// pane used last in space, "" for the space used last.
func (c *client) place(l api.Launch, space state.ID) launch {
	out := launch{Launch: l}
	if l.Dir != "" {
		return out
	}
	c.s.mu.Lock()
	viewer, _ := c.viewer() // "" without one
	if space == "" {
		space = c.s.session.LastSpace(viewer)
	}
	var from folder
	if _, t, err := c.s.session.FindPane(c.s.session.LastPane(viewer, space)); err == nil {
		from = c.s.folderOf(t)
	} else if sp, err := c.s.session.FindSpace(space); err == nil {
		from = c.s.folderOf(sp.HomeTab())
	}
	c.s.mu.Unlock()
	out.Dir, out.inheritedDir = c.s.newDir(from.read()), true
	return out
}

// lastSpace is the space used last, empty without spaces.
func (c *client) lastSpace() state.ID {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	viewer, _ := c.viewer()
	return c.s.session.LastSpace(viewer)
}

// spawn starts the program of the pane.
func (p *pane) spawn(starter pty.Starter, size pty.Size) (pty.Terminal, error) {
	dir := p.launch.Dir
	if p.launch.inheritedDir {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			dir = ""
		}
	}
	command, env := p.program()
	env = append(p.tempEnv(), env...) // first, so that values of the user win
	term, err := starter.Start(pty.Options{
		Command: command, Dir: dir, Env: env, Size: size, Version: p.s.opts.Version,
	})
	if err != nil {
		return nil, err
	}
	p.s.log.Info("program started", "pane", p.id)
	p.typeAhead(term, command)
	p.started(term)
	return term, nil
}
