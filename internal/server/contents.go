package server

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	contentsFormat = 1
	// contentsFolder is below the state folder, with a file for each pane.
	contentsFolder  = "contents"
	contentsSetting = "save_contents"

	contentsEvery = 10 * time.Second
	// contentsPause is the pause after saving as a multiple of its duration.
	contentsPause = 20
	// maxContents bounds the text of one pane, maxContentsFile its file.
	maxContents     = 32 << 20
	maxContentsFile = 48 << 20
	// contentsTries and contentsWait are for output that ends within a sequence.
	contentsTries = 10
	contentsWait  = 10 * time.Millisecond
)

var errContentsSize = errors.New("the saved contents are too large")

// contents keeps what the panes show in files, for the time after a restart of
// the machine. That may include secrets: without the setting there are no such
// files, not even for a moment.
type contents struct {
	wake chan struct{} // capacity 1: save now

	// mu is held while a file is written, so that none appears after they were
	// removed.
	mu sync.Mutex
	on bool
	// off is false too while the settings file cannot be read: then nothing is
	// saved, but what is there stays.
	off    bool
	panes  map[state.ID]bool // in the saved session, only they get files
	files  map[state.ID]bool // that may exist
	stored map[state.ID]storedContents
	ended  map[state.ID][]byte // of panes whose programs have ended
	failed map[state.ID]bool   // a failure was logged, "" for that of removing all
}

// storedContents tells what a file holds.
type storedContents struct {
	pane    *pane
	printed uint64
	sum     [sha256.Size]byte
}

type savedContents struct {
	Text []byte `json:"text"` // compressed
}

func (s *Server) contentsDir() string { return filepath.Join(s.opts.StateDir, contentsFolder) }

func (s *Server) contentsFile(id state.ID) string {
	return filepath.Join(s.contentsDir(), filepath.Base(string(id))+".json")
}

// followContents reads the setting anew, because the settings file belongs to
// all sessions. If it is off, it removes what all of them have saved.
func (s *Server) followContents() error {
	if s.files == nil {
		return nil
	}
	c := &s.contents
	c.mu.Lock()
	defer c.mu.Unlock()
	f := config.ReadFile(s.opts.ConfigFile)
	known := s.opts.ConfigFile == "" || !f.Unknown(contentsSetting)
	c.on = known && f.Config.SaveContents && !s.files.Blocked()
	c.off = known && !f.Config.SaveContents
	if !c.off {
		return nil
	}
	c.files, c.stored, c.ended = nil, nil, nil
	dirs := []string{s.contentsDir()}
	if s.opts.SessionsDir != "" {
		entries, _ := os.ReadDir(s.opts.SessionsDir)
		for _, e := range entries {
			if e.IsDir() {
				dirs = append(dirs, filepath.Join(s.opts.SessionsDir, e.Name(), contentsFolder))
			}
		}
	}
	var errs []error
	for _, dir := range dirs {
		errs = append(errs, os.RemoveAll(dir))
	}
	err := errors.Join(errs...)
	s.contentsFailed("", "removing saved contents failed", err)
	return err
}

// contentsFailed logs the first of several failures in a row. The caller holds
// contents.mu.
func (s *Server) contentsFailed(id state.ID, what string, err error) {
	c := &s.contents
	if err == nil {
		delete(c.failed, id)
		return
	}
	if !c.failed[id] {
		s.log.Warn(what, "pane", id, "err", cause(err))
	}
	if c.failed == nil {
		c.failed = map[state.ID]bool{}
	}
	c.failed[id] = true
}

// openContents is called once, before the panes of a saved session start. If
// the session was loaded as it was, files without a pane are left over.
func (s *Server) openContents(clean bool) {
	_ = s.followContents()
	c := &s.contents
	c.mu.Lock()
	defer c.mu.Unlock()
	if !clean || c.off {
		return
	}
	entries, _ := os.ReadDir(s.contentsDir())
	c.files = map[state.ID]bool{}
	for _, e := range entries {
		if id, ok := strings.CutSuffix(e.Name(), ".json"); ok {
			c.files[state.ID(id)] = true
		} else { // the last server was killed while it wrote
			_ = os.Remove(filepath.Join(s.contentsDir(), e.Name()))
		}
	}
}

// startContents saves what the panes show until the stop, and returns a channel
// that is closed when it has ended.
func (s *Server) startContents() <-chan struct{} {
	done := make(chan struct{})
	if s.files == nil {
		close(done)
		return done
	}
	every := s.opts.SaveEvery
	if every <= 0 {
		every = contentsEvery
	}
	go func() {
		defer close(done)
		defer s.guard("saving contents")
		wait := every
		for {
			select {
			case <-s.quit:
				return
			case <-s.contents.wake:
			case <-time.After(wait):
			}
			began := time.Now()
			_ = s.followContents()
			s.saveContents()
			wait = max(every, contentsPause*time.Since(began))
		}
	}()
	return done
}

// saveContents saves every pane whose contents have changed.
func (s *Server) saveContents() {
	if !s.savesContents() {
		return
	}
	s.mu.Lock()
	panes := make([]*pane, 0, len(s.panes))
	for _, p := range s.panes {
		panes = append(panes, p)
	}
	s.mu.Unlock()
	for _, p := range panes {
		p.mu.Lock()
		printed := p.printed
		p.mu.Unlock()
		if s.hasContents(p, printed) {
			continue
		}
		if b, err := p.contents(); err == nil {
			s.storeContents(p.id, b, p, printed)
		} else if !errors.Is(err, errNotRunning) && !errors.Is(err, vt.ErrUnfinished) && !errors.Is(err, vt.ErrMoved) {
			s.log.Warn("reading the contents of a pane failed", "pane", p.id, "err", cause(err))
		}
	}
}

func (s *Server) savesContents() bool {
	s.contents.mu.Lock()
	defer s.contents.mu.Unlock()
	return s.contents.on
}

func (s *Server) hasContents(p *pane, printed uint64) bool {
	s.contents.mu.Lock()
	defer s.contents.mu.Unlock()
	have, ok := s.contents.stored[p.id]
	return ok && have.pane == p && have.printed == printed
}

// keepEnded remembers what a pane showed when its program ended. A shutdown of
// the system ends programs before the server, which then keeps their panes.
func (s *Server) keepEnded(p *pane) {
	if !s.savesContents() {
		return
	}
	b, err := p.contents()
	if err != nil {
		return
	}
	c := &s.contents
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.on {
		if c.ended == nil {
			c.ended = map[state.ID][]byte{}
		}
		c.ended[p.id] = b
	}
}

// saveEnded saves the panes that stay in the saved session although their
// programs have ended.
func (s *Server) saveEnded() {
	s.contents.mu.Lock()
	ended := s.contents.ended
	s.contents.ended = nil
	s.contents.mu.Unlock()
	for id, b := range ended {
		s.storeContents(id, b, nil, 0)
	}
}

func (s *Server) storeContents(id state.ID, text []byte, p *pane, printed uint64) {
	var out bytes.Buffer
	w, err := flate.NewWriter(&out, flate.BestSpeed)
	if err == nil {
		_, err = w.Write(text)
		err = errors.Join(err, w.Close())
	}
	now := storedContents{p, printed, sha256.Sum256(text)}
	c := &s.contents
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.on || !c.panes[id] {
		return
	}
	if have, ok := c.stored[id]; err == nil && (!ok || have.sum != now.sum) {
		if c.files == nil {
			c.files = map[state.ID]bool{}
		}
		c.files[id] = true
		if err = os.MkdirAll(s.contentsDir(), 0o700); err == nil {
			err = store.WriteState(s.contentsFile(id), contentsFormat, savedContents{out.Bytes()})
		}
	}
	s.contentsFailed(id, "saving the contents of a pane failed", err)
	if err == nil {
		if c.stored == nil {
			c.stored = map[state.ID]storedContents{}
		}
		c.stored[id] = now
	}
}

// dropContents removes the files of panes that are no longer in the saved
// session. It is called after each save.
func (s *Server) dropContents() {
	s.saveMu.Lock()
	saved := s.savedPanes
	s.saveMu.Unlock()
	if saved == nil {
		return // not saved yet
	}
	c := &s.contents
	c.mu.Lock()
	defer c.mu.Unlock()
	c.panes = saved
	for id := range c.files {
		if saved[id] {
			continue
		}
		delete(c.stored, id)
		delete(c.failed, id)
		if err := os.Remove(s.contentsFile(id)); err == nil || errors.Is(err, os.ErrNotExist) {
			delete(c.files, id)
		} // else at the next save
	}
	for id := range c.ended {
		if !saved[id] {
			delete(c.ended, id)
		}
	}
}

// loadContents returns what a pane showed before.
func (s *Server) loadContents(id state.ID) ([]byte, error) {
	s.contents.mu.Lock()
	off := s.contents.off
	s.contents.mu.Unlock()
	path := s.contentsFile(id)
	st, err := os.Stat(path)
	switch {
	case off:
		return nil, os.ErrNotExist
	case err != nil:
		return nil, err
	case st.Size() > maxContentsFile:
		return nil, errContentsSize
	}
	var saved savedContents
	if err := store.ReadState(path, contentsFormat, &saved); err != nil {
		return nil, err
	}
	text, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(saved.Text)), maxContents+1))
	if err == nil && len(text) > maxContents {
		err = errContentsSize
	}
	return text, err
}

// contents returns what the pane shows, or errNotRunning if no program has
// printed any of it.
func (p *pane) contents() ([]byte, error) {
	p.inMu.Lock()
	running := p.term != nil
	p.inMu.Unlock()
	p.mu.Lock()
	emu := p.emu
	p.mu.Unlock()
	if !running || emu == nil {
		return nil, errNotRunning
	}
	for try := 1; ; try++ {
		b, err := emu.Contents(maxContents)
		if try == contentsTries || !errors.Is(err, vt.ErrUnfinished) && !errors.Is(err, vt.ErrMoved) {
			return b, err
		}
		time.Sleep(contentsWait)
	}
}

// reprint puts what a restored pane showed before into its new emulator.
func (p *pane) reprint(emu *vt.Emulator) {
	if !p.launch.restored || p.launch.was.typing.agent { // an agent shows its conversation itself
		return
	}
	text, err := p.s.loadContents(p.id)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			p.s.contentsLost(p.id, err)
		}
		return
	}
	// The console of Windows takes the screen for empty and draws from its top.
	emu.Reprint(text, maxContents, runtime.GOOS == "windows")
	p.mu.Lock()
	defer p.mu.Unlock()
	p.trail.restored = true
	poke(p.trail.due)
}

// contentsLost reports a file that cannot be used.
func (s *Server) contentsLost(id state.ID, err error) {
	s.log.Warn("the saved contents of a pane cannot be used", "pane", id, "err", cause(err))
	text := "What a pane showed before could not be read. The pane starts empty."
	var format *store.FormatError
	if errors.As(err, &format) {
		text = "What a pane showed before has another format than this qcrew reads. The file is left unchanged."
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	s.mu.Lock()
	if s.loaded == "" {
		s.loaded = text
	}
	text = s.loaded
	s.mu.Unlock()
	s.tell(text)
}
