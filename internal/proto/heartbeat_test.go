package proto

import (
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"
)

const (
	interval = 5 * time.Second
	timeout  = 10 * time.Second
)

// ended returns what Recv says at the end, and when that was.
func ended(c *Conn) func() (error, time.Duration) {
	start := time.Now()
	var err error
	var after time.Duration
	done := make(chan struct{})
	go func() {
		defer close(done)
		for err == nil {
			_, err = c.Recv()
		}
		after = time.Since(start)
	}()
	return func() (error, time.Duration) { <-done; return err, after }
}

func TestHeartbeatPingsRepeatedly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, peer := rawPair(t)
		start := time.Now()
		end := ended(c)
		c.Heartbeat(interval, timeout)
		for i := range 5 {
			if ft, _, err := ReadFrame(peer); ft != FramePing || time.Since(start) != time.Duration(i+1)*interval {
				t.Fatalf("ping %d: type %d after %v, %v", i, ft, time.Since(start), err)
			}
			if err := WriteFrame(peer, FramePong, nil); err != nil {
				t.Fatal(err)
			}
		}
		_ = c.Close()
		if err, _ := end(); err == nil || errors.Is(err, ErrSilent) {
			t.Errorf("closed with %v", err)
		}
	})
}

func TestHeartbeatClosesSilentPeer(t *testing.T) {
	for name, reads := range map[string]bool{"reads": true, "does not even read": false} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c, peer := rawPair(t)
				if reads {
					go func() { _, _ = io.Copy(io.Discard, peer) }()
				}
				end := ended(c)
				c.Heartbeat(interval, timeout)
				if err, after := end(); !errors.Is(err, ErrSilent) || after < timeout || after > timeout+interval {
					t.Errorf("ended after %v with %v", after, err)
				}
				if err := c.Send(&Message{Kind: KindEvent, Seq: 1, Method: "x"}); !errors.Is(err, ErrSilent) {
					t.Errorf("Send says %v", err)
				}
			})
		})
	}
}

// A slow line, and a reader here that is busy, are no silence.
func TestHeartbeatKeepsWhatIsOnlySlow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, peer := rawPair(t)
		defer c.Close()
		go func() { _, _ = io.Copy(io.Discard, peer) }()
		c.Heartbeat(interval, timeout)
		got := make(chan error)
		go func() {
			_, err := c.Recv()
			got <- err // nobody listens until it is taken
			_, err = c.Recv()
			got <- err
		}()
		send := func(parts int) {
			frame := frameBytes(t, FrameControl, mustJSON(t, Message{Kind: KindEvent, Seq: 1, Method: "long"}))
			for len(frame) > 0 {
				n := min(len(frame), len(frame)/parts+1)
				time.Sleep(timeout - time.Second)
				if _, err := peer.Write(frame[:n]); err != nil {
					t.Error(err)
				}
				frame = frame[n:]
			}
		}
		send(5)
		time.Sleep(time.Hour)
		if err := <-got; err != nil {
			t.Fatal(err)
		}
		go send(1)
		if err := <-got; err != nil {
			t.Fatal(err)
		}
	})
}

func TestSlept(t *testing.T) {
	now := time.Now()
	for d, want := range map[time.Duration]bool{0: false, timeout: false, timeout + 1: true, time.Hour: true, -time.Hour: false} {
		if Slept(now, now.Add(d), timeout) != want {
			t.Errorf("%v: %v", d, !want)
		}
	}
}
