package client

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func chunk(pane state.ID, offset uint32, data ...byte) proto.ImageChunk {
	return proto.ImageChunk{Pane: string(pane), Key: 7, Width: 2, Height: 1, Format: proto.PixelRGB, Total: 6,
		Offset: offset, Data: data}
}

func TestImages(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	pane := c.Focused()
	if c.Placements(pane) != nil {
		t.Error("placements before any image")
	}
	shown := proto.Placements{Pane: string(pane), Revision: 3, List: []proto.ImagePlacement{{Key: 7, Col: 4}}}
	s.Place(shown)
	s.Pixels(chunk(pane, 0, 1, 2, 3))
	settle(t, c)
	if got := c.Placements(pane); got == nil || got.Revision != 3 || got.List[0].Col != 4 {
		t.Errorf("placements %+v", got)
	}
	if _, ok := c.Picture(pane, 7); ok {
		t.Error("half an image is offered")
	}
	s.Pixels(chunk(pane, 3, 4, 5, 6))
	settle(t, c)
	if p, ok := c.Picture(pane, 7); !ok || string(p.Pixels) != "\x01\x02\x03\x04\x05\x06" || p.Width != 2 {
		t.Errorf("picture %+v, %v", p, ok)
	}
	s.Place(proto.Placements{Pane: string(pane), Revision: 4, Keep: []uint64{7}})
	settle(t, c)
	if _, ok := c.Picture(pane, 7); !ok || len(c.Placements(pane).List) != 0 {
		t.Error("a kept image is gone")
	}
}

// The state tells of a closed pane while the server still sends its images.
func TestImagesOfAClosedPane(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	pane := c.Focused()
	s.Place(proto.Placements{Pane: string(pane), Revision: 1, List: []proto.ImagePlacement{{Key: 7}}})
	s.Pixels(chunk(pane, 0, 1, 2, 3))
	s.Change(func(st *state.Session) {
		if _, err := st.SplitPane(pane, state.Right, 0); err != nil {
			t.Error(err)
		}
		if err := st.ClosePane(pane); err != nil {
			t.Error(err)
		}
	})
	settle(t, c)
	if c.Focused() == pane {
		t.Fatal("the pane is still there")
	}
	s.Pixels(chunk(pane, 3, 4, 5, 6))
	settle(t, c)
	s.Place(proto.Placements{Pane: string(pane), Revision: 1})
	settle(t, c)
	if _, ok := c.Picture(pane, 7); ok || c.Placements(pane) != nil {
		t.Error("the images of a closed pane are kept")
	}
}

func TestBrokenImageFrameEndsTheConnection(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	s.Pixels(chunk(c.Focused(), 3, 4, 5, 6)) // continues nothing
	if err := waitEnd(t, c); !errors.Is(err, ErrClosed) || !errors.Is(err, proto.ErrBadImage) {
		t.Errorf("got %v", err)
	}
}
