package server

import (
	"errors"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// temps is what the server knows of the temporary folders of terminals.
type temps struct {
	mu sync.Mutex // one sweep at a time
	// orphans are panes that are gone and whose folder may still be there,
	// guarded by mu.
	orphans map[state.ID]bool
	dying   map[state.ID]bool // closed, the program has not ended yet; guarded by Server.mu
}

// temp are the folders of this session, ok is false if there are none: without
// a name they could not be told apart from those of other sessions.
func (s *Server) temp() (t store.Temp, ok bool) {
	return store.Temp{Dir: s.opts.TempDir, Session: s.opts.Session}, s.opts.TempDir != "" && s.opts.Session != ""
}

// tempEnv makes the temporary folder of the pane and names it to the program.
// Without one the program keeps that of the system.
func (p *pane) tempEnv() []string {
	t, ok := p.s.temp()
	if !ok || p.launch.ended != nil || !p.s.terminalSettings().TempFolder {
		return nil
	}
	longest := p.s.opts.TempPathMax
	if longest == 0 {
		longest = store.TempPathMax
	}
	dir, err := t.Create(string(p.id), longest)
	if err != nil {
		p.s.log.Warn("the terminal uses the temporary folder of the system", "pane", p.id, "err", cause(err))
		return nil
	}
	if runtime.GOOS == "windows" {
		return []string{"TEMP=" + dir, "TMP=" + dir, "CLAUDE_CODE_TMPDIR=" + dir}
	}
	return []string{"TMPDIR=" + dir, "CLAUDE_CODE_TMPDIR=" + dir}
}

// enableImages lets the program show images, as the settings say. Temporary
// image files in the folder of the pane are removed once read, also for a
// program that has its images from an earlier server.
func (p *pane) enableImages(emu *vt.Emulator) {
	if p.s.terminalImages() {
		if err := emu.EnableImages(); err != nil {
			p.s.log.Warn("images are not available", "pane", p.id, "err", cause(err))
		}
	}
	if t, ok := p.s.temp(); ok {
		emu.AllowTemporary(func() string { return t.Usable(string(p.id)) })
	}
}

// sweepClosed is sweepTemps for panes that were just closed. A program that
// ended by itself may be one that a shutdown of the system ends shortly before
// the server, whose pane stays in the saved session: then the folder stays too.
func (s *Server) sweepClosed(closed []state.ID, exited bool) {
	if exited {
		select {
		case <-s.quit:
			return
		case <-time.After(settle):
		}
	}
	s.sweepTemps(closed...)
}

// sweepTemps removes the folders of the panes that are gone, those in closed
// among them, once no process of them runs any more. In doubt a folder stays.
func (s *Server) sweepTemps(closed ...state.ID) {
	t, ok := s.temp()
	if !ok {
		return
	}
	s.temps.mu.Lock()
	defer s.temps.mu.Unlock()
	for _, id := range closed {
		if _, err := os.Lstat(t.Path(string(id))); err == nil {
			s.temps.orphans[id] = true
		}
	}
	if len(s.temps.orphans) == 0 {
		return
	}
	open := s.terminals()
	found, err := s.searchLeftovers(open)
	if err != nil {
		s.log.Warn("temporary folders are kept, looking for processes failed", "err", cause(err))
		return
	}
	busy := map[state.ID]bool{} // known services run too
	for _, l := range found {
		busy[state.ID(l.Pane)] = true
	}
	s.mu.Lock()
	for id := range s.temps.dying {
		busy[id] = true
	}
	s.mu.Unlock()
	for id := range s.temps.orphans {
		if _, isOpen := open[id]; !isOpen {
			if busy[id] {
				continue
			}
			switch err := t.Remove(string(id)); {
			case errors.Is(err, store.ErrTempInUse):
				s.log.Info("a temporary folder is kept", "pane", id, "err", cause(err))
				continue
			case err != nil:
				s.log.Warn("removing a temporary folder failed", "pane", id, "err", cause(err))
				continue
			}
		}
		delete(s.temps.orphans, id)
	}
}

// sweepSoon is sweepTemps in the background.
func (s *Server) sweepSoon() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return
	}
	s.paneWork.Add(1)
	go func() {
		defer s.paneWork.Done()
		defer s.guard("temporary folders")
		s.sweepTemps()
	}()
}

// sweepEarlierTemps cleans up after earlier servers. It runs after their
// programs are taken over, and does nothing unless all panes that go on are
// known.
func (s *Server) sweepEarlierTemps() {
	t, ok := s.temp()
	s.held.mu.Lock()
	unsure := s.opts.Holder != nil && !s.held.complete
	s.held.mu.Unlock()
	if !ok || unsure || s.loaded != "" {
		return
	}
	var all []state.ID
	for _, pane := range t.Panes() {
		all = append(all, state.ID(pane))
	}
	s.paneWork.Add(1)
	go func() {
		defer s.paneWork.Done()
		defer s.guard("temporary folders")
		s.sweepTemps(all...)
	}()
}
