package proto

import (
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"testing"
)

type handshakeResult struct {
	conn *Conn
	err  error
}

// connect runs both handshakes over an in-memory stream.
func connect(t *testing.T, client, server Hello) (cc, sc handshakeResult) {
	t.Helper()
	a, b := net.Pipe()
	t.Cleanup(func() { a.Close(); b.Close() })
	done := make(chan handshakeResult, 1)
	go func() {
		c, err := ServerHandshake(b, server)
		if err != nil {
			b.Close()
		}
		done <- handshakeResult{c, err}
	}()
	c, err := ClientHandshake(a, client)
	if err != nil {
		a.Close()
	}
	return handshakeResult{c, err}, waitCh(t, done)
}

func TestHandshakeUsesCommonCapabilities(t *testing.T) {
	client := Hello{Version: 3, MinVersion: 1, Capabilities: []string{"zeta", "shared", CapScreenDelta}, Program: "1.4.0"}
	server := Hello{Version: 2, MinVersion: 2, Capabilities: []string{"only-server", "shared", CapScreenDelta}, Program: "1.3.0"}
	cc, sc := connect(t, client, server)
	if cc.err != nil || sc.err != nil {
		t.Fatalf("client %v, server %v", cc.err, sc.err)
	}
	want := Agreed{Version: 2, Capabilities: []string{CapScreenDelta, "shared"}}
	for who, c := range map[string]*Conn{"client": cc.conn, "server": sc.conn} {
		got := c.Agreed()
		peer := got.Peer
		got.Peer = ""
		if !reflect.DeepEqual(got, want) || peer == "" {
			t.Errorf("%s agreed %+v", who, c.Agreed())
		}
	}
	if cc.conn.Agreed().Has("zeta") || cc.conn.Agreed().Has("only-server") {
		t.Error("a capability of one side only was enabled")
	}
	// Session works after the negotiation.
	go cc.conn.Send(&Message{Kind: KindRequest, ID: 1, Method: "ping"})
	in, err := sc.conn.Recv()
	if err != nil || in.Message.Method != "ping" {
		t.Fatalf("recv: %v", err)
	}
}

func TestHandshakeNamesTheServerSystem(t *testing.T) {
	for _, os := range []string{"plan9", ""} { // an older server names none
		cc, sc := connect(t, Hello{Version: 1, MinVersion: 1}, Hello{Version: 1, MinVersion: 1, OS: os})
		if cc.err != nil || sc.err != nil {
			t.Fatal(cc.err, sc.err)
		}
		if got := cc.conn.Agreed().PeerOS; got != os {
			t.Errorf("client learned %q, want %q", got, os)
		}
	}
}

func TestDeltaNeedsCapability(t *testing.T) {
	cc, sc := connect(t, Hello{Version: 1, MinVersion: 1}, Hello{Version: 1, MinVersion: 1, Capabilities: []string{CapScreenDelta}})
	if cc.err != nil || sc.err != nil {
		t.Fatal(cc.err, sc.err)
	}
	if err := sc.conn.SendScreen(exampleDelta()); err == nil {
		t.Error("delta sent although the client lacks the capability")
	}
}

func TestHandshakeVersionMismatch(t *testing.T) {
	cc, sc := connect(t, Hello{Version: 2, MinVersion: 1}, Hello{Version: 4, MinVersion: 3})
	if !errors.Is(sc.err, ErrVersion) {
		t.Errorf("server: %v", sc.err)
	}
	var e *Error
	if !errors.As(cc.err, &e) || e.Code != "handshake_failed" {
		t.Errorf("client should learn the reason, got %v", cc.err)
	}
}

func TestHandshakeRefusesBadHello(t *testing.T) {
	for name, h := range map[string]Hello{
		"version 0": {Version: 0, MinVersion: 0},
		"min > max": {Version: 1, MinVersion: 2},
		"empty cap": {Version: 1, MinVersion: 1, Capabilities: []string{""}},
		"long cap":  {Version: 1, MinVersion: 1, Capabilities: []string{repeat("c", maxCapName+1)}},
		"many caps": {Version: 1, MinVersion: 1, Capabilities: make([]string, maxCaps+1)},
		"long prog": {Version: 1, MinVersion: 1, Program: repeat("p", maxProgram+1)},
		"long os":   {Version: 1, MinVersion: 1, OS: repeat("o", maxOS+1)},
	} {
		if err := h.validate(""); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestServerRefusesWrongFirstFrame(t *testing.T) {
	for name, in := range map[string][]byte{
		"screen frame": frameBytes(t, FrameScreen, []byte{1}),
		"not json":     frameBytes(t, FrameControl, []byte("{")),
		"welcome":      frameBytes(t, FrameControl, mustJSON(t, Hello{Kind: kindWelcome, Version: 1, MinVersion: 1})),
		"oversize":     header(helloLimit+1, byte(FrameControl)),
	} {
		a, b := net.Pipe()
		go func() { a.Write(in); a.Close() }()
		if _, err := ServerHandshake(b, Hello{Version: 1, MinVersion: 1}); err == nil {
			t.Errorf("%s accepted", name)
		}
		b.Close()
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestHelloExamples(t *testing.T) {
	hello := Hello{Kind: kindHello, Version: 1, MinVersion: 1, Capabilities: []string{CapScreenDelta}, Program: "0.1.0"}
	welcome := Hello{Kind: kindWelcome, Version: 1, MinVersion: 1, Capabilities: []string{CapScreenDelta}, Program: "0.1.0"}
	named := welcome
	named.OS = "windows"
	for name, h := range map[string]Hello{
		"hello_client.json": hello, "hello_server.json": welcome, "hello_server_os.json": named,
	} {
		file := example(t, name, string(mustJSON(t, h))+"\n")
		var got Hello
		if err := json.Unmarshal([]byte(file), &got); err != nil || !reflect.DeepEqual(got, h) || got.validate(h.Kind) != nil {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
}
