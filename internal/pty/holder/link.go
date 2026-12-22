package holder

import "sync"

// link is a client's connection after its first exchange. Sending never
// blocks: a goroutine writes what is queued. The caller bounds the queue.
type link struct {
	c    *conn
	done chan struct{} // closed when the connection is gone

	mu      sync.Mutex
	filled  *sync.Cond
	out     []frame
	lastID  uint64
	replies map[uint64]chan *message
	closed  bool
}

type frame struct {
	t       frameType
	payload []byte
	message *message // instead of payload
}

func newLink(c *conn) *link {
	// The first exchange may have used a low id.
	l := &link{c: c, done: make(chan struct{}), lastID: 1, replies: map[uint64]chan *message{}}
	l.filled = sync.NewCond(&l.mu)
	return l
}

// run starts the goroutines. handle gets everything but replies.
func (l *link) run(handle func(frameType, []byte, *message)) {
	go l.write()
	go func() {
		defer close(l.done)
		defer l.close()
		for {
			t, b, err := l.c.read(maxFrame)
			if err != nil {
				return
			}
			var m *message
			if t == frameControl {
				if m, err = decode(b); err != nil {
					return
				}
				if m.Op == "reply" {
					l.answer(m)
					continue
				}
			}
			handle(t, b, m)
		}
	}()
}

func (l *link) answer(m *message) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if ch := l.replies[m.ID]; ch != nil {
		ch <- m // has room for the only reply
		delete(l.replies, m.ID)
	}
}

func (l *link) write() {
	for {
		l.mu.Lock()
		for len(l.out) == 0 && !l.closed {
			l.filled.Wait()
		}
		out := l.out
		l.out = nil
		closed := l.closed
		l.mu.Unlock()
		if closed {
			return
		}
		for _, f := range out {
			var err error
			if f.message != nil {
				err = l.c.send(f.message)
			} else {
				err = l.c.write(f.t, f.payload)
			}
			if err != nil {
				l.close()
				return
			}
		}
	}
}

// send queues frames that belong together. After the end of the connection it
// drops them.
func (l *link) send(frames ...frame) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed {
		l.out = append(l.out, frames...)
		l.filled.Signal()
	}
}

func (l *link) close() {
	l.mu.Lock()
	l.closed = true
	l.out = nil
	l.filled.Signal()
	l.mu.Unlock()
	l.c.close()
}

// call sends a request, with frames before it, and waits for the reply.
func (l *link) call(m *message, before ...frame) (*message, error) {
	ch := make(chan *message, 1)
	l.mu.Lock()
	l.lastID++
	m.ID = l.lastID
	l.replies[m.ID] = ch
	l.mu.Unlock()
	l.send(append(before, frame{message: m})...)
	select {
	case r := <-ch:
		return r, r.Error.decode()
	case <-l.done:
	}
	select { // the reply may have come just before the end
	case r := <-ch:
		return r, r.Error.decode()
	default:
		return nil, ErrDisconnected
	}
}
