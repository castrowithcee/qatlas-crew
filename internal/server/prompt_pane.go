package server

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	// frontAge is how long a look at the program in front counts.
	frontAge = 100 * time.Millisecond
	// frontTries is how often another program may be seen in front before the
	// agent counts as gone: agents run commands of their own.
	frontTries = 3
)

var (
	errPaneBusy   = errors.New("a prompt is being edited in the pane, the input was dropped")
	errPromptTime = errors.New("reading or writing the prompt took too long")
	errClientGone = errors.New("the client has left")
)

// claim is the sole right to send input to a pane. It ends by itself, so that
// no fault can lock a pane. The claim of a pane is guarded by pane.inMu.
type claim struct {
	until time.Time
	last  string // the prompt last written, passed on from claim to claim
	// opened is the prompt last handed out for editing, and the run of its agent, passed on too.
	opened openedPrompt
	over   bool

	// own is set for a message that Crew sends by itself, see ownClaim.
	own    bool
	placed bool          // something of it has been sent
	clear  bool          // and nothing of that is in the field any more
	held   [][]byte      // input that waits for the end of the claim
	size   int           // of held
	done   chan struct{} // closed with the claim
}

type openedPrompt struct {
	run    uint64 // see pane.agentRun
	prompt promptedit.Prompt
}

func (c *claim) valid() bool { return c != nil && !c.over && time.Now().Before(c.until) }

// promptPane is a pane for package promptedit, as long as its claim lasts.
type promptPane struct {
	p     *pane
	claim *claim
	gone  <-chan struct{} // the client has left
	wake  chan struct{}   // capacity 1: there is output
	agent string
	// reported is set for an agent that is only known from its own report, such
	// as one behind ssh. Its field is never read.
	reported bool
	run      uint64    // see pane.agentRun
	looked   time.Time // at the program in front
}

// openPrompt claims the pane until close.
func (p *pane) openPrompt(gone <-chan struct{}) (*promptPane, error) {
	c, err := p.takeClaim()
	if err != nil {
		return nil, err
	}
	return p.withClaim(c, gone), nil
}

func (p *pane) withClaim(c *claim, gone <-chan struct{}) *promptPane {
	t := &promptPane{p: p, gone: gone, wake: make(chan struct{}, 1), claim: c}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.auto.waiters == nil {
		p.auto.waiters = map[chan struct{}]struct{}{}
	}
	p.auto.waiters[t.wake] = struct{}{}
	return t
}

func (p *pane) takeClaim() (*claim, error) {
	p.inMu.Lock()
	defer p.inMu.Unlock()
	p.typed = time.Now()
	p.makeWay(maxHeld + 1)
	return p.newClaim(promptTime)
}

// newClaim is called with p.inMu held.
func (p *pane) newClaim(most time.Duration) (*claim, error) {
	switch {
	case p.claim.valid():
		return nil, errPaneBusy
	case p.term == nil:
		return nil, errNotRunning
	}
	c := &claim{until: time.Now().Add(most), done: make(chan struct{})}
	if p.claim != nil {
		c.last, c.opened = p.claim.last, p.claim.opened
	}
	p.claim = c
	return c, nil
}

func (t *promptPane) close() {
	t.p.inMu.Lock()
	held := t.p.endClaim(t.claim)
	t.p.inMu.Unlock()
	for _, b := range held {
		t.p.notePasted(b)
	}
	t.p.mu.Lock()
	defer t.p.mu.Unlock()
	delete(t.p.auto.waiters, t.wake)
}

func (p *pane) lastPrompt() string {
	p.inMu.Lock()
	defer p.inMu.Unlock()
	return p.claim.last
}

func (p *pane) rememberPrompt(c *claim, text string) {
	p.inMu.Lock()
	defer p.inMu.Unlock()
	c.last = text
}

func (t *promptPane) rememberOpened(now promptedit.Prompt) {
	t.p.inMu.Lock()
	defer t.p.inMu.Unlock()
	t.claim.opened = openedPrompt{t.run, now}
}

// openedAs is the prompt handed out for editing with that revision, if the agent still runs and no other was handed
// out since.
func (t *promptPane) openedAs(rev string) (promptedit.Prompt, bool) {
	t.p.inMu.Lock()
	defer t.p.inMu.Unlock()
	o := t.claim.opened
	return o.prompt, o.run == t.run && revision(o.prompt.Text) == rev
}

// present checks that an agent is there and gets the input.
func (t *promptPane) present() error {
	agent, run := t.p.agentRun()
	if agent == "" {
		return errNoAgent
	}
	t.agent, t.run, t.reported = agent, run, t.p.agentReported()
	return t.inFront()
}

// unasked checks that the agent asks nothing.
func (t *promptPane) unasked() error {
	s, err := t.Screen() // the question must be in view
	if err != nil {
		return err
	}
	if t.p.asks(t.agent) || promptedit.Asks(s, promptedit.Kind(t.agent)) {
		return promptedit.ErrQuestion
	}
	return nil
}

// inFront checks that the agent the claim is about still gets the input.
func (t *promptPane) inFront() error {
	if time.Since(t.looked) < frontAge {
		return nil
	}
	t.p.inMu.Lock()
	term := t.p.term
	t.p.inMu.Unlock()
	if term == nil {
		return errNotRunning
	}
	for try := 1; ; try++ {
		if _, run := t.p.agentRun(); run != t.run {
			return errNoAgent
		}
		front, _ := lookAtProgram(term, t.p.s.opts.Agents)
		if front.Agent == t.agent || t.reported && front.Agent == "" && !front.Prompt && (front.Own || front.Other) {
			t.looked = time.Now()
			return nil
		}
		if try == frontTries {
			return errNoAgent
		}
		if err := t.pause(frontAge); err != nil {
			return err
		}
	}
}

// Idle reports whether the agent is certainly at rest: its status says so, and
// the screen shows it now. Seeing no sign of work is not enough.
func (t *promptPane) Idle() bool {
	if info, _ := t.p.about(); info.AgentStatus != api.AgentIdle {
		return false
	}
	in, ok := t.p.agentInput()
	if !ok {
		return false
	}
	ex := t.p.s.opts.Agents.Evaluate(t.agent, in)
	return ex.VisibleIdle && !ex.VisibleWorking && !ex.VisibleBlocker
}

// check reports why the prompt must not be touched any more.
func (t *promptPane) check() error {
	select {
	case <-t.p.quit:
		return errPaneEnded
	case <-t.gone:
		return errClientGone
	default:
	}
	t.p.inMu.Lock()
	defer t.p.inMu.Unlock()
	if !t.claim.valid() {
		return errPromptTime
	}
	return nil
}

// Screen returns the end of the output, which a scrolled back view goes to.
func (t *promptPane) Screen() (vt.Screen, error) {
	for {
		s, wait, err := t.screen()
		if err != nil || wait == 0 {
			return s, err
		}
		if err := t.Wait(wait); err != nil {
			return s, err
		}
	}
}

// screen returns how long to wait for the program if that is still drawing.
func (t *promptPane) screen() (s vt.Screen, wait time.Duration, err error) {
	p := t.p
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.emu == nil || p.auto.gone:
		return s, 0, errPaneEnded
	case p.held():
		return s, max(time.Until(p.heldUntil), time.Millisecond), nil
	}
	follow(p.emu)
	s, ok := p.look()
	if !ok {
		return s, 0, promptedit.ErrNoField
	}
	for y := range min(p.emu.EarlierRows(), s.Rows) { // a field there is not that of the agent
		s.Lines[y] = slices.Repeat([]vt.Cell{{Width: 1}}, s.Cols)
	}
	return s, 0, nil
}

func (t *promptPane) Keys(keys string) error { return t.send([]byte(keys)) }

func (t *promptPane) Paste(text string) error {
	b, err := t.encode(text)
	if err != nil {
		return err
	}
	return t.send(b)
}

func (t *promptPane) encode(text string) ([]byte, error) {
	t.p.mu.Lock()
	defer t.p.mu.Unlock()
	switch {
	case t.p.emu == nil:
		return nil, errPaneEnded
	case !t.p.emu.Modes().BracketedPaste:
		return nil, promptedit.ErrNoPaste // a line break would send the prompt
	}
	return t.p.emu.EncodePaste(text, inputTarget())
}

// insert pastes text once. Whether that may be done is decided with the mode
// that the paste is encoded for.
func (t *promptPane) insert(text string) error {
	if text == "" {
		return nil
	}
	b, err := t.encodeInsert(text)
	if err != nil {
		return err
	}
	return t.send(b)
}

func (t *promptPane) encodeInsert(text string) ([]byte, error) {
	t.p.mu.Lock()
	defer t.p.mu.Unlock()
	switch {
	case t.p.emu == nil:
		return nil, errPaneEnded
	case !t.p.emu.Modes().BracketedPaste && strings.Contains(text, "\n"):
		return nil, errPasteLines
	}
	return t.p.emu.EncodePaste(text, inputTarget())
}

// send passes input on. It fails if the program does not read: what is dropped
// then must not be missing in the middle.
func (t *promptPane) send(b []byte) error {
	if err := t.check(); err != nil {
		return err
	}
	if err := t.inFront(); err != nil {
		return err
	}
	if err := t.write(b); err != nil {
		return err
	}
	t.p.notePasted(b)
	return nil
}

func (t *promptPane) write(b []byte) error {
	t.p.inMu.Lock()
	defer t.p.inMu.Unlock()
	if !t.claim.valid() {
		return errPromptTime
	}
	t.claim.placed = true
	return t.p.write(b)
}

// Wait returns at the next output, at the latest after d.
func (t *promptPane) Wait(d time.Duration) error {
	select {
	case <-t.wake:
	case <-time.After(d):
	case <-t.p.quit:
	case <-t.gone:
	}
	return t.check()
}

// pause waits for d, whatever the program prints.
func (t *promptPane) pause(d time.Duration) error {
	for end := time.Now().Add(d); time.Now().Before(end); {
		if err := t.Wait(time.Until(end)); err != nil {
			return err
		}
	}
	return t.check()
}
