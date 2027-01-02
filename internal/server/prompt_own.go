package server

import (
	"bytes"
	"errors"
	"regexp"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit"
)

const (
	// ownTime bounds how long the input of the user can wait for a message that Crew sends by itself.
	ownTime = 15 * time.Second
	// maxHeld is how much input is kept until then. What is more waits with its sender.
	maxHeld = 1 << 20
	// idleTries is how often the screen may not show that the agent is at rest.
	idleTries = 5
)

var (
	errTyped      = errors.New("somebody is at the input field")
	errScrolled   = errors.New("somebody reads further up")
	errUnreadable = errors.New("the input field of this agent cannot be read")
	errNotAtRest  = errors.New("the agent is not certainly at rest")
)

// enterKeys are the keys that send a prompt off, and with an escape in front, kept by $1, the one that does not.
var enterKeys = regexp.MustCompile(`(\x1b\r)|\r|\x1b\[13u`)

// A claim with own set is one of Crew itself, which nobody has asked for. Whoever wants the pane does not notice it: until
// its text is on the way, everybody else ends it, and from then on they wait for the Enter that follows at once.

// ownClaim takes the pane unless it had input within quiet.
func (p *pane) ownClaim(quiet time.Duration) (*promptPane, error) {
	c, err := func() (*claim, error) {
		p.inMu.Lock()
		defer p.inMu.Unlock()
		if time.Since(p.typed) < quiet {
			return nil, errTyped
		}
		c, err := p.newClaim(ownTime)
		if err == nil {
			c.own = true
		}
		return c, err
	}()
	if err != nil {
		return nil, err
	}
	return p.withClaim(c, nil), nil
}

// makeWay ends a claim of Crew that has not sent anything. It waits for the end of one that has if that holds no room for
// size bytes. It returns what it has passed on from one that took too long. The caller holds p.inMu, which is free while
// it waits.
func (p *pane) makeWay(size int) (passed [][]byte) {
	for c := p.claim; c != nil && c.own && !c.over; c = p.claim {
		if !c.placed || !c.valid() {
			return p.endClaim(c)
		}
		if c.size+size <= maxHeld {
			return nil
		}
		p.inMu.Unlock()
		select {
		case <-c.done:
		case <-time.After(time.Until(c.until)):
		}
		p.inMu.Lock()
	}
	return nil
}

// endClaim passes on what has waited for the end of the claim and returns it. Where a message of Crew is still in the
// field an Enter in that would send both off, so it is left out. The caller holds p.inMu.
func (p *pane) endClaim(c *claim) (passed [][]byte) {
	if c.over {
		return nil
	}
	c.over = true
	close(c.done)
	passed, c.held = c.held, nil
	for i, b := range passed {
		if c.own && c.placed && !c.clear {
			b = withoutEnter(b)
			passed[i] = b
		}
		if err := p.write(b); err != nil {
			p.s.log.Warn("input that had to wait was lost", "pane", p.id, "err", cause(err))
		}
	}
	return passed
}

// withoutEnter leaves out the keys that send a prompt off. Line breaks in a paste stay.
func withoutEnter(b []byte) (out []byte) {
	for len(b) > 0 {
		typed, pasted := b, []byte(nil)
		if at := bytes.Index(b, pasteStart); at >= 0 {
			typed, pasted = b[:at], b[at:]
		}
		out, b = append(out, enterKeys.ReplaceAll(typed, []byte("$1"))...), nil
		if end := bytes.Index(pasted, pasteEnd); end >= 0 {
			pasted, b = pasted[:end+len(pasteEnd)], pasted[end+len(pasteEnd):]
		}
		out = append(out, pasted...)
	}
	return out
}

// cleared notes that nothing of the message is in the field any more.
func (t *promptPane) cleared() {
	t.p.inMu.Lock()
	defer t.p.inMu.Unlock()
	t.claim.clear = true
}

func (p *pane) scrolledBack() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.emu == nil || p.emu.ScrollInfo().OffsetFromBottom > 0
}

// waits checks without a key that the agent is at rest in front of an empty field.
func (t *promptPane) waits(run uint64) error {
	if t.p.scrolledBack() { // looking would take the view to the end
		return errScrolled
	}
	if err := t.mayPrompt(foundAgent{runs: run}); err != nil {
		return err
	}
	if !t.readable() {
		return errUnreadable
	}
	s, err := t.Screen()
	if err != nil {
		return err
	}
	if !promptedit.Empty(s, promptedit.Kind(t.agent)) {
		return promptedit.ErrHolds
	}
	for range idleTries { // it is not to be seen while the agent draws
		if t.Idle() {
			return nil
		}
		if err := t.pause(frontAge); err != nil {
			return err
		}
	}
	return errNotAtRest
}

// sendOwn puts text into the empty field and sends it off, unless still has something against that by then. left says
// that the text, or some of it, stays in the field. Only what certainly is this text is taken out again.
func (t *promptPane) sendOwn(text string, still func() error) (left bool, err error) {
	kind := promptedit.Kind(t.agent)
	if err := promptedit.Fill(t, kind, text); err != nil {
		return t.hasPlaced(), err
	}
	if err := t.pause(orDefault(t.p.s.opts.AgentTimes.Delay, promptDelay)); err != nil {
		return true, err
	}
	if err := t.ends(text); err != nil {
		return true, err
	}
	no := still()
	if info, _ := t.p.about(); no == nil && info.AgentStatus != api.AgentIdle {
		no = errNotAtRest
	}
	if err := t.unblocked(); err != nil { // the keys would answer
		return true, err
	}
	if no != nil {
		if promptedit.Remove(t, kind, text) != nil {
			return true, no
		}
		t.cleared()
		return false, no
	}
	end, enter, err := t.encodeEnter()
	if err != nil {
		return true, err
	}
	if len(end) > 0 {
		if err := t.send(end); err != nil {
			return true, err
		}
	}
	if err := t.send(enter); err != nil {
		return true, err
	}
	t.cleared()
	return false, nil
}

// ends checks that the field still ends with text.
func (t *promptPane) ends(text string) error {
	for range idleTries { // the agent may still scroll there
		s, err := t.Screen()
		if err != nil || promptedit.Ends(s, promptedit.Kind(t.agent), text) {
			return err
		}
		if err := t.pause(frontAge); err != nil {
			return err
		}
	}
	return promptedit.ErrChanged
}

func (t *promptPane) hasPlaced() bool {
	t.p.inMu.Lock()
	defer t.p.inMu.Unlock()
	return t.claim.placed
}
