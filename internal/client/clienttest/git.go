package clienttest

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// SetGit sets the repository of a space, the zero value for none.
func (s *Server) SetGit(space state.ID, info api.Git) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.mu.Lock()
	s.git[space] = info
	if info == (api.Git{}) {
		delete(s.git, space)
	}
	_ = s.session.NoteSpace(space)
	events := s.news()
	s.mu.Unlock()
	s.send(events...)
}

// SetFolder sets the sums of the repositories in the folder of a space, the
// zero value for none.
func (s *Server) SetFolder(space state.ID, sum api.GitFolder) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.mu.Lock()
	s.folders[space] = sum
	if sum == (api.GitFolder{}) {
		delete(s.folders, space)
	}
	_ = s.session.NoteSpace(space)
	events := s.news()
	s.mu.Unlock()
	s.send(events...)
}

// SetPaneGit sends how the directory of the focused pane stands.
func (s *Server) SetPaneGit(at api.PaneGit) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.mu.Lock()
	s.paneGit = &at
	m := &proto.Message{
		Kind: proto.KindEvent, Method: api.EventPaneGit, Seq: s.sent,
		Params: s.encode(api.Event{Pane: at.Pane, PaneGit: &at}),
	}
	s.mu.Unlock()
	s.send(m)
}

// Large sends news about what is over its limits in a repository.
func (s *Server) Large(space state.ID, news api.OverviewLargeNews) {
	s.aside(api.EventLargeFiles, api.Event{Space: space, Large: &news})
}
