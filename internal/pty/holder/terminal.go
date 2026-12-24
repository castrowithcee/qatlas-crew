package holder

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// errGone is what Write and Resize return without a connection.
var errGone = fmt.Errorf("%w: %w", pty.ErrClosed, ErrDisconnected)

// Terminal is a program of the host. It implements pty.Terminal.
//
// When the connection ends, because the host ended, another client attached
// or Detach was called, Read (after the output received so far), Wait and Kill
// return ErrDisconnected, Write and Resize an error that is both pty.ErrClosed
// and ErrDisconnected.
type Terminal struct {
	l     *link
	ended chan struct{} // closed when the program has ended

	mu       sync.Mutex
	arrived  *sync.Cond
	buf      bytes.Buffer // received and not read, at most window bytes
	pos      uint64       // position up to which the caller has read
	acked    uint64
	eof      bool
	gone     bool // no connection
	exit     *wireExit
	inBytes  int // input the program has not taken
	inWrites int

	killOnce sync.Once
	killErr  error
}

var _ pty.Terminal = (*Terminal)(nil)

// newTerminal takes over a connection whose next output is at pos.
func newTerminal(c *conn, pos uint64) *Terminal {
	t := &Terminal{l: newLink(c), ended: make(chan struct{}), pos: pos, acked: pos}
	t.arrived = sync.NewCond(&t.mu)
	t.l.run(t.handle)
	go func() {
		<-t.l.done
		t.mu.Lock()
		defer t.mu.Unlock()
		t.gone = true
		t.arrived.Broadcast()
	}()
	return t
}

// handle must not wait for the caller, or a reply could not arrive.
func (t *Terminal) handle(ft frameType, b []byte, m *message) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case ft == frameOutput:
		t.buf.Write(b)
		t.arrived.Broadcast()
	case m == nil:
	case m.Op == "accepted":
		t.inBytes -= m.Bytes
		t.inWrites--
	case m.Op == "eof":
		t.eof = true
		t.arrived.Broadcast()
	case m.Op == "exit":
		t.finish(m.Exit)
	}
}

// finish records the end of the program. The caller holds t.mu.
func (t *Terminal) finish(e *wireExit) {
	if t.exit == nil && e != nil {
		t.exit = e
		close(t.ended)
	}
}

// Read implements pty.Terminal. After Attach it returns only output that is
// newer than the replay.
func (t *Terminal) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.buf.Len() == 0 {
		switch {
		case t.eof:
			return 0, io.EOF
		case t.gone:
			return 0, ErrDisconnected
		}
		t.arrived.Wait()
	}
	n, _ := t.buf.Read(p)
	t.pos += uint64(n)
	if t.pos-t.acked >= window/4 {
		t.acked = t.pos
		t.l.send(frame{message: &message{Op: "ack", Pos: t.pos}})
	}
	return n, nil
}

// Position is the position after the output Read has returned so far. For
// Checkpoint it counts only once the caller has processed that output.
func (t *Terminal) Position() uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.pos
}

// Write implements pty.Terminal.
func (t *Terminal) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case t.exit != nil:
		return 0, pty.ErrClosed
	case t.gone:
		return 0, errGone
	case len(p) == 0:
		return 0, nil
	case t.inWrites >= pty.InputQueueSize || t.inBytes+len(p) > pty.InputQueueBytes:
		return 0, pty.ErrInputFull
	}
	t.inWrites++
	t.inBytes += len(p)
	t.l.send(frame{t: frameInput, payload: bytes.Clone(p)})
	return len(p), nil
}

// hasEnded reports whether the program has.
func (t *Terminal) hasEnded() bool {
	select {
	case <-t.ended:
		return true
	default:
		return false
	}
}

// Resize implements pty.Terminal.
func (t *Terminal) Resize(size pty.Size) error {
	if size.Cols == 0 || size.Rows == 0 {
		return errors.New("holder: invalid size")
	}
	if t.hasEnded() {
		return pty.ErrClosed
	}
	w := wireSize(size)
	_, err := t.l.call(&message{Op: "resize", Size: &w})
	if errors.Is(err, ErrDisconnected) {
		return errGone
	}
	return err
}

// Foreground implements pty.Terminal.
func (t *Terminal) Foreground() (pty.Process, error) {
	ps, err := t.foreground("foreground")
	if err != nil {
		return pty.Process{}, err
	}
	return ps[0], nil
}

// ForegroundJob implements pty.Terminal.
func (t *Terminal) ForegroundJob() ([]pty.Process, error) { return t.foreground("job") }

// Place implements pty.Terminal.
func (t *Terminal) Place(id pty.ProcessID) (pty.Place, error) {
	if t.hasEnded() {
		return "", pty.ErrNoForeground
	}
	r, err := t.l.call(&message{Op: "place", Process: id})
	if err != nil {
		return "", err
	}
	return r.Place, nil
}

// Others implements pty.Terminal.
func (t *Terminal) Others() ([]pty.Process, error) {
	if t.hasEnded() {
		return nil, pty.ErrNoForeground
	}
	r, err := t.l.call(&message{Op: "others"})
	switch {
	case errors.Is(err, ErrDisconnected):
		return nil, fmt.Errorf("%w: %w", pty.ErrNoForeground, err)
	case err != nil:
		return nil, err
	}
	return processes(r.Processes), nil
}

func (t *Terminal) foreground(op string) ([]pty.Process, error) {
	if t.hasEnded() {
		return nil, pty.ErrNoForeground
	}
	r, err := t.l.call(&message{Op: op})
	switch {
	case errors.Is(err, ErrDisconnected):
		return nil, fmt.Errorf("%w: %w", pty.ErrNoForeground, err)
	case err != nil:
		return nil, err
	case len(r.Processes) == 0:
		return nil, pty.ErrNoForeground
	}
	return processes(r.Processes), nil
}

// Dir implements pty.Terminal.
func (t *Terminal) Dir() string {
	if t.hasEnded() {
		return ""
	}
	r, err := t.l.call(&message{Op: "dir"})
	if err != nil {
		return ""
	}
	return r.Dir
}

// Wait implements pty.Terminal.
func (t *Terminal) Wait() (pty.Result, error) {
	select {
	case <-t.ended:
	case <-t.l.done:
		if !t.hasEnded() {
			return pty.Result{ExitCode: -1}, ErrDisconnected
		}
	}
	return t.exit.result()
}

// Kill implements pty.Terminal. The host forgets the program with its history
// and result, so the key is free again.
func (t *Terminal) Kill() error {
	t.killOnce.Do(func() {
		r, err := t.l.call(&message{Op: "kill"})
		t.killErr = err
		if errors.Is(err, ErrDisconnected) {
			return
		}
		t.mu.Lock()
		if r != nil {
			t.finish(r.Exit)
		}
		t.eof = true
		t.arrived.Broadcast()
		t.mu.Unlock()
		t.l.close()
	})
	return t.killErr
}

// Detach closes the connection. The program goes on and can be attached to
// again. Input the host has not received yet is lost.
func (t *Terminal) Detach() { t.l.close() }

// Confirm tells the host that the caller has processed the replay of Attach.
// If the connection ends before, the next Attach gets no replay.
func (t *Terminal) Confirm() error {
	_, err := t.l.call(&message{Op: "confirm"})
	return err
}

// Checkpoint stores what the caller needs to rebuild the screen as it is after
// all output up to pos, a value of Position or Replay.End, with all sizes
// passed to Resize so far. size is the size of that screen. The host then
// drops everything before pos. If it fails, the last checkpoint stays.
func (t *Terminal) Checkpoint(pos uint64, state []byte, size pty.Size) error {
	if len(state) > MaxState {
		return ErrStateTooLarge
	}
	w := wireSize(size)
	_, err := t.l.call(&message{Op: "checkpoint", Pos: pos, Size: &w}, frame{t: frameState, payload: bytes.Clone(state)})
	return err
}
