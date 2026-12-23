package clienttest

import "github.com/castrowithcee/qatlas-crew/internal/proto"

// Place sends the places of the images of a pane.
func (s *Server) Place(p proto.Placements) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if err := s.conn.SendPlacements(&p); err != nil {
		s.t.Errorf("placements: %v", err)
	}
}

// Pixels sends a part of an image.
func (s *Server) Pixels(m proto.ImageChunk) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if err := s.conn.SendImageChunk(&m); err != nil {
		s.t.Errorf("image: %v", err)
	}
}
