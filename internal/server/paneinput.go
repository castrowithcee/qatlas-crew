package server

import (
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() {
	methods[api.MethodPaneInputSet] = handle((*client).paneInputSet)
	methods[api.MethodSpaceMoveBlock] = handle((*client).spaceMoveBlock)
	methods[api.MethodPaneClearAgentAuthority] = handle((*client).paneClearAgentAuthority)
	methods[api.MethodPaneReleaseAgent] = handle((*client).paneReleaseAgent)
}

func (c *client) spaceMoveBlock(p api.SpaceMoveBlock) (any, error) {
	return c.change(func(s *state.Session) error { return s.MoveSpaces(p.Spaces, p.Before) })
}

func (c *client) paneInputSet(p api.PaneInputSet) (any, error) {
	if p.RightClick != api.RightClickMenu && p.RightClick != api.RightClickPane {
		return nil, invalid("the right button goes to menu or pane")
	}
	return nil, c.s.update(launch{}, func() error {
		target := c.s.panes[p.Pane]
		if target == nil {
			return c.s.noPane(p.Pane)
		}
		target.passRight = p.RightClick == api.RightClickPane
		return c.s.session.NotePane(p.Pane, state.EvPaneUpdated, 0)
	})
}

// input queues input for the program. It never waits for the program. While a
// prompt is edited it drops the input: later it could mean something else. A
// message that Crew sends by itself never costs any, see unclaimed.
func (p *pane) input(b []byte) error {
	p.touched()
	// An Enter that only chooses from a list leaves the prompt, so look before it.
	chooses := submits(b) && p.listOpen()
	passed, err := p.unclaimed(b)
	if err != nil {
		return err
	}
	if chooses && len(passed) > 0 {
		passed = passed[:len(passed)-1]
	}
	for _, b := range passed {
		p.notePasted(b)
	}
	return nil
}

// unclaimed returns what it has passed on. A message of Crew that is not in the
// field yet is given up for the input. Behind one that is, the input waits for
// the Enter.
func (p *pane) unclaimed(b []byte) (passed [][]byte, err error) {
	p.inMu.Lock()
	defer p.inMu.Unlock()
	p.typed = time.Now()
	passed = p.makeWay(len(b))
	switch c := p.claim; {
	case !c.valid():
	case c.own:
		c.held, c.size = append(c.held, b), c.size+len(b)
		return nil, nil
	default:
		return nil, errPaneBusy
	}
	if err := p.write(b); err != nil {
		return passed, err
	}
	return append(passed, b), nil
}

// write is input without regard to a claim. The caller holds p.inMu.
func (p *pane) write(b []byte) error {
	switch {
	case p.term != nil:
		_, err := p.term.Write(b)
		return err
	case p.ready:
		return errNotRunning
	}
	total := len(b)
	for _, e := range p.early {
		total += len(e)
	}
	if total > maxEarly {
		return pty.ErrInputFull
	}
	if len(b) > 0 {
		p.early = append(p.early, b)
	}
	return nil
}
