package pty

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// gatedWriter blocks every write until released and records them.
type gatedWriter struct {
	gate chan struct{}
	mu   sync.Mutex
	got  []string
}

func (g *gatedWriter) Write(p []byte) (int, error) {
	<-g.gate
	g.mu.Lock()
	g.got = append(g.got, string(p))
	g.mu.Unlock()
	return len(p), nil
}

func (g *gatedWriter) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.got)
}

func TestInputQueueFullAndOrder(t *testing.T) {
	w := &gatedWriter{gate: make(chan struct{})}
	q := newInputQueue(w, 4)
	defer q.Close()
	var full, accepted int
	// One entry is taken by the stuck delivery, four wait in the queue.
	for i := 0; i < 10; i++ {
		if _, err := q.Write([]byte{byte('a' + i)}); errors.Is(err, ErrInputFull) {
			full++
		} else if err != nil {
			t.Fatal(err)
		} else {
			accepted++
		}
	}
	if full < 5 {
		t.Fatalf("only %d writes reported a full queue", full)
	}
	close(w.gate)
	testutil.WaitFor(t, 5*time.Second, "queued input delivered", func() bool { return w.count() == accepted })
	w.mu.Lock()
	defer w.mu.Unlock()
	if accepted < 4 {
		t.Fatalf("only %d writes accepted", accepted)
	}
	for i, s := range w.got {
		if s != string(rune('a'+i)) {
			t.Fatalf("out of order: %v", w.got)
		}
	}
}

func TestInputQueueBoundsBytes(t *testing.T) {
	w := &gatedWriter{gate: make(chan struct{})}
	q := newInputQueue(w, 100)
	defer q.Close()
	part := make([]byte, InputQueueBytes/2)
	for i := range 3 {
		if _, err := q.Write(part); (i == 2) != errors.Is(err, ErrInputFull) {
			t.Fatalf("write %d: %v", i, err)
		}
	}
	close(w.gate)
	testutil.WaitFor(t, 5*time.Second, "room after delivery", func() bool {
		_, err := q.Write(part)
		return err == nil
	})
}

func TestInputQueueClosed(t *testing.T) {
	q := newInputQueue(&gatedWriter{gate: make(chan struct{})}, 4)
	q.Close()
	q.Close()
	if _, err := q.Write([]byte("x")); !errors.Is(err, ErrClosed) {
		t.Fatalf("got %v, want ErrClosed", err)
	}
}

func TestInputQueueCopiesInput(t *testing.T) {
	w := &gatedWriter{gate: make(chan struct{})}
	q := newInputQueue(w, 4)
	defer q.Close()
	buf := []byte("ab")
	q.Write(buf)
	buf[0] = 'z'
	close(w.gate)
	testutil.WaitFor(t, 5*time.Second, "delivery", func() bool { return w.count() == 1 })
	if w.got[0] != "ab" {
		t.Fatalf("queue kept the caller's buffer: %q", w.got[0])
	}
}
