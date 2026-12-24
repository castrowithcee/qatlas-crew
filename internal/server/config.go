package server

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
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

// configReload changes what new panes get. Running ones keep what they have.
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
	_, problems := c.s.settings.Reload()
	poke(c.s.ruleWake)
	for _, p := range problems {
		out.Problems = append(out.Problems, p.Error())
	}
	return out, nil
}
