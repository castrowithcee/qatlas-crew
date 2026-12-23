package proto

import (
	"errors"
	"testing"
)

func TestImageFramesNeedTheCapability(t *testing.T) {
	c, peer := rawPair(t)
	if err := c.SendImageChunk(exampleChunk()); !errors.Is(err, ErrBadImage) {
		t.Errorf("chunk sent: %v", err)
	}
	if err := c.SendPlacements(examplePlacements()); !errors.Is(err, ErrBadImage) {
		t.Errorf("placements sent: %v", err)
	}
	chunk, _ := EncodeImageChunk(exampleChunk())
	list, _ := EncodePlacements(examplePlacements())
	for ft, p := range map[FrameType][]byte{FrameImage: chunk, FramePlacements: list} {
		c, peer = rawPair(t)
		go WriteFrame(peer, ft, p)
		if _, err := c.Recv(); !errors.Is(err, ErrBadImage) {
			t.Errorf("type %d accepted: %v", ft, err)
		}
	}
}

func TestConnSendsImages(t *testing.T) {
	hello := Hello{Version: 1, MinVersion: 1, Capabilities: []string{CapScreenImages}}
	cc, sc := connect(t, hello, hello)
	if cc.err != nil || sc.err != nil {
		t.Fatal(cc.err, sc.err)
	}
	t.Cleanup(func() { cc.conn.Close(); sc.conn.Close() })
	sent := make(chan error, 1)
	go func() {
		sent <- errors.Join(sc.conn.SendPlacements(examplePlacements()), sc.conn.SendImageChunk(exampleChunk()))
	}()
	in, err := cc.conn.Recv()
	if err != nil || in.Placements == nil || len(in.Placements.List) != 2 {
		t.Fatalf("placements: %+v %v", in, err)
	}
	in, err = cc.conn.Recv()
	if err != nil || in.Image == nil || in.Image.Key != 7 || string(in.Image.Data) != string(exampleChunk().Data) {
		t.Fatalf("chunk: %+v %v", in, err)
	}
	if err := waitCh(t, sent); err != nil {
		t.Fatal(err)
	}
}
