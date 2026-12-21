package proto

import (
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

// pair returns two negotiated connections and the raw ends under them.
func pair(t *testing.T) (a, b *Conn) {
	t.Helper()
	cc, sc := connect(t, Hello{Version: 1, MinVersion: 1, Capabilities: []string{CapScreenDelta}},
		Hello{Version: 1, MinVersion: 1, Capabilities: []string{CapScreenDelta}})
	if cc.err != nil || sc.err != nil {
		t.Fatal(cc.err, sc.err)
	}
	t.Cleanup(func() { cc.conn.Close(); sc.conn.Close() })
	return cc.conn, sc.conn
}

func TestConnSendsAllKinds(t *testing.T) {
	a, b := pair(t)
	go func() {
		a.Send(&Message{Kind: KindEvent, Seq: 1, Method: "x"})
		a.SendScreen(exampleFull())
		a.SendScreen(exampleDelta())
	}()
	for i, check := range []func(*Incoming) bool{
		func(in *Incoming) bool { return in.Message != nil && in.Message.Seq == 1 },
		func(in *Incoming) bool { return in.Screen != nil && !in.Screen.Delta },
		func(in *Incoming) bool { return in.Screen != nil && in.Screen.Delta },
	} {
		if in, err := b.Recv(); err != nil || !check(in) {
			t.Fatalf("frame %d: %+v %v", i, in, err)
		}
	}
}

// rawPair gives a negotiated Conn and the raw stream of its peer.
func rawPair(t *testing.T) (*Conn, net.Conn) {
	t.Helper()
	a, b := net.Pipe()
	t.Cleanup(func() { a.Close(); b.Close() })
	return NewConn(a, Agreed{Version: 1}), b
}

func TestBrokenFrameClosesOnlyThatConnection(t *testing.T) {
	bad, badPeer := rawPair(t)
	good, goodPeer := rawPair(t)
	for name, garbage := range map[string][]byte{
		"oversize":     header(MaxFrame+1, 1),
		"unknown type": header(0, 77),
		"bad json":     frameBytes(t, FrameControl, []byte("{nope")),
		"bad screen":   frameBytes(t, FrameScreen, []byte{9, 9, 9}),
		"truncated":    header(50, 1),
	} {
		c, peer := rawPair(t)
		go func() { peer.Write(garbage); peer.Close() }()
		if _, err := c.Recv(); err == nil {
			t.Errorf("%s accepted", name)
		}
		if err := c.Send(&Message{Kind: KindEvent, Seq: 1, Method: "x"}); err == nil {
			t.Errorf("%s: connection still open", name)
		}
	}
	go badPeer.Write(header(MaxFrame+1, 1))
	if _, err := bad.Recv(); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("bad: %v", err)
	}
	// The other connection is unaffected.
	go goodPeer.Write(frameBytes(t, FrameControl, mustJSON(t, Message{Kind: KindEvent, Seq: 1, Method: "ok"})))
	if in, err := good.Recv(); err != nil || in.Message.Method != "ok" {
		t.Fatalf("good: %v", err)
	}
}

func TestPingIsAnswered(t *testing.T) {
	c, peer := rawPair(t)
	go c.Recv()
	go WriteFrame(peer, FramePing, nil)
	ft, _, err := ReadFrame(peer)
	if err != nil || ft != FramePong {
		t.Fatalf("got %d %v", ft, err)
	}
}

func TestHeartbeatPingsRepeatedly(t *testing.T) {
	c, peer := rawPair(t)
	go c.Recv()
	c.Heartbeat(time.Millisecond, time.Hour)
	for i := 0; i < 3; i++ {
		got := make(chan FrameType, 1)
		go func() { ft, _, _ := ReadFrame(peer); got <- ft }()
		if ft := waitCh(t, got); ft != FramePing {
			t.Fatalf("ping %d: type %d", i, ft)
		}
		go WriteFrame(peer, FramePong, nil)
	}
}

func TestHeartbeatClosesSilentPeer(t *testing.T) {
	c, peer := rawPair(t)
	go io.Copy(io.Discard, peer) // reads pings, never answers
	res := make(chan error, 1)
	go func() { _, err := c.Recv(); res <- err }()
	c.Heartbeat(time.Millisecond, 20*time.Millisecond)
	if err := waitCh(t, res); err == nil {
		t.Fatal("Recv returned without an error")
	}
}
