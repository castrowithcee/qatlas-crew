package server

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// paneEnv tells a program where it runs. All four are always set, so that
// values the server itself inherited never reach a pane.
func (s *Server) paneEnv(space, tab, pane state.ID) []string {
	return []string{
		"QCREW_SESSION=" + s.opts.Session,
		"QCREW_SPACE_ID=" + string(space),
		"QCREW_TAB_ID=" + string(tab),
		"QCREW_PANE_ID=" + string(pane),
	}
}

// environment is what is added to the default environment of the program. The
// entries of the server come last and so win over those of the launch.
func (p *pane) environment() []string {
	return append(slices.Clone(p.launch.Env), p.env...)
}
