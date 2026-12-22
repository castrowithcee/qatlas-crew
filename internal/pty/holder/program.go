package holder

import (
	"errors"
	"fmt"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// program is a program the host holds.
type program struct {
	key    string
	term   pty.Terminal
	exited chan struct{} // closed once exit is set

	mu   sync.Mutex
	cond *sync.Cond // any change of the fields below
	hist history
	eof  bool      // all output has been read
	exit *wireExit // nil while the program runs
	// client is the attached session, nil if none. sent and acked are the
	// positions up to which it was sent output and has read it.
	client      *session
	sent, acked uint64
	// unconfirmed is set from the repetition of the history until the client
	// confirms that it survived it.
	unconfirmed bool
}

func newProgram(key string, term pty.Terminal, limit int, size pty.Size, s *session) *program {
	p := &program{key: key, term: term, exited: make(chan struct{}), hist: newHistory(limit, size), client: s}
	p.cond = sync.NewCond(&p.mu)
	go p.read()
	go p.wait()
	return p
}

// read collects output. It only waits for an attached client that is behind,
// so that a client reads everything and slows the program down as a terminal
// would. Without a client the oldest output gives way.
func (p *program) read() {
	buf := make([]byte, min(chunk, p.hist.limit))
	for {
		n, err := p.term.Read(buf)
		p.mu.Lock()
		for p.client != nil && p.hist.end()+uint64(n) > p.sent+uint64(len(buf)) {
			p.cond.Wait()
		}
		p.hist.append(buf[:n])
		p.eof = err != nil
		p.cond.Broadcast()
		p.mu.Unlock()
		if err != nil {
			return
		}
	}
}

func (p *program) wait() {
	res, err := p.term.Wait()
	e := &wireExit{Code: res.ExitCode, Signal: res.Signal}
	if err != nil {
		e.Error = err.Error()
	}
	p.mu.Lock()
	p.exit = e
	p.cond.Broadcast()
	p.mu.Unlock()
	close(p.exited)
}

func (p *program) result() *wireExit {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.exit
}

func (p *program) kill() error {
	err := p.term.Kill()
	<-p.exited
	return err
}

func (p *program) resize(size pty.Size) error {
	if err := p.term.Resize(size); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.hist.resize(size)
	return nil
}

func (p *program) checkpoint(s *session, pos uint64, state []byte, size pty.Size) error {
	if size.Cols == 0 || size.Rows == 0 {
		return errors.New("holder: invalid size")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client != s || pos > p.sent {
		return fmt.Errorf("%w: %d has not been sent", ErrPosition, pos)
	}
	return p.hist.checkpoint(pos, state, size)
}

// attach makes s the client in place of another and returns what to repeat.
// A client that went away before it confirmed the last repetition may have
// died of it, so there is none this time.
func (p *program) attach(s *session) *Replay {
	p.mu.Lock()
	old := p.client
	p.client = s
	withheld := p.unconfirmed
	if withheld {
		p.hist.forget()
	}
	r := p.hist.replay()
	r.Withheld = withheld
	p.unconfirmed = len(r.State) > 0 || len(r.Steps) > 0
	p.sent, p.acked = r.End, r.End
	p.cond.Broadcast()
	p.mu.Unlock()
	if old != nil {
		old.c.close()
	}
	return r
}

func (p *program) detach(s *session) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client == s {
		p.client = nil
		p.cond.Broadcast()
	}
}

func (p *program) confirm(s *session) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client == s {
		p.unconfirmed = false
	}
}

func (p *program) ack(s *session, pos uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client == s && pos > p.acked && pos <= p.sent {
		p.acked = pos
		p.cond.Broadcast()
	}
}

// news is what the client has to be told next.
type news struct {
	output []byte
	exit   *wireExit
	eof    bool
}

// next waits for news. It reports false when s is no longer the client.
// exitSent and eofSent tell what s knows about the end of the program.
func (p *program) next(s *session, exitSent, eofSent bool) (news, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for p.client == s {
		n := min(p.hist.end()-p.sent, p.acked+window-p.sent, chunk)
		switch {
		case p.exit != nil && !exitSent:
			return news{exit: p.exit}, true
		case n > 0:
			from := p.sent - p.hist.start
			p.sent += n
			p.cond.Broadcast()
			return news{output: append([]byte(nil), p.hist.data[from:from+n]...)}, true
		case p.eof && !eofSent && p.sent == p.hist.end():
			return news{eof: true}, true
		}
		p.cond.Wait()
	}
	return news{}, false
}
