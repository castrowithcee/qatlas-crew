package proto

import (
	"bytes"
	"io"
	"net"
	"testing"
)

// kept is a stream that keeps the buffers it was given.
type kept struct {
	net.Conn
	given [][]byte
}

func (k *kept) Write(p []byte) (int, error) {
	k.given = append(k.given, p)
	return k.Conn.Write(p)
}

func TestSecretIsOverwritten(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	stream := &kept{Conn: a}
	const params = `{"answer":"invented"}`
	m := &Message{Kind: KindRequest, ID: 7, Method: "files.secret", Params: []byte(params), Secret: true}
	sent := make(chan error, 1)
	go func() { sent <- NewConn(stream, Agreed{}).Send(m) }()
	in, err := NewConn(b, Agreed{}).Recv()
	if err != nil || in.Message == nil || in.Message.ID != 7 || in.Message.Method != m.Method || string(in.Message.Params) != params {
		t.Fatalf("got %+v, %v", in, err)
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	for _, buf := range append(stream.given, m.Params) {
		if len(bytes.Trim(buf, "\x00")) > 0 {
			t.Errorf("%q stays in memory", buf)
		}
	}
	m = &Message{Kind: KindResponse, ID: 7, Params: []byte(params), Secret: true}
	if err := NewConn(struct{ io.ReadWriteCloser }{a}, Agreed{}).Send(m); err == nil || m.Params[0] != 0 {
		t.Errorf("an invalid message: %v, %q", err, m.Params)
	}
}
