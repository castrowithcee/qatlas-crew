package files

import (
	"encoding/binary"
	"errors"
	"io"
	"sync"
)

// The packets of SFTP as far as lanes looks at them: the length, the kind and, but for the first two, the number of
// the request, which the answer repeats.
const (
	packetInit    = 1
	packetVersion = 2
	packetNumber  = 5
	packetHead    = 9
	// packetMost is the largest answer both clients take.
	packetMost = 256 << 10
	// ownNumbers marks the requests of the client of this package. Both clients count up from 1, and the kit marks
	// some of its own with the highest bit.
	ownNumbers = 1 << 30
)

var errPacket = errors.New("the service does not keep to the SFTP protocol")

// lanes lets two clients use one service, since sudo should ask only once.
type lanes struct {
	stream  io.ReadWriteCloser
	writing sync.Mutex
	own     *lane
	kit     *lane
	// version is the greeting of the service, set before the own client reads it. The other one gets it again.
	version []byte
}

// lane is the service as one of the clients sees it.
type lane struct {
	*io.PipeReader // the answers
	in             *io.PipeWriter
	all            *lanes
	part           []byte // of a packet that is not complete
}

// share returns two streams for one service. The first one has to begin and to get its greeting before the second is
// used. Both end with stream, which their Close leaves open.
func share(stream io.ReadWriteCloser) (own, forKit *lane) {
	l := &lanes{stream: stream}
	one := func() *lane {
		out, in := io.Pipe()
		return &lane{PipeReader: out, in: in, all: l}
	}
	l.own, l.kit = one(), one()
	go func() {
		err := l.read()
		_ = l.own.in.CloseWithError(err)
		_ = l.kit.in.CloseWithError(err)
	}()
	return l.own, l.kit
}

// read passes on the answers until the service ends. A client that is gone misses its own.
func (l *lanes) read() error {
	head := make([]byte, 4)
	for {
		if _, err := io.ReadFull(l.stream, head); err != nil {
			return err
		}
		size := binary.BigEndian.Uint32(head)
		if size < packetHead-4 || size > packetMost {
			return errPacket
		}
		packet := make([]byte, 4+size)
		copy(packet, head)
		if _, err := io.ReadFull(l.stream, packet[4:]); err != nil {
			return err
		}
		number := binary.BigEndian.Uint32(packet[packetNumber:])
		switch {
		case packet[4] == packetVersion && l.version != nil:
			return errPacket
		case packet[4] == packetVersion:
			l.version = packet
			_, _ = l.own.in.Write(packet)
		case number&ownNumbers != 0:
			binary.BigEndian.PutUint32(packet[packetNumber:], number&^ownNumbers)
			_, _ = l.own.in.Write(packet)
		default:
			_, _ = l.kit.in.Write(packet)
		}
	}
}

// Write takes what a client sends and passes on whole packets.
func (l *lane) Write(p []byte) (int, error) {
	l.part = append(l.part, p...)
	for len(l.part) >= 4 {
		size := 4 + int(binary.BigEndian.Uint32(l.part))
		if len(l.part) < size {
			break
		}
		if err := l.send(l.part[:size]); err != nil {
			return 0, err
		}
		l.part = l.part[:copy(l.part, l.part[size:])]
	}
	return len(p), nil
}

func (l *lane) send(packet []byte) error {
	switch first := len(packet) > 4 && packet[4] == packetInit; {
	case l == l.all.kit && first:
		_, err := l.in.Write(l.all.version)
		return err
	case l == l.all.own && !first && len(packet) >= packetHead:
		number := binary.BigEndian.Uint32(packet[packetNumber:])
		binary.BigEndian.PutUint32(packet[packetNumber:], number|ownNumbers)
	}
	l.all.writing.Lock()
	defer l.all.writing.Unlock()
	_, err := l.all.stream.Write(packet)
	return err
}
