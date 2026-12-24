package server

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const unreadableSettings = "The settings file cannot be read. Defaults are in use."

func init() {
	methods[api.MethodConfigReload] = handle((*client).configReload)
	methods[api.MethodConfigCheck] = handle((*client).configCheck)
}

// openSettings loads the settings file once. Without one the defaults apply.
func (s *Server) openSettings() {
	if s.opts.ConfigFile == "" {
		return
	}
	settings, problems, err := config.Open(s.opts.ConfigFile)
	if err != nil {
		s.log.Warn("settings cannot be read, defaults are in use")
		return
	}
	s.settings = settings
	if len(problems) > 0 { // they quote the file
		s.log.Warn("settings have problems", "count", len(problems))
	}
}

func (s *Server) scrollbackLines() int {
	if s.settings == nil {
		return config.Default().ScrollbackLines
	}
	return s.settings.Config().ScrollbackLines
}

func (s *Server) scrollLines() int {
	if s.settings == nil {
		return config.Default().Mouse.ScrollLines
	}
	return s.settings.Config().Mouse.ScrollLines
}

// framing is how panes are framed and whether they have a scrollbar. The server decides it, so that the size
// of a program and what clients draw agree.
func (s *Server) framing() (state.Framing, bool) {
	p := config.DefaultPanes()
	if s.settings != nil {
		p = s.settings.Config().Panes
	}
	f := state.Framing{NoOuter: !p.OuterBorders, NoGaps: !p.Gaps}
	switch p.Borders {
	case config.BordersAlways:
		f.Borders = state.FrameAlways
	case config.BordersOff:
		f.Borders = state.FrameOff
	}
	return f, p.Scrollbars
}

func (s *Server) fileEditor() string {
	if s.settings == nil {
		return config.Default().FileEditor
	}
	return s.settings.Config().FileEditor
}

// worktreeDirectory is the folder of the settings, with ~ replaced by the home folder.
func (s *Server) worktreeDirectory() (string, error) {
	dir := config.Default().WorktreeDirectory
	if s.settings != nil {
		dir = s.settings.Config().WorktreeDirectory
	}
	if rest, ok := strings.CutPrefix(dir, "~"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", invalid("the home folder is not known, set worktree_directory")
		}
		dir = filepath.Join(home, filepath.FromSlash(rest))
	}
	return filepath.Clean(dir), nil
}

// configCheck reads the file anew, so that what it says is true of the file now.
func (c *client) configCheck(none) (any, error) {
	out := api.ConfigReloaded{}
	if c.s.opts.ConfigFile == "" {
		return out, nil
	}
	_, problems, err := config.Open(c.s.opts.ConfigFile)
	if err != nil {
		out.Problems = []string{unreadableSettings}
	}
	for _, p := range problems {
		out.Problems = append(out.Problems, p.Error())
	}
	return out, nil
}

// configReload changes what new panes get. Running ones keep what they have but their size.
// Where detection rules come from and whether contents are saved apply at once.
func (c *client) configReload(none) (any, error) {
	out := api.ConfigReloaded{}
	if c.s.followContents() != nil {
		out.Problems = append(out.Problems, "What panes showed could not be removed from the disk. It is tried again.")
	}
	poke(c.s.contents.wake)
	if c.s.settings == nil {
		if c.s.opts.ConfigFile != "" {
			out.Problems = append(out.Problems, unreadableSettings)
		}
		return out, nil
	}
	framing, bars := c.s.framing()
	_, problems := c.s.settings.Reload()
	poke(c.s.ruleWake)
	if f, b := c.s.framing(); f != framing || b != bars {
		if err := c.s.update(launch{}, func() error { c.s.session.Reframe(); return nil }); err != nil {
			return nil, err
		}
	}
	for _, p := range problems {
		out.Problems = append(out.Problems, p.Error())
	}
	return out, nil
}
