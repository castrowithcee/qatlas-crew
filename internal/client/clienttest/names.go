package clienttest

import "github.com/castrowithcee/qatlas-crew/internal/state"

func (s *Server) newSpace(p params) state.ID {
	if p.AutoName {
		return s.session.NewAutoSpace(p.Name, "")
	}
	return s.session.NewSpace(p.Name, "")
}
