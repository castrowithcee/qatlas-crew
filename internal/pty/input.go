package pty

import (
	"io"
	"sync"
	"sync/atomic"
)

// inputQueue decouples writers from a program that does not read its input.
// Write never blocks: it enqueues a copy, and one goroutine delivers entries
// in order. A stuck delivery therefore never holds up the output side.
type inputQueue struct {
	ch    chan []byte
	bytes atomic.Int64 // accepted and not yet delivered
	done  chan struct{}
	once  sync.Once
}

func newInputQueue(w io.Writer, size int) *inputQueue {
	q := &inputQueue{ch: make(chan []byte, size), done: make(chan struct{})}
	go q.drain(w)
	return q
}

func (q *inputQueue) drain(w io.Writer) {
	for {
		select {
		case b := <-q.ch:
			if _, err := w.Write(b); err != nil {
				q.Close()
				return
			}
			q.bytes.Add(-int64(len(b)))
		case <-q.done:
			return
		}
	}
}

// Write enqueues p. It returns ErrClosed after Close and ErrInputFull if the
// queue is full.
func (q *inputQueue) Write(p []byte) (int, error) {
	select {
	case <-q.done:
		return 0, ErrClosed
	default:
	}
	if len(p) == 0 {
		return 0, nil
	}
	n := int64(len(p))
	if q.bytes.Add(n) <= InputQueueBytes {
		select {
		case q.ch <- append([]byte(nil), p...):
			return len(p), nil
		default:
		}
	}
	q.bytes.Add(-n)
	return 0, ErrInputFull
}

// Close drops queued input and stops delivery. Safe to call more than once.
func (q *inputQueue) Close() { q.once.Do(func() { close(q.done) }) }
