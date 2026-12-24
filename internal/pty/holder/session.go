package holder

import (
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

const (
	// maxRequests bounds the requests of one connection that run at once.
	maxRequests = 8
	// inputRetry is how often input is offered to a terminal whose queue is
	// full.
	inputRetry = 10 * time.Millisecond
)

// session serves one connection of a client.
type session struct {
	h *host
	c *conn
	p *program // set by start or attach

	input   chan []byte
	pending chan struct{} // one entry per request that runs
	inBytes atomic.Int64  // taken and not yet delivered
	state   []byte        // from a state frame, for the checkpoint behind it
}

func serveConn(h *host, c *conn) {
	if err := c.welcome(h.opts.Version); err != nil {
		if !errors.Is(err, io.EOF) { // proto.Listen looks for a live host this way
			h.log.Warn("negotiation failed", "err", err)
		}
		return
	}
	s := &session{
		h: h, c: c,
		input: make(chan []byte, pty.InputQueueSize), pending: make(chan struct{}, maxRequests),
	}
	defer func() {
		close(s.input)
		if s.p != nil {
			s.p.detach(s)
		}
	}()
	for {
		t, b, err := c.read(maxFrame)
		if err == nil {
			err = s.handle(t, b)
		}
		if errors.Is(err, errProtocol) {
			h.log.Warn("closing a connection", "err", err)
		}
		if err != nil {
			return
		}
	}
}

// handle returns an error if the connection has to end.
func (s *session) handle(t frameType, b []byte) error {
	switch t {
	case frameControl:
		m, err := decode(b)
		if err != nil {
			return err
		}
		return s.request(m)
	case frameInput:
		return s.takeInput(b)
	case frameState:
		s.state = b
	}
	return nil
}

func (s *session) takeInput(b []byte) error {
	if s.p == nil {
		return fmt.Errorf("%w: input without a program", errProtocol)
	}
	if s.inBytes.Add(int64(len(b))) <= pty.InputQueueBytes {
		select {
		case s.input <- b:
			return nil
		default:
		}
	}
	return fmt.Errorf("%w: more input than allowed", errProtocol)
}

// deliver passes input on. The program's own queue may be full: the client
// has been told that the input was taken, so it is offered again. After the
// connection has ended, only what the program takes at once is delivered.
func (s *session) deliver() {
	for b := range s.input {
		for {
			_, err := s.p.term.Write(b)
			if !errors.Is(err, pty.ErrInputFull) {
				break // taken, or the program has ended
			}
			if s.c.closed.Load() {
				return
			}
			time.Sleep(inputRetry)
		}
		s.inBytes.Add(-int64(len(b)))
		_ = s.c.send(&message{Op: "accepted", Bytes: len(b)})
	}
}

// pump sends output and the end of the program.
func (s *session) pump() {
	exitSent, eofSent := false, false
	for !exitSent || !eofSent {
		n, ok := s.p.next(s, exitSent, eofSent)
		if !ok {
			return
		}
		var err error
		switch {
		case n.exit != nil:
			exitSent = true
			err = s.c.send(&message{Op: "exit", Exit: n.exit})
		case n.eof:
			eofSent = true
			err = s.c.send(&message{Op: "eof"})
		default:
			err = s.c.write(frameOutput, n.output)
		}
		if err != nil {
			s.c.close()
			return
		}
	}
}

// request handles a control message. What must keep its place among input and
// size changes runs at once, the rest beside it.
func (s *session) request(m *message) error {
	switch m.Op {
	case "start", "attach":
		return s.begin(m)
	case "ack", "resize", "checkpoint", "confirm", "kill", "dir", "foreground", "job", "place", "others":
		if s.p == nil {
			return s.reply(m, &message{}, errors.New("holder: no program on this connection"))
		}
	}
	switch m.Op {
	case "ack":
		s.p.ack(s, m.Pos)
	case "resize":
		return s.reply(m, &message{}, s.p.resize(m.size()))
	case "checkpoint":
		state := s.state
		s.state = nil
		return s.reply(m, &message{}, s.p.checkpoint(s, m.Pos, state, m.size()))
	case "confirm":
		s.p.confirm(s)
		return s.reply(m, &message{}, nil)
	case "list":
		return s.reply(m, &message{Programs: s.h.list()}, nil)
	case "kill", "dir", "foreground", "job", "place", "others", "stop":
		s.pending <- struct{}{}
		s.h.work.Go(func() {
			defer func() { <-s.pending }()
			s.h.guard(s.c, func() { s.background(m) })
		})
	default:
		if m.ID != 0 {
			return s.reply(m, &message{}, fmt.Errorf("%w %.32q", errOperation, m.Op))
		}
	}
	return nil
}

func (s *session) background(m *message) {
	var err error
	r := &message{}
	switch m.Op {
	case "kill":
		err = s.p.kill()
		r.Exit = s.p.result()
		s.h.forget(s.p)
	case "dir":
		r.Dir = s.p.term.Dir()
	case "foreground":
		var one pty.Process
		if one, err = s.p.term.Foreground(); err == nil {
			r.Processes = wireProcesses([]pty.Process{one})
		}
	case "job":
		var job []pty.Process
		job, err = s.p.term.ForegroundJob()
		r.Processes = wireProcesses(job)
	case "place":
		r.Place, err = s.p.term.Place(m.Process)
	case "others":
		var others []pty.Process
		others, err = s.p.term.Others()
		r.Processes = wireProcesses(others)
	case "stop":
		s.h.killAll()
		defer s.h.leave()
	}
	if s.reply(m, r, err) != nil {
		s.c.close()
	}
}

func (s *session) reply(m, r *message, err error) error {
	r.Op, r.ID, r.Error = "reply", m.ID, encodeError(err)
	err = s.c.send(r)
	if errors.Is(err, errProtocol) { // the answer is too large
		err = s.c.send(&message{Op: "reply", ID: m.ID, Error: encodeError(err)})
	}
	return err
}

// begin ties the connection to a program. The first answer goes out before
// any output.
func (s *session) begin(m *message) error {
	if s.p != nil {
		return fmt.Errorf("%w: second program on a connection", errProtocol)
	}
	var err error
	if m.Op == "start" {
		if m.Launch == nil {
			return fmt.Errorf("%w: start without a program", errProtocol)
		}
		if s.p, err = s.h.start(m.Key, m.Launch.options(), s); err != nil {
			return s.reply(m, &message{}, err)
		}
		err = s.reply(m, &message{}, nil)
	} else {
		if s.p, err = s.h.find(m.Key); err != nil {
			return s.reply(m, &message{}, err)
		}
		err = s.repeat(m, s.p.attach(s))
	}
	if err != nil {
		return err
	}
	s.h.work.Go(func() { s.h.guard(s.c, s.pump) })
	s.h.work.Go(func() { s.h.guard(s.c, s.deliver) })
	return nil
}

// repeat sends the history.
func (s *session) repeat(m *message, r *Replay) error {
	err := s.reply(m, &message{Replay: &wireReplay{
		Pos: r.Pos, Size: wireSize(r.Size), State: len(r.State) > 0, Lost: r.Lost, Withheld: r.Withheld,
	}}, nil)
	if err == nil && len(r.State) > 0 {
		err = s.c.write(frameState, r.State)
	}
	for _, step := range r.Steps {
		if err == nil && step.Size != (pty.Size{}) {
			size := wireSize(step.Size)
			err = s.c.send(&message{Op: "size", Size: &size})
		}
		for b := step.Data; err == nil && len(b) > 0; b = b[min(chunk, len(b)):] {
			err = s.c.write(frameHistory, b[:min(chunk, len(b))])
		}
	}
	if err != nil {
		return err
	}
	return s.c.send(&message{Op: "live", Pos: r.End})
}
