package server

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty/holder"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() { methods[api.MethodPaneClear] = handle((*client).paneClear) }

// paneClear answers once the next server would see the pane as it is now, or,
// in the middle of a sequence of the program, leaves that to its end.
func (c *client) paneClear(p api.Target) (any, error) {
	pn, err := c.find(p.ID)
	if err != nil {
		return nil, err
	}
	return nil, pn.clear()
}

func (p *pane) clear() error {
	cleared, err := p.wipe()
	if !cleared || err != nil {
		return err
	}
	p.outputs.Add(1)
	p.saveCleared()
	poke(p.s.contents.wake) // the file must not keep the old lines
	// A popup is no part of the session and has nobody to tell.
	_ = p.s.update(launch{}, func() error { return p.s.session.NotePane(p.id, state.EvPaneCleared, 0) })
	p.show()
	return nil
}

// wipe clears the emulator and the text that waits read. It reports false if
// there is nothing to do, as on the alternate screen.
func (p *pane) wipe() (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.emu == nil {
		return false, errNotRunning
	}
	cleared, err := p.emu.Clear()
	if !cleared || err != nil {
		return false, err
	}
	p.auto.log.wipe()
	p.auto.wake()
	p.dirty, p.trail.owed = true, true
	p.printed++
	return true, nil
}

// saveCleared stores a checkpoint if one is owed. The clearing is not part of
// the output, so without it the next server would bring the old lines back.
func (p *pane) saveCleared() {
	p.inMu.Lock()
	term := p.term
	p.inMu.Unlock()
	if t, ok := term.(*holder.Terminal); ok {
		p.checkpoint(t)
	}
}
