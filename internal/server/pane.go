package server

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	readSize = 32 << 10
	// maxEarly bounds input that arrives before the program has started.
	maxEarly = 64 << 10
	// infoGap collects changes of title and directory: programs animate titles.
	infoGap = 50 * time.Millisecond
	// drainTime is how long output may still arrive after the program ended.
	drainTime = 250 * time.Millisecond
	// maxHold is how long a program may hold its screen (mode 2026).
	maxHold = time.Second
)

// launch is what a new pane starts.
type launch struct {
	api.Launch
	inheritedDir bool // Dir is only a wish: a program reported it
}

// pane connects a program with an emulator. Its fields fall under three locks
// that are never held together, except that Server.mu may be held around info.
type pane struct {
	s      *Server
	id     state.ID
	launch launch
	env    []string // where the program runs, see paneEnv

	quit     chan struct{} // closed when the pane is closed
	quitOnce sync.Once
	resized  chan struct{} // capacity 1: want has changed
	changed  chan struct{} // capacity 1: info has changed
	refocus  chan struct{} // capacity 1: focused has changed
	emuReady chan struct{} // closed once there is an emulator or never will be
	outputs  atomic.Uint64 // grows with every output and change of size
	seen     uint64        // most of finished any client has seen, guarded by Server.mu

	// infoMu guards short lived data and is never held during other work.
	infoMu  sync.Mutex
	info    api.Pane
	want    pty.Size // room for the pane's contents
	alt     bool     // the program shows the alternate screen
	focused bool     // a client has the pane focused
	// systemDir and reportedDir are what is known of the directory, see
	// directory.
	systemDir, reportedDir string
	watchers               []chan struct{} // clients that see the pane
	tracker                *agent.Tracker
	finished               uint64 // how often the agent came to rest, see agent.Status

	// inMu keeps input in order.
	inMu  sync.Mutex
	term  pty.Terminal // nil until the program has started
	early [][]byte     // input before that
	ready bool         // no early input any more: started or failed

	// mu guards the emulator and what was read from it.
	mu        sync.Mutex
	emu       *vt.Emulator // nil before the start and after the end
	dirty     bool         // the emulator has something the grid does not
	heldUntil time.Time    // the program holds its screen, zero if not
	grid      grid
	signals   agent.Signals
	reports   []vt.ProgramStatus // collected while the emulator works
	auto      automation
}

func newPane(s *Server, id state.ID, l launch) *pane {
	return &pane{
		s: s, id: id, launch: l,
		quit: make(chan struct{}), resized: make(chan struct{}, 1), changed: make(chan struct{}, 1),
		refocus: make(chan struct{}, 1), emuReady: make(chan struct{}),
		info: api.Pane{ID: id, Status: api.StatusStarting, Dir: l.Dir},
		want: pty.Size{Cols: pty.DefaultCols, Rows: pty.DefaultRows},

		tracker: agent.NewTracker(s.opts.Agents),
	}
}

// close ends the pane's work and its program. It does not wait.
func (p *pane) close() { p.quitOnce.Do(func() { close(p.quit) }) }

func (p *pane) information() api.Pane {
	info, _ := p.about()
	return info
}

// about returns the information with the number of times the agent came to rest.
func (p *pane) about() (api.Pane, uint64) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	return p.info, p.finished
}

func (p *pane) setInfo(fn func(*api.Pane)) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	before := p.info
	fn(&p.info)
	if p.info != before {
		poke(p.changed)
	}
}

func (p *pane) setWatchers(w []chan struct{}) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	p.watchers = w
}

// show tells the clients that see the pane to fetch its screen.
func (p *pane) show() {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	for _, w := range p.watchers {
		poke(w)
	}
}

// setSize asks for a size. The pane applies the latest one on its own.
func (p *pane) setSize(cols, rows int) {
	want := pty.Size{Cols: uint16(max(cols, vt.MinCols)), Rows: uint16(max(rows, vt.MinRows))}
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	if p.want != want {
		p.want = want
		poke(p.resized)
	}
}

// wanted is the size the program should have. As in herdr, the last column is
// left to the scrollbar, except on the alternate screen, which has none.
func (p *pane) wanted() pty.Size {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	size := p.want
	if !p.alt && size.Cols > vt.MinCols {
		size.Cols--
	}
	return size
}

// run is the life of the pane.
func (p *pane) run() {
	defer p.s.paneWork.Done()
	defer p.release()
	defer p.s.guard("pane")
	size := p.wanted()
	term, err := p.start(size)
	if err != nil {
		p.fail(err)
		p.control(nil, size)
		return
	}
	go p.control(term, size)
	read, ended, over, watched := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watched)
		defer p.s.guard("agent detection")
		p.watchAgent(term, over)
	}()
	go func() {
		defer close(read)
		defer p.s.guard("pane output")
		p.read(term)
	}()
	var res pty.Result
	go func() {
		defer close(ended)
		var err error
		if res, err = term.Wait(); err != nil {
			res = pty.Result{ExitCode: -1}
		}
	}()
	select {
	case <-p.quit:
	case <-ended:
		select {
		case <-read:
		case <-time.After(drainTime):
		case <-p.quit:
		}
	}
	if err := term.Kill(); err != nil {
		p.s.log.Warn("ending a program failed", "pane", p.id, "err", cause(err))
	}
	<-read
	<-ended
	close(over)
	<-watched
	p.s.log.Info("program ended", "pane", p.id, "code", res.ExitCode, "signal", res.Signal)
	p.s.paneExited(p.id, res) // without effect if the pane is closed already
}

// start creates the emulator and starts the program.
func (p *pane) start(size pty.Size) (pty.Terminal, error) {
	emu, err := vt.New(size.Cols, size.Rows, p.s.scrollbackLines())
	if err != nil {
		close(p.emuReady)
		return nil, err
	}
	emu.OnProgramStatus(func(r vt.ProgramStatus) { p.reports = append(p.reports, r) })
	p.mu.Lock()
	p.emu, p.dirty = emu, true
	p.mu.Unlock()
	close(p.emuReady)
	dir := p.launch.Dir
	if p.launch.inheritedDir {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			dir = ""
		}
	}
	term, err := p.s.opts.Starter.Start(pty.Options{
		Command: p.launch.Command, Dir: dir, Env: p.environment(), Size: size, Version: p.s.opts.Version,
	})
	if err != nil {
		return nil, err
	}
	p.inMu.Lock()
	p.term, p.ready = term, true
	for _, b := range p.early {
		_, _ = term.Write(b)
	}
	p.early = nil
	p.inMu.Unlock()
	p.s.log.Info("program started", "pane", p.id)
	p.setInfo(func(i *api.Pane) { i.Status = api.StatusRunning })
	p.show()
	return term, nil
}

// fail keeps the pane and shows why its program did not start.
func (p *pane) fail(err error) {
	p.s.log.Warn("program did not start", "pane", p.id, "err", cause(err))
	text := cleanText(err.Error(), maxErrorText)
	p.inMu.Lock()
	p.ready, p.early = true, nil
	p.inMu.Unlock()
	p.mu.Lock()
	if p.emu != nil {
		p.emu.Write([]byte("The program could not be started: " + text))
		p.dirty = true
	}
	p.ended() // no program will print anything
	p.mu.Unlock()
	p.setInfo(func(i *api.Pane) { i.Status, i.Error = api.StatusFailed, text })
	p.show()
}

// cause reduces an error to the reason the system gave. The full text can hold
// commands and paths, which do not belong in the log.
func cause(err error) string {
	var no syscall.Errno
	if errors.As(err, &no) {
		return no.Error()
	}
	return fmt.Sprintf("%T", err)
}

// control applies sizes and focus and reports changes until the pane is closed. It has a
// goroutine of its own because a terminal may take its time to resize.
func (p *pane) control(term pty.Terminal, size pty.Size) {
	var report <-chan time.Time
	focused := false
	for {
		select {
		case <-p.quit:
			return
		case <-p.resized:
			if want := p.wanted(); want != size {
				size = want
				p.resize(term, size)
			}
		case <-p.refocus:
			if now := p.isFocused(); now != focused {
				focused = now
				p.reportFocus(now)
			}
		case <-p.changed:
			if report == nil {
				report = time.After(infoGap)
			}
		case <-report:
			report = nil
			p.s.paneChanged(p.id)
		}
	}
}

func (p *pane) resize(term pty.Terminal, size pty.Size) {
	var replies []byte
	p.mu.Lock()
	if p.emu != nil {
		var err error
		if replies, err = p.emu.Resize(size.Cols, size.Rows, 0, 0); err != nil {
			p.s.log.Warn("resizing the emulator failed", "pane", p.id, "err", err)
		}
		p.dirty = true
	}
	p.mu.Unlock()
	p.outputs.Add(1)
	if term != nil {
		_, _ = term.Write(replies)
		if err := term.Resize(size); err != nil && !errors.Is(err, pty.ErrClosed) {
			p.s.log.Warn("resizing the terminal failed", "pane", p.id, "err", cause(err))
		}
	}
	p.show()
}

func (p *pane) read(term pty.Terminal) {
	buf := make([]byte, readSize)
	for {
		n, err := term.Read(buf)
		if n > 0 {
			p.output(term, buf[:n])
		}
		if err != nil {
			return
		}
	}
}

// output feeds the emulator and passes on what comes of it. Replies are
// dropped when the program does not read, as a terminal would.
func (p *pane) output(term pty.Terminal, b []byte) {
	p.mu.Lock()
	if p.emu == nil {
		p.mu.Unlock()
		return
	}
	out := p.emu.Write(b)
	p.signals.Write(b)
	p.auto.log.write(b)
	p.auto.wake()
	reports := p.reports
	p.reports = nil
	p.dirty = true
	switch {
	case !out.Synchronized:
		p.heldUntil = time.Time{}
	case p.heldUntil.IsZero():
		p.heldUntil = time.Now().Add(maxHold)
		time.AfterFunc(maxHold, p.show)
	}
	held := p.held()
	alt := p.emu.Modes().Alternate
	p.mu.Unlock()
	p.setAlternate(alt)
	p.outputs.Add(1)
	if len(out.Replies) > 0 {
		_, _ = term.Write(out.Replies)
	}
	for _, e := range out.Events {
		if e.Kind == vt.EventClipboard {
			p.s.copied(p.id, e.Value)
			continue
		}
		p.setInfo(func(i *api.Pane) {
			switch {
			case e.Kind == vt.EventTitle:
				i.Title = cleanText(e.Value, maxTitle)
			case e.Kind == vt.EventDir && validDir(e.Value):
				i.Dir, p.reportedDir = e.Value, e.Value
			}
		})
	}
	p.reported(reports)
	if !held {
		p.show()
	}
}

// held reports whether the program is in the middle of drawing. The caller
// holds p.mu.
func (p *pane) held() bool { return time.Now().Before(p.heldUntil) }

// input queues input for the program. It never waits for the program.
func (p *pane) input(b []byte) error {
	p.inMu.Lock()
	defer p.inMu.Unlock()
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

func (p *pane) release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ended()
	if p.emu != nil {
		p.emu.Close()
		p.emu = nil
	}
}
