package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const (
	askSizes = "\x1b[14t\x1b[16t\x1b[18t\x1b[5n" // the status report marks the end
	answered = "\x1b[0n"
)

// takeInput returns what the program has got since the last call, once it
// holds end.
func (f *fakeTerm) takeInput(t *testing.T, end string) (out string) {
	t.Helper()
	f.waitInput(t, end)
	f.mu.Lock()
	defer f.mu.Unlock()
	out = f.input.String()
	f.input.Reset()
	return out
}

func (f *fakeTerm) waitCell(t *testing.T, w, h uint16) pty.Size {
	t.Helper()
	var size pty.Size
	testutil.WaitFor(t, deadline, "the cell size", func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		size = f.size
		if size == (pty.Size{}) {
			size = f.opts.Size
		}
		return size.CellWidth == w && size.CellHeight == h
	})
	return size
}

func sizeReports(s pty.Size) string {
	w, h := s.Pixels()
	return fmt.Sprintf("\x1b[4;%d;%dt\x1b[6;%d;%dt\x1b[8;%d;%dt%s",
		h, w, s.CellHeight, s.CellWidth, s.Rows, s.Cols, answered)
}

// checkPixelMouse expects the middle of a cell of 10 by 21 pixels.
func checkPixelMouse(t *testing.T, c *testClient, term *fakeTerm, pane state.ID) {
	t.Helper()
	term.print(t, "\x1b[?1000h\x1b[?1006h\x1b[?1016h")
	c.must(api.MethodPaneMouse, api.PaneMouse{Pane: pane, Button: api.ButtonLeft, Col: 2, Row: 1}, nil)
	term.waitInput(t, "\x1b[<0;25;31M")
	// The exact pixel of a client with cells twice the size.
	at := &api.MouseOffset{X: 6, Y: 40, Cell: state.Cell{Width: 20, Height: 42}}
	c.must(api.MethodPaneMouse, api.PaneMouse{Pane: pane, Button: api.ButtonLeft, Col: 2, Row: 1, Offset: at}, nil)
	term.waitInput(t, "\x1b[<0;24;42M")
	term.print(t, "\x1b[?1000l\x1b[?1016l")
	term.takeInput(t, "M")
}

// checkSizingClient expects the cell size of the client that sizes the tab.
func checkSizingClient(
	t *testing.T, s *testServer, a *testClient, term *fakeTerm, pane state.ID, check func(w, h uint16),
) {
	t.Helper()
	// The client that sizes the tab counts, and a client without the field.
	a.must(api.MethodClientResize, api.Size{Cols: 100, Rows: 30, Cell: state.Cell{Width: 9, Height: 20}}, nil)
	check(9, 20)
	b := s.connect()
	b.must(api.MethodClientAttach, api.Size{Cols: 90, Rows: 30}, nil)
	check(pty.DefaultCellWidth, pty.DefaultCellHeight)
	a.must(api.MethodClientResize, api.Size{Cols: 100, Rows: 30, Cell: state.Cell{Width: 11, Height: 22}}, nil)
	check(pty.DefaultCellWidth, pty.DefaultCellHeight)
	a.must(api.MethodPaneInput, api.PaneInput{Pane: pane, Data: []byte("x")}, nil)
	check(11, 22)

	// Without any client the default is back.
	_ = b.conn.Close()
	testutil.WaitFor(t, deadline, "one client less", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.clients) == 2
	})
	_ = a.conn.Close()
	check(pty.DefaultCellWidth, pty.DefaultCellHeight)
}

func TestProgramsLearnTheCellSize(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	command := s.connect()
	var made api.Created
	command.must(api.MethodSpaceCreate, api.SpaceCreate{}, &made) // without a view
	term := starter.next(t)

	check := func(w, h uint16) {
		t.Helper()
		size := term.waitCell(t, w, h)
		term.print(t, askSizes)
		if got, want := term.takeInput(t, answered), sizeReports(size); !strings.HasSuffix(got, want) {
			t.Errorf("replies %q, want %q", got, want)
		}
	}
	check(pty.DefaultCellWidth, pty.DefaultCellHeight) // no client is there

	a := s.connect()
	a.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24, Cell: state.Cell{Width: 9, Height: 20}}, nil)
	check(9, 20)

	// One change of grid and cells is one in-band report.
	term.print(t, "\x1b[?2048h")
	term.print(t, "\x1b[5n")
	term.takeInput(t, answered)
	a.must(api.MethodClientResize, api.Size{Cols: 100, Rows: 30, Cell: state.Cell{Width: 10, Height: 21}}, nil)
	size := term.waitCell(t, 10, 21)
	term.print(t, "\x1b[5n")
	w, h := size.Pixels()
	want := fmt.Sprintf("\x1b[48;%d;%d;%d;%dt%s", size.Rows, size.Cols, h, w, answered)
	if got := term.takeInput(t, answered); got != want {
		t.Errorf("in-band report %q, want %q", got, want)
	}
	term.print(t, "\x1b[?2048l")

	checkPixelMouse(t, a, term, made.Pane)

	// Implausible values are cut down or ignored.
	a.must(api.MethodClientResize, api.Size{Cols: 100, Rows: 30, Cell: state.Cell{Width: 1 << 30, Height: 1 << 30}}, nil)
	term.waitCell(t, 512, 512)
	a.must(api.MethodClientResize, api.Size{Cols: 100, Rows: 30, Cell: state.Cell{Width: -1, Height: 7}}, nil)
	check(pty.DefaultCellWidth, pty.DefaultCellHeight)

	checkSizingClient(t, s, a, term, made.Pane, check)
}
