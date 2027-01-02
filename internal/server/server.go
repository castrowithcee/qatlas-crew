// Package server owns a session: its spaces, tabs and panes, the programs in
// them and the terminal contents. Clients connect over package proto, come and
// go, and nothing ends with them.
//
// Locks: Server.mu guards the session and the lists of panes and clients. It
// is never held during network, program or emulator work. Each pane has locks
// of its own, see pane. Every client has one goroutine that reads requests and
// one that sends events and screens at the client's own pace, so neither a
// stuck program nor a slow client holds up anyone else.
package server

import (
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-kit/archive"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/pty/holder"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	handshakeTimeout = 10 * time.Second
	stopTimeout      = 10 * time.Second
	acceptRetry      = time.Second
)

// ErrLeftover is returned by Serve when some programs did not end in time.
var ErrLeftover = errors.New("server: programs are still running after the stop")

// Options configure a Server.
type Options struct {
	NameSettle time.Duration // replaces nameSettle, 0 for that
	// Starter starts the programs. The server does not assume that they are
	// its own child processes.
	Starter pty.Starter
	// Holder connects to the process that holds the programs beyond the end of
	// the server, and starts it if none runs. If set, it is used in place of
	// Starter.
	Holder func() (*holder.Client, error)
	// Logger gets events of the server's life, nil for none. It never gets
	// pane contents, input, titles, directories, commands or environments.
	Logger *slog.Logger
	// AgentLink is where a link to the SSH agent of the client that connected
	// last is kept, empty for none. The server then sets SSH_AUTH_SOCK of its own
	// process and of new panes to it.
	AgentLink string
	// Session is the name of the session told to programs.
	Session string
	// Version is the program version told to clients and programs.
	Version string
	// Agents holds the rules that tell what an agent is doing, nil for the
	// bundled ones.
	Agents *agent.Catalog
	// ConfigFile holds the settings, empty for the defaults.
	ConfigFile string
	// RuleClient fetches new detection rules into Agents, nil for none.
	// RuleEvery replaces the pause between two fetches, for tests.
	RuleClient *http.Client
	RuleEvery  time.Duration
	AgentTimes AgentTimes // for tests
	// Cleanup removes the caller's runtime files. It runs when all programs
	// have ended and the listener is closed, before clients are disconnected:
	// a client that sees its connection end after a stop finds nothing left.
	Cleanup func()
	// Environ is the environment in which integrations find the agents and
	// their files, nil for that of the process. Tests set a temporary one.
	Environ []string
	// RenewNode lets the server replace at its start a Node.js of Sentinel that an earlier version downloaded.
	RenewNode bool
	// StateDir is where the session is saved and restored from, empty for a
	// session that is not saved. It must exist.
	StateDir string
	// SessionsDir holds the StateDir of every session, empty for none but this
	// one. What panes showed is removed from all of them, see contents.
	SessionsDir string
	// CacheDir holds what can be rebuilt, empty to keep nothing.
	CacheDir   string
	LimitsFile string        // the shared limits of long files, empty for the defaults
	LargeEvery time.Duration // replaces the pause between two looks for long files, for tests
	// TempDir holds the temporary folders of terminals, empty for none.
	// TempPathMax replaces store.TempPathMax, for tests.
	TempDir     string
	TempPathMax int
	// Now and SaveEvery replace the clock of older states and the pause between saves, for tests.
	Now       func() time.Time
	SaveEvery time.Duration
	Sudo      SudoOptions // for tests
	PathStat  PathStat    // replaces os.Lstat for the paths in panes, for tests
	// WrapTarget changes where archives are made, for tests.
	WrapTarget func(archive.Target) archive.Target
}

// Server runs one session.
type Server struct {
	opts Options
	log  *slog.Logger

	stopOnce sync.Once
	quit     chan struct{} // closed when the stop begins
	leaving  bool          // the programs go on, valid once quit is closed

	mu         sync.Mutex
	session    *state.Session
	panes      map[state.ID]*pane
	clients    map[*client]struct{}
	eventWaits map[chan struct{}]struct{} // see events.wait
	lastClient uint64
	stopping   bool
	handover   handover
	active     *client // acted last, in the foreground
	// windowTitle wins over the configured title of the clients' windows.
	windowTitle string
	theme       atomic.Pointer[hostTheme] // colors in force, see retheme
	git         map[state.ID]api.Git
	spaceMeta   map[state.ID]*metadata // what scripts report, see metadata.go
	gitFolders  map[state.ID]api.GitFolder
	names       map[state.ID]pendingName // see followNames

	gitWake, largeNow chan struct{} // capacity 1: look at git, or for long files, now
	gitSlots          chan struct{} // one held for each repository that is watched right now
	folders           *folderWatch
	ruleWake          chan struct{} // capacity 1: the settings were read again

	settings *config.Manager // nil without a settings file

	paneWork, clientWork sync.WaitGroup

	files     *store.Snapshots // nil if the session is not saved
	contents  contents
	pasted    pastedImages
	ssh       sshAgent
	temps     temps
	signalled atomic.Bool // the stop was asked for by the system
	held      held

	resumeGate chan struct{} // capacity 1: held while an agent starts and for resumeGap
	resumeGap  time.Duration // set before the panes of a restored session run

	integrationMu sync.Mutex // one look at or change of the files of agents at a time

	saveMu     sync.Mutex // one save at a time, see write
	saveFailed bool
	savedPanes map[state.ID]bool // in the saved session
	// Guarded by mu.
	exited   []state.ID // see capture
	lastExit time.Time
	notice   string
	loaded   string // notice from restoring, see tell

	syncs      gitSyncs
	fileJobs   fileJobs
	node       nodeDownload // of Sentinel
	installs   agentInstalls
	notices    notices       // guarded by mu
	counting   chan struct{} // capacity 1: held while a repository is counted
	onlySudo   sync.Map      // see noteSudo
	pathChecks atomic.Int32  // panes whose paths are looked up now
}

// New returns a server with an empty session.
func New(o Options) *Server {
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	if o.Agents == nil {
		var err error
		if o.Agents, err = agent.Load(""); err != nil {
			panic(err) // the program was built with broken rules
		}
	}
	s := &Server{
		opts: o, log: o.Logger,
		quit:       make(chan struct{}),
		session:    state.New(),
		panes:      map[state.ID]*pane{},
		clients:    map[*client]struct{}{},
		eventWaits: map[chan struct{}]struct{}{},
		git:        map[state.ID]api.Git{},
		gitWake:    make(chan struct{}, 1), largeNow: make(chan struct{}, 1),
		gitSlots:   make(chan struct{}, gitParallel),
		folders:    newFolderWatch(),
		gitFolders: map[state.ID]api.GitFolder{},
		ruleWake:   make(chan struct{}, 1),
		resumeGate: make(chan struct{}, 1),
		contents:   contents{wake: make(chan struct{}, 1)},
		counting:   make(chan struct{}, 1),
		temps:      temps{orphans: map[state.ID]bool{}, dying: map[state.ID]bool{}},
	}
	if o.StateDir != "" {
		s.files = &store.Snapshots{Dir: o.StateDir, Format: stateFormat, Older: []int{1}, Now: o.Now}
	}
	s.openSettings()
	s.openSSHAgent()
	if o.StateDir != "" { // left over if the last server was killed
		dropOldDiscarded(filepath.Join(o.StateDir, discardedFolder), time.Now())
	}
	s.sweepDownloads()
	return s
}

// Stop begins an orderly stop and returns at once. Serve returns when it is
// done. Safe to call more than once, also before Serve.
func (s *Server) Stop() { s.stopOnce.Do(func() { close(s.quit) }) }

// Interrupt is Stop for a signal of the system, which may have ended programs
// just before: their panes stay in the saved session.
func (s *Server) Interrupt() {
	s.signalled.Store(true)
	s.Stop()
}

// Serve restores the session, accepts clients on l until Stop, then saves it,
// ends every program with all its processes, closes l and disconnects the
// clients. After Leave the programs go on.
func (s *Server) Serve(l proto.Listener) error {
	s.restore()
	s.dropScrollbacks()
	s.adoptEarlier()
	s.sweepEarlierTemps()
	saving, keeping := s.startSaving(), s.startContents()
	// Before any client, so that the log names the server a client has spoken to.
	s.log.Info("serving", "version", s.opts.Version)
	accepting := make(chan struct{})
	go func() {
		defer close(accepting)
		s.accept(l)
	}()
	s.startWatching()
	<-s.quit
	s.log.Info("stopping")
	s.readDirs()
	<-saving
	<-keeping
	s.lastSave()
	s.endPanes()
	var err error
	if !waitTimeout(&s.paneWork, stopTimeout) {
		err = ErrLeftover
	}
	s.closeDownloads()
	s.endHolder(s.leaving)
	if !s.leaving {
		s.pasted.end(s)
		s.ssh.remove()
	}
	if cerr := l.Close(); err == nil {
		err = cerr
	}
	<-accepting
	if s.opts.Cleanup != nil {
		s.opts.Cleanup()
	}
	s.mu.Lock()
	for c := range s.clients {
		c.close()
	}
	s.mu.Unlock()
	waitTimeout(&s.clientWork, stopTimeout)
	s.log.Info("stopped", "err", err)
	return err
}

// endPanes ends the work of all panes, and their programs unless the server
// leaves them running. Popups end either way.
func (s *Server) endPanes() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.panes {
		if s.leaving {
			p.leave()
		} else {
			p.close()
		}
	}
	for c := range s.clients {
		if c.popup != nil {
			c.popup.close()
		}
	}
}

func waitTimeout(wg *sync.WaitGroup, d time.Duration) bool {
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// accept takes connections until the stop. An error, such as too many open
// files, is retried: programs must stay reachable.
func (s *Server) accept(l proto.Listener) {
	failing := false
	for {
		rw, err := l.Accept()
		if err != nil {
			select {
			case <-s.quit:
				return // Serve has closed l
			default:
			}
			if !failing {
				s.log.Warn("cannot accept clients", "err", err)
			}
			failing = true
			select {
			case <-s.quit:
				return
			case <-time.After(acceptRetry):
			}
			continue
		}
		failing = false
		s.mu.Lock()
		if s.stopping || s.handover.begun {
			s.mu.Unlock()
			_ = rw.Close()
			continue
		}
		c := s.newClient(rw)
		s.clients[c] = struct{}{}
		s.clientWork.Add(1)
		s.mu.Unlock()
		go c.serve()
	}
}

// guard keeps a panic in one client's or pane's work from ending the server.
// Its value is not logged, because it may hold contents.
func (s *Server) guard(what string) {
	if recover() != nil {
		s.log.Error("internal error", "in", what, "stack", string(debug.Stack()))
	}
}

// update runs fn on the session. If that changed anything, it brings panes,
// sizes and clients in line. launch is for the pane fn may create.
func (s *Server) update(launch launch, fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return errStopping
	}
	before := s.session.EventSeq
	s.look(false)
	err := fn()
	if s.session.EventSeq != before {
		s.look(true)
		s.sync(launch)
		if events, _ := s.session.EventsSince(before); slices.ContainsFunc(events, movesView) {
			poke(s.gitWake) // the focused pane may be another one
		}
	}
	s.retheme(s.active)
	return err
}

func movesView(e state.Event) bool {
	return e.Kind == state.EvClientFocus || e.Kind == state.EvClientView
}

// sync makes the running panes match the session. The caller holds s.mu.
func (s *Server) sync(launch launch) {
	watchers := map[state.ID][]chan struct{}{}
	for c := range s.clients {
		// A space whose last acting client has gone takes the size of one that
		// still looks at it, for example after another space was closed.
		if v, err := s.session.View(c.id); err == nil {
			_ = s.session.SetSize(c.id, v.Cols, v.Rows)
		}
		for _, id := range s.visible(c) {
			watchers[id] = append(watchers[id], c.wake)
		}
		if t := c.terminal; t != nil { // not visible(): watching a pane does not see its agent
			watchers[t.pane.id] = append(watchers[t.pane.id], c.wake)
		}
		if c.popup != nil {
			c.popup.setCell(s.session.CellOf(c.id))
			c.popup.setFocused(c.inFront())
		}
	}
	framing, bars := s.framing()
	live := map[state.ID]bool{}
	var fresh []*pane
	for _, sp := range s.session.Spaces {
		for _, t := range sp.Tabs {
			if t.Kind != state.KindTerminal {
				continue
			}
			id := t.Pane.ID
			live[id] = true
			if s.panes[id] == nil {
				s.panes[id] = newPane(s, id, launch.of(id))
				s.panes[id].env = s.paneEnv(sp.ID, t.ID, id)
				fresh = append(fresh, s.panes[id])
			}
			at := s.session.SizeTab(t)
			room := framing.Inner(state.Rect{W: at.Cols, H: at.Rows})
			s.panes[id].noBar.Store(!bars)
			cols, rows := s.inset(id, at.ID)
			s.panes[id].setSize(room.W-cols, room.H-rows, at.Cell())
		}
	}
	focused := s.focused()
	var closed []*pane
	for id, p := range s.panes {
		p.setWatchers(watchers[id])
		p.setFocused(focused[id])
		if !live[id] {
			s.removePane(p)
			closed = append(closed, p)
		}
	}
	s.leftBehind(closed, launch.by)
	for _, p := range fresh {
		s.paneWork.Add(1)
		go p.run()
	}
	s.wakeClients()
}

// paneExited closes a pane whose program has ended. During a stop the session
// stays as it is, and the error is errStopping.
func (s *Server) paneExited(id state.ID, res pty.Result) error {
	code := exitCode(res)
	return s.update(launch{}, func() error {
		if err := s.session.NotePane(id, state.EvPaneExited, code); err != nil {
			return err // closed meanwhile
		}
		s.exited, s.lastExit = append(s.exited, id), time.Now()
		return s.session.ClosePane(id)
	})
}

// snapshot returns the state as c sees it. The caller holds s.mu, and the
// result must be encoded before it is released.
func (s *Server) snapshot(c *client) api.State {
	st := api.State{
		Seq: s.session.EventSeq, Spaces: s.session.Spaces, Panes: []api.Pane{}, AgentStatus: map[state.ID]string{},
		Notice: s.notice, WindowTitle: s.windowTitle, SpaceTokens: s.spaceTokens(),
	}
	st.Framing, _ = s.framing()
	if st.Spaces == nil {
		st.Spaces = []*state.Space{}
	}
	for _, sp := range s.session.Spaces {
		for _, t := range sp.Tabs {
			if t.Kind != state.KindTerminal {
				continue
			}
			st.Panes = append(st.Panes, s.paneFor(c, s.panes[t.Pane.ID]))
			if status := s.agentStatus(c, t); status != "" {
				st.AgentStatus[t.ID] = status
			}
		}
		if status := s.agentStatus(c, sp.Tabs...); status != "" {
			st.AgentStatus[sp.ID] = status
		}
		if info, ok := s.git[sp.ID]; ok {
			if st.Git == nil {
				st.Git = map[state.ID]api.Git{}
			}
			st.Git[sp.ID] = info
		}
		if sum, ok := s.gitFolders[sp.ID]; ok {
			if st.Folders == nil {
				st.Folders = map[state.ID]api.GitFolder{}
			}
			st.Folders[sp.ID] = sum
		}
	}
	st.Panes = append(st.Panes, s.standIns(c)...)
	if c.popup != nil {
		st.Panes = append(st.Panes, s.paneFor(c, c.popup))
	}
	if v, err := s.session.View(c.id); err == nil && c.inFront() {
		st.View = s.wireView(c, v)
		if c.paneGit != (paneStand{}) {
			st.PaneGit = c.paneGit.wire()
		}
	}
	return st
}
