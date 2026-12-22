package server

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

func init() { methods[api.MethodConfigReload] = handle((*client).configReload) }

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

// configReload changes what new panes get. Running ones keep what they have.
// Where detection rules come from applies at once.
func (c *client) configReload(none) (any, error) {
	out := api.ConfigReloaded{}
	if c.s.settings == nil {
		if c.s.opts.ConfigFile != "" {
			out.Problems = []string{"The settings file cannot be read. Defaults are in use."}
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
