package proto

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Incoming is one received frame that carries data: exactly one field is set.
type Incoming struct {
	Message    *Message
	Screen     *Screen
	Image      *ImageChunk
	Placements *Placements
}

// Conn is a negotiated connection. Send methods may be called from several
// goroutines, Recv from one.
type Conn struct {
	rw     io.ReadWriteCloser
	agreed Agreed

	wmu      sync.Mutex
	lastRead atomic.Int64 // unix nanoseconds of the last frame read
	pinging  atomic.Bool
	done     chan struct{}
	once     sync.Once
}

// NewConn wraps a stream after a successful negotiation.
func NewConn(rw io.ReadWriteCloser, a Agreed) *Conn {
	c := &Conn{rw: rw, agreed: a, done: make(chan struct{})}
	c.lastRead.Store(time.Now().UnixNano())
	return c
}

// Agreed returns the negotiated version and capabilities.
func (c *Conn) Agreed() Agreed { return c.agreed }

// Close closes the stream. It is safe to call more than once.
func (c *Conn) Close() error {
	var err error
	c.once.Do(func() {
		close(c.done)
		err = c.rw.Close()
	})
	return err
}

func (c *Conn) write(t FrameType, p []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	return WriteFrame(c.rw, t, p)
}

// Send writes a control message.
func (c *Conn) Send(m *Message) error {
	b, err := EncodeMessage(m)
	if err != nil {
		return err
	}
	return c.write(FrameControl, b)
}

// SendScreen writes a screen frame. A delta needs the agreed CapScreenDelta.
func (c *Conn) SendScreen(s *Screen) error {
	if s.Delta && !c.agreed.Has(CapScreenDelta) {
		return fmt.Errorf("%w: delta without the capability", ErrBadScreen)
	}
	if s.MousePixels && !c.agreed.Has(CapPixelMouse) {
		plain := *s
		plain.MousePixels = false
		s = &plain
	}
	if s.AllKeys && !c.agreed.Has(CapAllKeys) {
		plain := *s
		plain.AllKeys = false
		s = &plain
	}
	if s.Cursor.Shape == CursorDefault && !c.agreed.Has(CapCursorDefault) {
		plain := *s
		plain.Cursor.Shape = CursorBlock
		s = &plain
	}
	if !c.agreed.Has(CapScreenMatches) {
		s = unmarked(s)
	}
	var links *linkTable
	if c.agreed.Has(CapScreenLinks) {
		links = &linkTable{}
	}
	b, err := encodeScreen(s, links)
	if err != nil {
		return err
	}
	return c.write(FrameScreen, b)
}

// SendImageChunk writes a part of an image. It needs the agreed
// CapScreenImages. The pixels are written without being copied.
func (c *Conn) SendImageChunk(m *ImageChunk) error {
	if !c.agreed.Has(CapScreenImages) {
		return fmt.Errorf("%w: image without the capability", ErrBadImage)
	}
	if err := m.validate(); err != nil {
		return err
	}
	head := appendChunkHead(make([]byte, headerLen), m)
	binary.BigEndian.PutUint32(head, uint32(len(head)-headerLen+len(m.Data)))
	head[4] = byte(FrameImage)
	c.wmu.Lock()
	defer c.wmu.Unlock()
	frame := net.Buffers{head, m.Data}
	_, err := frame.WriteTo(c.rw)
	return err
}

// SendPlacements writes the placements of a pane. It needs the agreed
// CapScreenImages.
func (c *Conn) SendPlacements(p *Placements) error {
	if !c.agreed.Has(CapScreenImages) {
		return fmt.Errorf("%w: placements without the capability", ErrBadImage)
	}
	b, err := EncodePlacements(p)
	if err != nil {
		return err
	}
	return c.write(FramePlacements, b)
}

// Recv returns the next message, screen or image frame. Heartbeat frames are handled
// inside. Any error, including a malformed frame, closes this connection and
// nothing else.
func (c *Conn) Recv() (*Incoming, error) {
	for {
		in, err := c.recvOne()
		if err != nil {
			_ = c.Close()
			return nil, err
		}
		if in != nil {
			return in, nil
		}
	}
}

func (c *Conn) recvOne() (*Incoming, error) {
	t, p, err := ReadFrame(c.rw)
	if err != nil {
		return nil, err
	}
	c.lastRead.Store(time.Now().UnixNano())
	switch t {
	case FramePing:
		return nil, c.write(FramePong, nil)
	case FramePong:
		return nil, nil
	case FrameControl:
		m, err := DecodeMessage(p)
		return &Incoming{Message: m}, err
	case FrameScreen:
		return c.decodeScreen(p)
	case FrameImage, FramePlacements:
		return c.decodeImages(t, p)
	}
	return nil, ErrBadFrame
}

func (c *Conn) decodeScreen(p []byte) (*Incoming, error) {
	if len(p) > 0 && p[0]&kindLinks != 0 && !c.agreed.Has(CapScreenLinks) {
		return nil, fmt.Errorf("%w: links without the capability", ErrBadScreen)
	}
	s, err := DecodeScreen(p)
	return &Incoming{Screen: s}, err
}

func (c *Conn) decodeImages(t FrameType, p []byte) (*Incoming, error) {
	if !c.agreed.Has(CapScreenImages) {
		return nil, fmt.Errorf("%w: image frame without the capability", ErrBadImage)
	}
	if t == FrameImage {
		m, err := DecodeImageChunk(p)
		return &Incoming{Image: m}, err
	}
	m, err := DecodePlacements(p)
	return &Incoming{Placements: m}, err
}

// Heartbeat pings every interval and closes the connection when no frame
// arrived for timeout. It needs a Recv loop to see the pongs, and stops on
// Close.
func (c *Conn) Heartbeat(interval, timeout time.Duration) {
	go func() {
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-c.done:
				return
			case <-tick.C:
			}
			if time.Since(time.Unix(0, c.lastRead.Load())) > timeout {
				_ = c.Close()
				return
			}
			// A ping stuck in a full buffer must not stop the timeout check.
			if c.pinging.CompareAndSwap(false, true) {
				go func() {
					defer c.pinging.Store(false)
					if c.write(FramePing, nil) != nil {
						_ = c.Close()
					}
				}()
			}
		}
	}()
}
