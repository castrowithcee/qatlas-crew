package server

import (
	"bytes"
	"encoding/json"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	// stateFormat 2 has at most one pane in every tab. Format 1 is read as well,
	// see state.Saved.
	stateFormat = 2
	// saveEvery and settle together stay well below the five seconds of
	// changes that may be lost.
	saveEvery = 2 * time.Second
	// settle holds back the end of programs: a shutdown of the system ends
	// them shortly before it signals the server.
	settle = time.Second
)

// capture is the session as it was at one moment.
type capture struct {
	data   []byte
	panes  map[state.ID]bool
	exited []state.ID // panes whose programs ended since the last save
	recent bool       // the last of them only just did
}

// capture is called with s.mu held. Nothing here touches files.
func (s *Server) capture() capture {
	panes, ids := map[state.ID]state.SavedPane{}, map[state.ID]bool{}
	for id, p := range s.panes {
		ids[id] = true
		panes[id] = p.saved(s.stopping, s.signalled.Load())
	}
	data, _ := json.Marshal(state.Capture(s.session, panes)) // always encodes
	return capture{data: data, panes: ids, exited: slices.Clone(s.exited), recent: time.Since(s.lastExit) < settle}
}

// write saves c. With hold, nothing is written if all that changed is that
// programs have ended, which keeps their panes in the saved state. The caller
// holds s.saveMu, from before it took c.
func (s *Server) write(c capture, hold bool) {
	if s.files == nil || hold && onlyExits(s.files.Last(), c) {
		return
	}
	save := s.files.Save
	if onlyPlace(s.files.Last(), c.data) {
		save = s.files.Replace
	}
	if err := save(c.data); err != nil {
		if !s.saveFailed { // once, not at every retry
			s.log.Warn("saving the session failed", "err", cause(err))
		}
		s.saveFailed = true
		s.tell("The session could not be saved, see the log.")
		return
	}
	s.saveFailed, s.savedPanes = false, c.panes
	s.mu.Lock()
	s.exited = s.exited[min(len(c.exited), len(s.exited)):]
	loaded := s.loaded
	s.mu.Unlock()
	s.tell(loaded) // an earlier failure to save is over
}

// onlyExits reports whether closing the exited panes is all that leads from
// the saved data to c. What follows the clients, which a shutdown ends as well,
// does not count.
func onlyExits(saved []byte, c capture) bool {
	var before, now state.Saved
	if len(c.exited) == 0 || json.Unmarshal(saved, &before) != nil || before.Session == nil ||
		json.Unmarshal(c.data, &now) != nil {
		return false
	}
	for _, id := range c.exited {
		_ = before.Session.ClosePane(id) // newer than the save, or closed with another
		delete(before.Panes, id)
	}
	return bytes.Equal(content(before), content(now))
}

// onlyPlace reports whether data differs from the saved data in nothing but
// where the clients are, which is not worth keeping an older state for.
func onlyPlace(saved, data []byte) bool {
	if bytes.Equal(saved, data) { // the usual case, every few seconds
		return true
	}
	var before, now state.Saved
	return json.Unmarshal(saved, &before) == nil && before.Session != nil &&
		json.Unmarshal(data, &now) == nil && bytes.Equal(content(before), content(now))
}

// content is v without what follows the clients: the panes they used and sizes.
func content(v state.Saved) []byte {
	v.Session.Recent = nil
	for _, sp := range v.Session.Spaces {
		sp.Cols, sp.Rows, sp.OneTab = 0, 0, false
		for _, t := range sp.Tabs {
			t.Cols, t.Rows, t.Pane.Place = 0, 0, ""
		}
	}
	data, _ := json.Marshal(state.Capture(v.Session, v.Panes))
	return data
}

// tell makes a notice known to clients and to commands that look later.
func (s *Server) tell(notice string) {
	s.mu.Lock()
	changed := s.notice != notice
	s.notice = notice
	if changed {
		s.session.NoteNotice()
		s.wakeClients()
	}
	s.mu.Unlock()
	if changed {
		if err := store.WriteNotice(s.files.Dir, notice); err != nil {
			s.log.Warn("saving the notice failed", "err", cause(err))
		}
	}
}

// saveNew saves the session before the program of a new pane starts. A server
// that crashes right after could otherwise not tell where the program belongs.
func (s *Server) saveNew(id state.ID) {
	if s.files == nil {
		return
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if s.savedPanes[id] {
		return // saved together with another one
	}
	s.mu.Lock()
	stopping := s.stopping
	c := s.capture()
	s.mu.Unlock()
	if !stopping { // the last save is that of the stop
		s.write(c, false)
	}
}

// startSaving saves changes until the stop, and returns a channel that is
// closed when it has ended.
func (s *Server) startSaving() <-chan struct{} {
	done := make(chan struct{})
	if s.files == nil {
		close(done)
		return done
	}
	every := s.opts.SaveEvery
	if every <= 0 {
		every = saveEvery
	}
	go func() {
		defer close(done)
		defer s.guard("saving")
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-s.quit:
				return
			case <-tick.C:
			}
			s.readDirs()
			s.saveMu.Lock()
			s.mu.Lock()
			c := s.capture()
			s.mu.Unlock()
			s.write(c, c.recent)
			s.saveMu.Unlock()
			s.dropContents()
		}
	}()
	return done
}

// lastSave saves the session for good, before its programs end.
func (s *Server) lastSave() {
	s.saveMu.Lock()
	s.mu.Lock()
	s.stopping = true // the session does not change any more
	last := s.capture()
	s.mu.Unlock()
	s.write(last, s.signalled.Load())
	s.saveMu.Unlock()
	_ = s.followContents() // may have been switched off in the file just now
	s.dropContents()
	s.saveContents()
	s.saveEnded()
}

// restore loads the saved session and starts its panes. It is
// called once, before clients are accepted.
func (s *Server) restore() {
	if s.files == nil {
		return
	}
	var saved state.Saved
	notice := s.files.Load(func(raw json.RawMessage) error {
		var v state.Saved
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		if err := checkSaved(&v); err != nil {
			return err
		}
		saved = v
		return nil
	})
	if notice != "" {
		s.log.Warn("the saved session could not be loaded as it was")
	}
	// Always, to remove the notice of an earlier start.
	if err := store.WriteNotice(s.files.Dir, notice); err != nil {
		s.log.Warn("saving the notice failed", "err", cause(err))
	}
	s.mu.Lock()
	s.notice, s.loaded = notice, notice
	s.mu.Unlock()
	s.openContents(notice == "")
	if saved.Session != nil {
		s.revive(saved)
	}
}

// revive puts the panes of a saved session to work.
func (s *Server) revive(saved state.Saved) {
	var panes []*pane
	r := s.restartSettings()
	s.resumeGap = r.gap
	for _, sp := range saved.Session.Spaces {
		for _, t := range sp.Tabs {
			if t.Kind != state.KindTerminal {
				continue
			}
			id := t.Pane.ID
			p := newPane(s, id, s.savedLaunch(saved.Panes[id], r))
			p.env = s.paneEnv(sp.ID, t.ID, id)
			if typing := p.launch.was.typing; !typing.agent || len(typing.command) > 0 {
				p.tracker.RestoreSession(saved.Panes[id].Session)
			}
			panes = append(panes, p)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.session = saved.Session
	for _, p := range panes {
		s.panes[p.id] = p
	}
	s.sync(launch{}) // sizes the panes, which are all known already
	for _, p := range panes {
		s.paneWork.Add(1)
		go p.run()
	}
}

func validContent(t *state.Tab) bool {
	return (t.Dir == "" || validDir(t.Dir)) && (t.Kind != state.KindFile || checkTabPath(t.Path) == nil)
}

// checkSaved applies to a loaded session what applies to requests.
func checkSaved(v *state.Saved) error {
	if err := v.Check(); err != nil {
		return err
	}
	var names []string
	for _, sp := range v.Session.Spaces {
		names = append(names, sp.Name)
		for _, g := range sp.Groups {
			names = append(names, g.Name)
		}
		for _, t := range sp.Tabs {
			names = append(names, t.Name, t.Pane.Name)
			if !validContent(t) {
				return invalid("folder or file of tab %s", t.ID)
			}
		}
	}
	for _, name := range names {
		if err := checkName(name); err != nil {
			return err
		}
	}
	for id, p := range v.Panes {
		if err := checkLaunch(api.Launch{Command: p.Command, Dir: p.Dir}); err != nil {
			return err
		}
		if p.Session != nil && agent.CheckSession(p.Session) != nil {
			p.Session = nil // only the session is lost
			v.Panes[id] = p
		}
		if checkLaunch(api.Launch{Command: p.Program}) != nil {
			p.Program = nil
			v.Panes[id] = p
		}
	}
	return nil
}
