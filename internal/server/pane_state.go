// Input handling follows herdr (src/server/pane_input.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

func (p *pane) setAlternate(alt bool) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	if p.alt != alt {
		p.alt = alt
		poke(p.resized)
	}
}

func (p *pane) setFocused(focused bool) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	if p.focused != focused {
		p.focused = focused
		poke(p.refocus)
	}
}

func (p *pane) isFocused() bool {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	return p.focused
}

func (p *pane) reportFocus(gained bool) {
	var report []byte
	p.mu.Lock()
	if p.emu != nil {
		report = p.emu.EncodeFocus(gained)
	}
	p.mu.Unlock()
	p.report(report)
}

// report tells the program something that is no input of anybody. It gets
// through a claim, because the program is told only once. It is dropped like a
// reply if the program does not read.
func (p *pane) report(b []byte) {
	if len(b) == 0 {
		return
	}
	p.inMu.Lock()
	defer p.inMu.Unlock()
	_ = p.write(b)
}

// withEmulator runs fn on the emulator and shows what it changed.
func (p *pane) withEmulator(fn func(*vt.Emulator) error) error {
	select {
	case <-p.emuReady:
	case <-p.quit:
		return errNotRunning
	}
	p.mu.Lock()
	if p.emu == nil {
		p.mu.Unlock()
		return errNotRunning
	}
	err := fn(p.emu)
	p.dirty = true // an unchanged screen makes no frame
	p.mu.Unlock()
	p.show()
	return err
}

// follow returns a scrolled back view to the end of the output.
func follow(emu *vt.Emulator) {
	if emu.ScrollInfo().OffsetFromBottom > 0 {
		emu.SetScrollOffset(0)
	}
}

// send passes input of the user to the program.
func (p *pane) send(b []byte) error {
	// Without an emulator there is no view to move: input decides on its own.
	_ = p.withEmulator(func(emu *vt.Emulator) error {
		follow(emu)
		return nil
	})
	return p.input(b)
}

// focused lists the panes that a client with a focused terminal has focused.
// The caller holds s.mu.
func (s *Server) focused() map[state.ID]bool {
	out := map[state.ID]bool{}
	for c := range s.clients {
		if !c.inFront() || c.blurred {
			continue
		}
		if v, err := s.session.View(c.id); err == nil {
			out[v.Pane] = true
		}
	}
	return out
}

// copied passes text a program put on the clipboard to the client in the foreground.
func (s *Server) copied(pane state.ID, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if to := s.foreground(); to != nil {
		to.clip = &api.Event{Pane: pane, Text: text}
		poke(to.wake)
	}
}

// bellGap is the shortest time between two bells for a client.
const bellGap = 100 * time.Millisecond

// rang passes the bell of a program to the client in the foreground.
func (s *Server) rang(pane state.ID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if to := s.foreground(); to != nil && time.Since(to.rangAt) >= bellGap {
		to.bell, to.rangAt = &api.Event{Pane: pane}, time.Now()
		poke(to.wake)
	}
}

// paneChanged tells clients about a new title, directory or status.
func (s *Server) paneChanged(id state.ID) {
	_ = s.update(launch{}, func() error { s.dropOldName(id); return s.session.NotePane(id, state.EvPaneUpdated, 0) })
}

// removePane forgets a pane that is no longer in the session and ends its
// program. The caller holds s.mu.
func (s *Server) removePane(p *pane) {
	delete(s.panes, p.id)
	for c := range s.clients {
		delete(c.seen, p.id)
		delete(c.insets, p.id)
	}
	p.close()
}
