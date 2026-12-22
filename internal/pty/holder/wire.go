package holder

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

const (
	// version is the protocol version of this build, minVersion the oldest it
	// still speaks.
	version    = 1
	minVersion = 1

	maxFrame   = 8 << 20
	helloLimit = 64 << 10
	headerLen  = 5
	// chunk is the most output in one frame.
	chunk = 32 << 10
	// window is how much output may be on its way to a client that has not
	// read it.
	window = 256 << 10
	// helloTime is how long the other side may take for the negotiation.
	helloTime = 10 * time.Second
)

// Errors of this package, besides those of pty.
var (
	// ErrVersion is returned when client and host have no protocol version in
	// common.
	ErrVersion = errors.New("holder: no common protocol version")
	// ErrDisconnected means that the connection to the host is gone. The
	// program may still be running.
	ErrDisconnected = errors.New("holder: connection to the host lost")
	// ErrKeyInUse is returned by Start when the host has a program with the key.
	ErrKeyInUse = errors.New("holder: key in use")
	// ErrNoProgram is returned by Attach when the host has no program with the
	// key.
	ErrNoProgram = errors.New("holder: no such program")
	// ErrStopping is returned by Start while the host stops.
	ErrStopping = errors.New("holder: host is stopping")
	// ErrPosition is returned by Checkpoint for a position the host cannot
	// use: older than the last checkpoint or beyond the output.
	ErrPosition = errors.New("holder: invalid position")
	// ErrStateTooLarge is returned by Checkpoint for more than MaxState bytes.
	ErrStateTooLarge = errors.New("holder: checkpoint too large")

	errProtocol  = errors.New("holder: protocol violation")
	errOperation = errors.New("holder: unknown operation")
)

type frameType byte

const (
	frameControl frameType = 1
	frameOutput  frameType = 2
	frameInput   frameType = 3
	frameState   frameType = 4
	frameHistory frameType = 5
)

type wireError struct {
	Code    string `json:"code,omitempty"`
	Errno   int    `json:"errno,omitempty"` // host and client share the system
	Message string `json:"message"`
}

// codes are the errors that keep their identity over the connection.
var codes = []struct {
	code string
	err  error
}{
	{"closed", pty.ErrClosed},
	{"input_full", pty.ErrInputFull},
	{"no_foreground", pty.ErrNoForeground},
	{"unsupported", pty.ErrUnsupported},
	{"command_not_found", exec.ErrNotFound},
	{"version", ErrVersion},
	{"key_in_use", ErrKeyInUse},
	{"no_program", ErrNoProgram},
	{"stopping", ErrStopping},
	{"position", ErrPosition},
	{"unknown_operation", errOperation}, // tells a newer client what this host lacks
}

func encodeError(err error) *wireError {
	if err == nil {
		return nil
	}
	w := &wireError{Message: err.Error()}
	for _, c := range codes {
		if errors.Is(err, c.err) {
			w.Code = c.code
			break
		}
	}
	var no syscall.Errno
	if errors.As(err, &no) {
		w.Errno = int(no)
	}
	return w
}

// hostError is an error the host reported. It wraps what the host's error
// wrapped, as far as codes and system errors go.
type hostError struct {
	message string
	wrapped []error
}

func (e *hostError) Error() string   { return e.message }
func (e *hostError) Unwrap() []error { return e.wrapped }

func (w *wireError) decode() error {
	if w == nil {
		return nil
	}
	e := &hostError{message: w.Message}
	for _, c := range codes {
		if c.code == w.Code {
			e.wrapped = append(e.wrapped, c.err)
		}
	}
	if w.Errno != 0 {
		e.wrapped = append(e.wrapped, syscall.Errno(w.Errno))
	}
	return e
}

// conn frames a stream. Writes may come from several goroutines, reads from one.
type conn struct {
	rw     io.ReadWriteCloser
	wmu    sync.Mutex
	closed atomic.Bool
}

func (c *conn) close() {
	if c.closed.CompareAndSwap(false, true) {
		_ = c.rw.Close()
	}
}

func (c *conn) write(t frameType, payload []byte) error {
	buf := make([]byte, headerLen, headerLen+len(payload))
	binary.BigEndian.PutUint32(buf, uint32(len(payload)))
	buf[4] = byte(t)
	buf = append(buf, payload...)
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.closed.Load() {
		return io.ErrClosedPipe
	}
	_, err := c.rw.Write(buf)
	return err
}

func (c *conn) send(m *message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(b) > maxFrame {
		return fmt.Errorf("%w: message of %d bytes", errProtocol, len(b))
	}
	return c.write(frameControl, b)
}

func (c *conn) read(limit int) (frameType, []byte, error) {
	var h [headerLen]byte
	if _, err := io.ReadFull(c.rw, h[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(h[:4])
	if n > uint32(limit) {
		return 0, nil, fmt.Errorf("%w: frame of %d bytes", errProtocol, n)
	}
	// The buffer grows with the data that arrives, so an announced size
	// reserves nothing.
	var buf bytes.Buffer
	if _, err := io.CopyN(&buf, c.rw, int64(n)); err != nil {
		return 0, nil, err
	}
	return frameType(h[4]), buf.Bytes(), nil
}

func decode(b []byte) (*message, error) {
	m := new(message)
	if err := json.Unmarshal(b, m); err != nil {
		return nil, fmt.Errorf("%w: %v", errProtocol, err)
	}
	return m, nil
}

// readHello reads the first message, which must be op.
func (c *conn) readHello(op string) (*message, error) {
	t, b, err := c.read(helloLimit)
	if err != nil {
		return nil, err
	}
	m, err := decode(b)
	if err != nil || t != frameControl || m.Op != op {
		return nil, fmt.Errorf("%w: expected %s", errProtocol, op)
	}
	return m, nil
}

// welcome negotiates as the host.
func (c *conn) welcome(program string) error {
	defer time.AfterFunc(helloTime, c.close).Stop()
	m, err := c.readHello("hello")
	if err != nil {
		return err
	}
	answer := &message{Op: "welcome", Version: min(version, m.Version), MinVersion: minVersion, Program: program}
	if answer.Version < max(minVersion, m.MinVersion) {
		err = fmt.Errorf("%w: host has %d to %d, client %d to %d", ErrVersion, minVersion, version, m.MinVersion, m.Version)
		answer.Version, answer.Error = version, encodeError(err)
	}
	return errors.Join(err, c.send(answer))
}

// hello negotiates as the client and returns the program version of the host.
func (c *conn) hello(program string) (string, error) {
	defer time.AfterFunc(helloTime, c.close).Stop()
	if err := c.send(&message{Op: "hello", Version: version, MinVersion: minVersion, Program: program}); err != nil {
		return "", err
	}
	m, err := c.readHello("welcome")
	if err != nil {
		return "", err
	}
	if err := m.Error.decode(); err != nil {
		return "", err
	}
	if m.Version < minVersion || m.Version > version {
		return "", fmt.Errorf("%w: host chose %d", ErrVersion, m.Version)
	}
	return m.Program, nil
}
