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
	resume       bool // the holder may have the program already
	restored     bool // from the saved session: nothing starts without Dir
	was          earlier
	scratch      string // a file that is removed with the pane
	// ended, if set, makes the pane that of a popup: its program is a child of
	// the server, not saved, and ended is called in place of closing a pane.
	ended func(pty.Result)
}

// pane connects a program with an emulator. Its fields fall under three locks
// that are never held together, except that Server.mu may be held around info.
// saving is held around mu, never inside it.
type pane struct {
	s      *Server
	id     state.ID
	launch launch
	env    []string // where the program runs, see paneEnv

	quit     chan struct{} // closed when the pane is closed
	quitOnce sync.Once
	gone     chan struct{} // closed once the program has ended and the pane does no more work
	left     bool          // the program goes on without the pane, valid once quit is closed
	redraw   bool          // the screen is incomplete, set before control runs
	resized  chan struct{} // capacity 1: want has changed
	noBar    atomic.Bool   // pane_scrollbars is off, the program gets the gutter too
	changed  chan struct{} // capacity 1: info has changed
	refocus  chan struct{} // capacity 1: focused has changed
	themed   chan struct{} // capacity 1: the colors in force have changed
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
	agentRuns              uint64 // how often another agent, or none, came
	agentWaits             map[*agentWait]struct{}
	front                  front

	// inMu keeps input in order.
	inMu  sync.Mutex
	claim *claim       // see claim
	term  pty.Terminal // nil until the program has started
	early [][]byte     // input before that
	ready bool         // no early input any more: started or failed

	saving sync.Mutex // one checkpoint at a time

	// mu guards the emulator and what was read from it.
	mu        sync.Mutex
	emu       *vt.Emulator // nil before the start and after the end
	fitted    pty.Size     // the size of emu
	behindAlt bool         // the last output left the alternate screen in front
	printed   uint64       // grows with output to the main screen and changes of size
	dirty     bool         // the emulator has something the grid does not
	heldUntil time.Time    // the program holds its screen, zero if not
	grid      grid
	images    imageView
	signals   agent.Signals
	reports   []vt.ProgramStatus // collected while the emulator works
	auto      automation
	trail     trail
}

func newPane(s *Server, id state.ID, l launch) *pane {
	return &pane{
		s: s, id: id, launch: l,
		quit: make(chan struct{}), gone: make(chan struct{}), resized: make(chan struct{}, 1), changed: make(chan struct{}, 1),
		refocus: make(chan struct{}, 1), themed: make(chan struct{}, 1), emuReady: make(chan struct{}),
		info: api.Pane{ID: id, Status: api.StatusStarting, Dir: l.Dir},
		want: pty.Size{Cols: pty.DefaultCols, Rows: pty.DefaultRows}.WithCell(0, 0),

		tracker: agent.NewTracker(s.opts.Agents), front: newFront(l),
		trail: trail{due: make(chan struct{}, 1)},
	}
}

// close ends the pane's work and its program. It does not wait.
func (p *pane) close() {
	p.quitOnce.Do(func() {
		close(p.quit)
		if p.launch.scratch != "" {
			_ = os.Remove(p.launch.scratch)
		}
	})
}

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
	before, finished, runs := p.info, p.finished, p.agentRuns
	fn(&p.info)
	if p.info != before {
		poke(p.changed)
	}
	if p.info.Agent != before.Agent || p.info.AgentStatus != before.AgentStatus ||
		p.finished != finished || p.agentRuns != runs {
		p.observeAgent()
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

// run is the life of the pane.
func (p *pane) run() {
	defer p.s.paneWork.Done()
	defer close(p.gone)
	defer p.release()
	defer p.s.guard("pane")
	term, size, err := p.start()
	if err != nil {
		p.notStarted(size, err)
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
	go p.keepUp(term, over)
	var res pty.Result
	disconnected, lost := false, false
	go func() {
		defer close(ended)
		res, disconnected = waitFor(term)
	}()
	select {
	case <-p.quit:
	case <-ended:
		select {
		case <-read:
		case <-time.After(drainTime):
		case <-p.quit:
		}
		// A session that stops keeps the pane. If the server leaves, the holder
		// then keeps the result, so that the next one closes the pane.
		if lost = disconnected; !lost && errors.Is(p.exited(res), errStopping) {
			<-p.quit
		}
	}
	p.letGo(term, lost)
	<-read
	<-ended
	close(over)
	<-watched
	if !disconnected {
		p.s.log.Info("program ended", "pane", p.id, "code", res.ExitCode, "signal", res.Signal)
	}
}

// notStarted keeps the pane without a program until it is closed.
func (p *pane) notStarted(size pty.Size, err error) {
	if errors.Is(err, errScratchOver) {
		_ = p.s.update(launch{}, func() error { return p.s.session.ClosePane(p.id) })
		return
	}
	p.setInfo(func(i *api.Pane) { i.Retry = p.launch.ended == nil })
	p.fail("The program could not be started: ", err)
	p.control(nil, size)
	if p.launch.resume && !p.left {
		p.s.dropPane(p.id)
	}
}

// exited takes note of the end of the program.
func (p *pane) exited(res pty.Result) error {
	if p.launch.ended != nil {
		p.launch.ended(res)
		return nil
	}
	p.s.keepEnded(p) // the emulator goes with the pane
	return p.s.paneExited(p.id, res)
}

// start creates the emulator and starts the program, or continues one that the
// holder has. It returns the size the program has.
func (p *pane) start() (pty.Terminal, pty.Size, error) {
	starter := p.s.opts.Starter
	var failed error
	if p.launch.ended != nil {
		starter = p.s.localStarter()
	} else if p.s.opts.Holder != nil {
		term, size, err := p.reach(&starter)
		if term != nil {
			close(p.emuReady)
			p.withAgent((*agent.Tracker).ContinueSession) // before the pane is watched
			p.started(term)
			return term, size, nil
		}
		failed = err
	}
	size := p.wanted()
	if p.emu == nil {
		emu, err := vt.New(size.Cols, size.Rows, p.s.scrollbackLines())
		if err != nil {
			close(p.emuReady)
			return nil, size, err
		}
		p.reprint(emu)
		p.open(emu)
	}
	p.restyle() // before the program can ask; it follows nothing yet
	p.mu.Lock()
	_, err := p.fit(size)
	p.mu.Unlock()
	if err != nil {
		close(p.emuReady)
		return nil, size, err
	}
	close(p.emuReady)
	if failed == nil {
		failed = p.launch.missing()
	}
	if failed != nil {
		return nil, size, failed
	}
	p.saveFirst()
	dir := p.launch.Dir
	if p.launch.inheritedDir {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			dir = ""
		}
	}
	command, env := p.program()
	term, err := starter.Start(pty.Options{
		Command: command, Dir: dir, Env: env, Size: size, Version: p.s.opts.Version,
	})
	if err != nil {
		return nil, size, err
	}
	p.s.log.Info("program started", "pane", p.id)
	p.typeAhead(term, command)
	p.started(term)
	return term, size, nil
}

// open puts the emulator to work.
func (p *pane) open(emu *vt.Emulator) {
	emu.OnProgramStatus(func(r vt.ProgramStatus) { p.reports = append(p.reports, r) })
	if p.s.terminalImages() {
		if err := emu.EnableImages(); err != nil {
			p.s.log.Warn("images are not available", "pane", p.id, "err", cause(err))
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.emu, p.dirty = emu, true
}

// started connects the pane with its running program.
func (p *pane) started(term pty.Terminal) {
	p.inMu.Lock()
	p.term, p.ready = term, true
	for _, b := range p.early {
		_, _ = term.Write(b)
	}
	p.early = nil
	p.inMu.Unlock()
	p.setInfo(func(i *api.Pane) { i.Status = api.StatusRunning })
	p.show()
}

// fail keeps the pane and shows why it has no program.
func (p *pane) fail(what string, err error) {
	p.s.log.Warn("pane without a program", "pane", p.id, "err", cause(err))
	text := cleanText(err.Error(), maxErrorText)
	p.inMu.Lock()
	p.term, p.ready, p.early = nil, true, nil
	p.inMu.Unlock()
	p.mu.Lock()
	if p.emu != nil {
		p.emu.Write([]byte(what + text))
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
	poke(p.resized) // size may be that of an earlier server
	poke(p.themed)  // as may the colors, or they have changed during the start
	if p.redraw && term != nil {
		p.nudge(term, size)
	}
	for {
		select {
		case <-p.quit:
			return
		case <-p.resized:
			if want := p.wanted(); want != size {
				size = want
				p.resize(term, size)
			}
		case <-p.themed:
			p.report(p.restyle())
			p.show()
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

// output takes output and passes on what comes of it. Replies are dropped when
// the program does not read, as a terminal would.
func (p *pane) output(term pty.Terminal, b []byte) {
	out, ok := p.take(b)
	if !ok {
		return
	}
	p.setAlternate(out.alt)
	p.outputs.Add(1)
	if len(out.Replies) > 0 {
		_, _ = term.Write(out.Replies)
	}
	rang := false
	for _, e := range out.Events {
		switch e.Kind {
		case vt.EventClipboard:
			p.s.copied(p.id, e.Value)
		case vt.EventBell:
			rang = true
		default:
			p.note(e)
		}
	}
	if rang {
		p.s.rang(p.id)
	}
	p.reported(out.reports)
	if p.owesCheckpoint() {
		p.saveCleared() // the sequence that held it back may have ended
	}
	if !out.held {
		p.show()
	}
}

// held reports whether the program is in the middle of drawing. The caller
// holds p.mu.
func (p *pane) held() bool { return time.Now().Before(p.heldUntil) }

// input queues input for the program. It never waits for the program. While a
// prompt is edited it drops the input: later it could mean something else.
func (p *pane) input(b []byte) error {
	p.touched()
	p.inMu.Lock()
	defer p.inMu.Unlock()
	if p.claim.valid() {
		return errPaneBusy
	}
	return p.write(b)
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

func (p *pane) release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ended()
	if p.emu != nil {
		p.emu.Close()
		p.emu = nil
	}
}
