package clienttest

import (
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Screen returns a full screen with the given rows of text. Characters above
// U+1100 are wide, combining marks and what follows a joiner join the cell
// before. What does not fit is left out.
func Screen(cols, rows int, lines ...string) proto.Screen {
	f := proto.Screen{
		Cols: uint16(cols), Rows: uint16(rows), Cells: make([]proto.Cell, cols*rows),
		Status: proto.Status{Scroll: proto.Scroll{Total: uint32(rows)}},
	}
	for y, line := range lines {
		row := f.Cells[y*cols : (y+1)*cols]
		x, last, joined := 0, 0, false
		for _, r := range line {
			joiner := r == '\u200d'
			switch {
			case joined || joiner || unicode.Is(unicode.Mn, r):
				row[last].Text += string(r)
				joined = joiner
				continue
			case x >= cols:
				continue
			case r != ' ':
				row[x].Text = string(r)
				last = x
			}
			if utf8.RuneLen(r) > 2 && r >= 0x1100 && !unicode.In(r, unicode.So, unicode.Sm, unicode.Po) || r > 0xffff {
				row[x].Attrs |= proto.AttrWide
				x++
			}
			x++
		}
	}
	return f
}

// Show sends a screen of a pane.
func (s *Server) Show(id state.ID, f proto.Screen) {
	s.mu.Lock()
	s.revision++
	f.Pane, f.Revision = string(id), s.revision
	s.mu.Unlock()
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if err := s.conn.SendScreen(&f); err != nil {
		s.t.Errorf("screen: %v", err)
	}
}

// Frame sets how the server frames panes, as after its settings have changed.
func (s *Server) Frame(f state.Framing) {
	s.mu.Lock()
	s.framing = f
	s.mu.Unlock()
	s.Change((*state.Session).Reframe)
}
