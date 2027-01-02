package server

import (
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const (
	maxPattern = 4096
	// maxWaits bounds the waits one connection may have at a time.
	maxWaits   = 64
	maxTimeout = 1 << 40 // milliseconds, far below the overflow of a Duration
)

var (
	errTimeout   = errors.New("the wait timed out")
	errPaneEnded = errors.New("the program of the pane has ended")
)

func init() {
	methods[api.MethodPaneWait] = handle((*client).paneWait)
	errorCodes = append(errorCodes, []struct {
		err  error
		code string
	}{{errTimeout, api.CodeTimeout}, {errPaneEnded, api.CodePaneEnded}}...)
}

// automation is what a pane keeps for reads and waits. It is guarded by
// pane.mu.
type automation struct {
	log     textLog
	sent    *sendMark
	waiters map[chan struct{}]struct{}
	gone    bool     // there is no more output
	final   []string // the screen at the end, if anybody waited
}

// sendMark is where the output stood when a command or script last sent
// something.
type sendMark struct {
	pos    uint64
	screen []string // nil if nothing on the screen counts as old
}

// wake tells the waiters to look again. The caller holds p.mu.
func (a *automation) wake() {
	for ch := range a.waiters {
		poke(ch)
	}
}

// screenLines returns the screen as logical lines, without what was there before
// the program started. The caller holds p.mu.
func (p *pane) screenLines() []string {
	if p.emu == nil {
		return p.auto.final
	}
	text, err := p.emu.NewText(true)
	if err != nil {
		p.s.log.Warn("reading a screen failed", "pane", p.id, "err", err)
		return nil
	}
	return strings.Split(plainText(text), "\n")
}

// markSent is called before input of a command or script goes to the program.
func (p *pane) markSent() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.auto.sent = &sendMark{pos: p.auto.log.end(), screen: p.screenLines()}
}

// markCreated counts the start of a program as sent by the command or script
// that created the pane.
func (p *pane) markCreated() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.auto.sent == nil {
		p.auto.sent = &sendMark{}
	}
}

// ended is called when there is no more output to come. The caller holds p.mu.
func (p *pane) ended() {
	if len(p.auto.waiters) > 0 {
		p.auto.final = p.screenLines()
	}
	p.auto.gone = true
	p.auto.wake()
}

// search is one wait.
type search struct {
	p *pane
	// match returns where the last match in a line ends, -1 without one.
	match func(string) int
	from  uint64
	old   []string // screen lines that do not count
	wake  chan struct{}
	lost  bool
}

func matcher(p api.PaneWait) (func(string) int, error) {
	switch {
	case (p.Text == "") == (p.Regex == ""):
		return nil, invalid("one of text and regex is needed")
	case len(p.Text) > maxPattern || len(p.Regex) > maxPattern:
		return nil, invalid("the pattern is too long")
	case strings.Contains(p.Text, "\n"):
		return nil, invalid("the text spans lines")
	case p.Text != "":
		return func(line string) int {
			if i := strings.LastIndex(line, p.Text); i >= 0 {
				return i + len(p.Text)
			}
			return -1
		}, nil
	}
	re, err := regexp.Compile(p.Regex)
	if err != nil {
		return nil, invalid("regex: %v", err)
	}
	return func(line string) int {
		if all := re.FindAllStringIndex(line, -1); all != nil {
			return all[len(all)-1][1]
		}
		return -1
	}, nil
}

// begin registers the search and decides where it starts.
func (w *search) begin(after *uint64) error {
	w.p.mu.Lock()
	defer w.p.mu.Unlock()
	a := &w.p.auto
	switch {
	case after != nil && *after > a.log.end():
		return invalid("the position lies ahead of the output")
	case after != nil && (a.sent == nil || a.sent.pos != *after):
		w.from, w.old = *after, w.p.screenLines()
	case a.sent != nil:
		w.from, w.old = a.sent.pos, a.sent.screen
	default:
		w.from = a.log.end()
	}
	if a.waiters == nil {
		a.waiters = map[chan struct{}]struct{}{}
	}
	a.waiters[w.wake] = struct{}{}
	return nil
}

func (w *search) finish() {
	w.p.mu.Lock()
	defer w.p.mu.Unlock()
	delete(w.p.auto.waiters, w.wake)
}

// look searches what is new. ended reports that nothing more will come.
func (w *search) look() (res api.PaneMatch, done, ended bool) {
	w.p.mu.Lock()
	a := &w.p.auto
	if w.from < a.log.start {
		w.lost = w.lost || a.log.start > max(w.from, a.log.wiped)
		w.from = a.log.start
	}
	text, screen, ended := a.log.since(w.from), w.p.screenLines(), a.gone
	end := a.log.end()
	w.p.mu.Unlock()

	res = api.PaneMatch{Position: end, Lost: w.lost}
	pos := w.from
	for line := range strings.Lines(text) {
		pos += uint64(len(line))
		trimmed := strings.TrimRight(line, " \n")
		if w.match(trimmed) >= 0 {
			res.Matched, res.Line, res.Position = true, trimmed, min(pos, end)
			return res, true, ended
		}
		if strings.HasSuffix(line, "\n") {
			w.from = pos // an open line is searched again
		}
	}
	for i, line := range screen {
		if at := w.match(line); at >= 0 && at > w.known(line, i == 0) {
			res.Matched, res.Line = true, line
			return res, true, ended
		}
	}
	return res, w.lost, ended
}

// known returns how much of the start of a screen line stood there before.
// The top line may be the rest of one that has partly scrolled out.
func (w *search) known(line string, top bool) (n int) {
	if w.old == nil {
		return -1
	}
	for _, old := range w.old {
		if top && strings.HasSuffix(old, line) {
			return len(line)
		}
		i := 0
		for i < len(line) && i < len(old) && line[i] == old[i] {
			i++
		}
		n = max(n, i)
	}
	return n
}

// run waits until there is a match, the output ends, the time is up or the
// connection ends.
func (w *search) run(timeout <-chan time.Time, gone <-chan struct{}) (any, error) {
	defer w.finish()
	late := false
	for {
		res, done, ended := w.look()
		switch {
		case done:
			res.Line, _ = lastText(res.Line, 0, maxReadText)
			return res, nil
		case ended:
			return nil, errPaneEnded
		case late:
			return nil, errTimeout
		}
		select {
		case <-w.wake:
		case <-timeout:
			late = true // one more look
		case <-gone:
			return nil, errPaneEnded // nobody hears this
		}
	}
}

// deferred is a result that takes its time. The client is answered when it
// returns, and may send other requests meanwhile.
type deferred func() (any, error)

func (c *client) paneWait(p api.PaneWait) (any, error) {
	match, err := matcher(p)
	if err != nil {
		return nil, err
	}
	if p.TimeoutMS < 0 || p.TimeoutMS > maxTimeout {
		return nil, invalid("timeout out of range")
	}
	pn, err := c.find(p.Pane)
	if err != nil {
		return nil, err
	}
	if c.waits.Add(1) > maxWaits {
		c.waits.Add(-1)
		return nil, invalid("too many waits on one connection")
	}
	w := &search{p: pn, match: match, wake: make(chan struct{}, 1)}
	if err := w.begin(p.After); err != nil {
		c.waits.Add(-1)
		return nil, err
	}
	var timeout <-chan time.Time
	if p.TimeoutMS > 0 {
		timeout = time.After(time.Duration(p.TimeoutMS) * time.Millisecond)
	}
	return deferred(func() (any, error) {
		defer c.waits.Add(-1)
		return w.run(timeout, c.done)
	}), nil
}

// answerLater sends the response of a deferred result. It is called by the
// goroutine that reads requests.
func (c *client) answerLater(reply *proto.Message, fn deferred) {
	c.s.clientWork.Add(1)
	go func() {
		defer c.s.clientWork.Done()
		defer c.s.guard("waiting")
		res, err := fn()
		if err != nil {
			reply.Error = wireError(err)
		} else {
			reply.Result = encode(res)
		}
		if err := c.conn.Send(reply); err != nil {
			c.close()
		}
	}()
}

func waitTimeout(wg *sync.WaitGroup, d time.Duration) bool {
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}
