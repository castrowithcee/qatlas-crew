package clienttest

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Methods returns the methods of requests.
func Methods(requests []Request) []string {
	var out []string
	for _, r := range requests {
		out = append(out, r.Method)
	}
	return slices.Clip(out)
}

// Requests returns what the client asked for since the last call, apart from
// attaching and reading the state.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.requests
	s.requests = nil
	return out
}

// Drafts is what the client said last about the text it holds for agents, nil if nothing.
func (s *Server) Drafts() *api.PromptDrafts {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.drafts
}

// Received counts what the client asked for since the start, as Requests lists it.
func (s *Server) Received() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.received
}
