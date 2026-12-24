package clienttest

import (
	"net"
	"sync/atomic"
	"time"
)

// line is the server's end of the connection.
type line struct {
	net.Conn
	dead atomic.Bool
}

// clientEnd is the other one.
type clientEnd struct {
	net.Conn
	line *line
}

// slowClose is how long it takes to get rid of an ssh that hangs.
const slowClose = 2 * time.Second

// Hang lets the server do nothing any more, without an end of the connection. As
// with ssh when the network is gone, the client can still send for a while, and
// closing its end takes slowClose.
func (s *Server) Hang() { s.line.dead.Store(true) }

func (l *line) Read(p []byte) (int, error) {
	for {
		n, err := l.Conn.Read(p)
		if err != nil || !l.dead.Load() {
			return n, err
		}
	}
}

func (l *line) Write(p []byte) (int, error) {
	if l.dead.Load() {
		return len(p), nil
	}
	return l.Conn.Write(p)
}

func (c *clientEnd) Close() error {
	if c.line.dead.Load() {
		time.Sleep(slowClose)
	}
	return c.Conn.Close()
}
