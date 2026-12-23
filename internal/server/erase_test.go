package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Programs color areas by erasing them. A client sees that in changes and also
// in the full screen it gets when it connects again.
func TestErasedAreasReachEveryClient(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(21, 4)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.print(t, "ready")
	c.waitScreen(made.Pane, "ready")
	term.print(t, "\x1b[44m\x1b[2J\x1b[2;3H\x1b[48;2;1;2;3m\x1b[4X\x1b[4;1H\x1b[0m\x1b[Kdone")
	blue := proto.Color{Kind: proto.ColorIndexed, A: 4}
	rgb := proto.Color{Kind: proto.ColorRGB, A: 1, B: 2, C: 3}
	check := func(c *testClient) {
		t.Helper()
		c.waitScreen(made.Pane, "done")
		for _, want := range []struct {
			x, y int
			bg   proto.Color
		}{{0, 0, blue}, {19, 0, blue}, {1, 1, blue}, {2, 1, rgb}, {5, 1, rgb}, {6, 1, blue}, {10, 3, proto.Color{}}} {
			if got := c.background(made.Pane, want.x, want.y); got != want.bg {
				t.Errorf("background of %d,%d = %+v, want %+v", want.x, want.y, got, want.bg)
			}
		}
	}
	check(c)
	c.conn.Close()
	wait(t, "the client to leave", c.ended)
	again, _ := s.attach(21, 4)
	check(again)
}

func (c *testClient) background(pane state.ID, x, y int) proto.Color {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.views[pane].Screen()
	return s.Cells[y*int(s.Cols)+x].Bg
}
