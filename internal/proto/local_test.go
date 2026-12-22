package proto

import (
	"io"
	"sync/atomic"
	"testing"
)

// Platform files provide testAddr, listenAs and dialAs. With foreign set, the
// listener or dialer expects a user other than the current one.

func TestLocalSameUserConnects(t *testing.T) {
	addr := testAddr(t)
	l, err := listenAs(addr, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	served := make(chan handshakeResult, 1)
	go func() {
		rw, err := l.Accept()
		if err != nil {
			served <- handshakeResult{err: err}
			return
		}
		c, err := ServerHandshake(rw, Hello{Version: 1, MinVersion: 1})
		served <- handshakeResult{c, err}
	}()
	rw, err := dialAs(addr, false)
	if err != nil {
		t.Fatal(err)
	}
	cc, err := ClientHandshake(rw, Hello{Version: 1, MinVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	sc := waitCh(t, served)
	if sc.err != nil {
		t.Fatal(sc.err)
	}
	defer sc.conn.Close()
	go cc.Send(&Message{Kind: KindRequest, ID: 1, Method: "hi"})
	if in, err := sc.conn.Recv(); err != nil || in.Message.Method != "hi" {
		t.Fatalf("recv: %v", err)
	}
}

func TestLocalSurvivesClientThatLeavesAtOnce(t *testing.T) {
	addr := testAddr(t)
	l, err := listenAs(addr, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	rw, err := dialAs(addr, false)
	if err != nil {
		t.Fatal(err)
	}
	rw.Close()
	got := make(chan error, 1)
	go func() {
		for {
			rw, err := l.Accept()
			if err != nil {
				got <- err
				return
			}
			if _, _, err := ReadFrame(rw); err == nil {
				got <- nil
				return
			}
			rw.Close()
		}
	}()
	rw, err = dialAs(addr, false)
	if err != nil {
		t.Fatal(err)
	}
	defer rw.Close()
	if err := WriteFrame(rw, FramePing, nil); err != nil {
		t.Fatal(err)
	}
	if err := waitCh(t, got); err != nil {
		t.Fatalf("the listener broke: %v", err)
	}
}

// A connection that is closed while another goroutine still reads from it must
// not take data of the next one, which may get the same handle.
func TestLocalCloseLeavesTheNextConnectionAlone(t *testing.T) {
	addr := testAddr(t)
	l, err := listenAs(addr, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			rw, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				_, _ = rw.Write([]byte("ab"))
				_, _ = io.Copy(io.Discard, rw)
				rw.Close()
			}()
		}
	}()
	for range 500 {
		rw, err := dialAs(addr, false)
		if err != nil {
			t.Fatal(err)
		}
		got := make(chan error, 1)
		go func() {
			b := make([]byte, 1)
			for n := 0; ; n++ {
				if _, err := io.ReadFull(rw, b); err != nil {
					return
				}
				if n == 1 {
					got <- nil
				}
			}
		}()
		if err := waitCh(t, got); err != nil {
			t.Fatal(err)
		}
		rw.Close()
	}
}

func TestLocalForeignClientIsRejected(t *testing.T) {
	addr := testAddr(t)
	l, err := listenAs(addr, true) // expects another user than us
	if err != nil {
		t.Fatal(err)
	}
	var accepted atomic.Bool
	ended := make(chan error, 1)
	go func() {
		rw, err := l.Accept()
		if rw != nil {
			accepted.Store(true)
		}
		ended <- err
	}()
	// Where the system refuses the open, there is no connection to test.
	if rw, err := dialAs(addr, false); err == nil {
		got := make(chan error, 1)
		go func() { _, err := rw.Read(make([]byte, 1)); got <- err }()
		if err := waitCh(t, got); err == nil {
			t.Error("rejected connection delivered data")
		}
		rw.Close()
	}
	l.Close()
	if err := waitCh(t, ended); err == nil || accepted.Load() {
		t.Errorf("foreign client was accepted (err %v)", err)
	}
}

func TestLocalForeignServerIsRefused(t *testing.T) {
	addr := testAddr(t)
	l, err := listenAs(addr, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		if rw, err := l.Accept(); err == nil {
			io.Copy(io.Discard, rw)
		}
	}()
	if rw, err := dialAs(addr, true); err == nil {
		rw.Close()
		t.Error("dialed a server of another user")
	}
}
