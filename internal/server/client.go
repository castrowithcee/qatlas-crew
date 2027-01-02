package server

import (
	"errors"
	"io"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// frameGap is the shortest time between two rounds of screens for a client.
const frameGap = 16 * time.Millisecond

// client is one connection. It holds nothing that grows while the client does
// not read: events and screens are fetched only when they can be sent.
type client struct {
	s         *Server
	id        state.ClientID
	rw        io.ReadWriteCloser
	conn      *proto.Conn
	wake      chan struct{} // capacity 1: there may be something to send
	done      chan struct{}
	closeOnce sync.Once
	// after runs once the answer to the current request is sent. Only the
	// goroutine that reads requests uses it.
	after    func()
	sending  bool // as after
	waits    atomic.Int32
	files    fileWork
	exchange exchange.Files
	texts    texts
	undo     fileUndo
	sudo     sudo
	copying  state.ID // the pane in copy mode, only the goroutine that reads requests uses it
	// dragging is the pane last dragged in, for the same goroutine.
	dragging state.ID
	upload   *imageUpload    // for the same goroutine, nil without one
	script   *api.ScriptKeep // what has arrived of one, for the same goroutine, nil without one
	env      *api.ClientEnv  // last told, for the same goroutine

	sendMu sync.Mutex // held for each round of screens and each chunk of pixels
	book   *book      // guarded by sendMu, which comes before Server.mu

	// Guarded by Server.mu.
	terminal   *terminal // set for a connection to the terminal of one pane
	attached   bool
	background bool                // see inFront
	subscribed bool                // gets events without a view
	seq        uint64              // last event fetched
	resync     map[state.ID]bool   // panes that need a full screen
	blurred    bool                // the client's terminal lost the focus
	theme      *hostTheme          // of its terminal, nil while it has named nothing
	clip       *api.Event          // copied text not yet sent
	bell       *api.Event          // a bell not yet sent
	rangAt     time.Time           // of the last bell
	seen       map[state.ID]uint64 // finished of each pane when the client last saw it
	popup      *pane               // nil without one
	popups     int                 // opened so far
	commands   []api.Event         // ends of commands not yet sent
	paneGit    paneStand           // of the focused pane, zero until looked at
	paneGitDue bool                // paneGit is not yet sent
	// large is what the client has asked about with overview.large, largeNews what has changed and is not yet sent.
	large     map[largeKey]largeWatch
	largeNews []api.Event
	told      []api.Event // what agents were told, not yet sent
	drafts    drafts
	asked     *asked // a notification without an answer
	warned    bool   // knows of the handover

	insets map[state.ID]paneInset // what is kept free for it in panes
}

// newClient is called with s.mu held.
func (s *Server) newClient(rw io.ReadWriteCloser) *client {
	s.lastClient++
	c := &client{
		s: s, id: state.ClientID("c" + strconv.FormatUint(s.lastClient, 10)), rw: rw,
		wake: make(chan struct{}, 1), done: make(chan struct{}), resync: map[state.ID]bool{},
		seen: map[state.ID]uint64{}, book: newBook(),
	}
	c.exchange.Open = c.openFiles
	return c
}

func (c *client) close() {
	c.closeOnce.Do(func() {
		close(c.done)
		_ = c.rw.Close()
	})
}

// serve answers requests until the connection ends.
func (c *client) serve() {
	defer c.s.clientWork.Done()
	defer c.leave()
	defer c.s.guard("client")
	if err := c.handshake(); err != nil {
		c.s.log.Info("client refused", "client", c.id, "malformed", malformed(err), "version", errors.Is(err, proto.ErrVersion))
		return
	}
	c.s.log.Info("client connected", "client", c.id, "version", c.conn.Agreed().Version)
	for {
		in, err := c.conn.Recv()
		if err != nil {
			c.s.log.Info("client disconnected", "client", c.id, "malformed", malformed(err))
			return
		}
		if in.Message == nil || in.Message.Kind != proto.KindRequest {
			c.s.log.Warn("client sent something other than a request", "client", c.id)
			return
		}
		err = c.answer(in.Message)
		if c.after != nil { // also for a client that has gone meanwhile
			c.after()
			c.after = nil
		}
		if err != nil {
			return
		}
	}
}

func malformed(err error) bool {
	return errors.Is(err, proto.ErrBadFrame) || errors.Is(err, proto.ErrFrameTooLarge) ||
		errors.Is(err, proto.ErrBadScreen) || errors.Is(err, proto.ErrBadMessage)
}

func (c *client) handshake() error {
	limit := time.AfterFunc(handshakeTimeout, c.close)
	defer limit.Stop()
	conn, err := proto.ServerHandshake(c.rw, proto.Hello{
		Version: proto.Version, MinVersion: proto.MinVersion,
		Capabilities: []string{proto.CapScreenDelta, proto.CapPixelMouse, proto.CapScreenImages,
			proto.CapAllKeys, proto.CapScreenLinks, proto.CapScreenMatches, proto.CapCursorDefault, proto.CapNotify,
			proto.CapFilesSudo,
			proto.CapFilesArchive,
			proto.CapFilesText,
			proto.CapFilesPermissions,
			proto.CapFilesSecurity,
			proto.CapFilesCopy,
			proto.CapBackground, proto.CapPasteGuard, proto.CapPasteAtPrompt, proto.CapPasteImage, proto.CapHandover,
			proto.CapTransfer, proto.CapFileSums, proto.CapFilesReadable, proto.CapPaneInset,
			proto.CapPaneInsetRows, proto.CapScripts, proto.CapTabKinds, proto.CapTabMirrors,
			proto.CapTabDiffs, proto.CapFilesUndo, proto.CapFilesTrash, proto.CapFilesUsage, proto.CapFilesSearches, proto.CapFilesRenameMany,
			proto.CapFilesSearch,
			proto.CapGitBlame,
			proto.CapGitClone,
			proto.CapGitClones,
			proto.CapGitCompare,
			proto.CapPanePaths,
			proto.CapLargeFiles, proto.CapLargeLimits, proto.CapLargeTell},
		Program: c.s.opts.Version, OS: runtime.GOOS,
	})
	c.conn = conn
	return err
}

// leave removes the client. Nothing else ends with it.
func (c *client) leave() {
	c.close()
	_ = c.exchange.Close()
	c.texts.close()
	c.s.dropJobs(c)
	c.endUsage()
	c.endSearchJobs()
	c.takeSudo()()
	c.endCopying()
	c.endDrag("")
	c.loseDrafts()
	c.s.ssh.leave(c.id)
	_ = c.s.update(launch{}, func() error {
		if !c.attached {
			return nil
		}
		c.attached = false
		return c.s.session.Detach(c.id)
	})
	c.s.mu.Lock()
	c.dropPopup()
	c.releaseTerminal()
	if c.s.active == c {
		c.s.active = nil
	}
	delete(c.s.clients, c)
	c.s.mu.Unlock()
}

// send delivers events and screens until the connection ends. While it waits
// for a slow client, changes add up in the panes and are sent as one.
func (c *client) send() {
	defer c.s.clientWork.Done()
	defer c.close()
	defer c.s.guard("sending to a client")
	for await(c, c.wake) {
		found, err := c.flush()
		if err != nil {
			return
		}
		// The echo of a key must not wait for a round without news.
		if found && !await(c, time.After(frameGap)) {
			return
		}
	}
}

// flush sends what is new, except for pixels, and reports whether there was
// anything.
func (c *client) flush() (found bool, err error) {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	b := c.book
	news := c.s.fetch(c, b)
	found = len(news.events) > 0
	for _, m := range news.events {
		if err := c.conn.Send(m); err != nil {
			return found, err
		}
	}
	if err := c.forget(b, news.closed); err != nil {
		return found, err
	}
	b.look(news)
	for _, sh := range b.visible {
		f, images := sh.p.frame(sh, c.conn.Agreed())
		if f != nil {
			found = true
			if err := c.sendScreen(f); err != nil {
				return found, err
			}
			sh.revision = f.Revision
		}
		if images != nil {
			found = true
			if err := c.conn.SendPlacements(images); err != nil {
				return found, err
			}
		}
	}
	return found, nil
}

func (c *client) sendScreen(f *proto.Screen) error {
	err := c.conn.SendScreen(f)
	if errors.Is(err, proto.ErrFrameTooLarge) {
		shortenText(f)
		err = c.conn.SendScreen(f)
	}
	return err
}

type news struct {
	events []*proto.Message
	panes  []*pane
	resync map[state.ID]bool
	closed []*shown
}

// fetch takes everything new for an attached client.
func (s *Server) fetch(c *client, b *book) news {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := news{resync: c.resync, closed: s.closed(c, b)}
	c.resync = map[state.ID]bool{}
	if c.terminal != nil {
		return s.terminalNews(c, n)
	}
	events, ok := s.session.EventsSince(c.seq)
	c.seq = s.session.EventSeq
	if !ok {
		// An event needs a number, also in a session without any yet.
		reset := &proto.Message{Kind: proto.KindEvent, Seq: max(c.seq, 1), Method: api.EventReset}
		n.events = append(n.events, reset)
	}
	for _, e := range events {
		n.events = append(n.events, s.eventMessage(c, e))
	}
	if c.clip != nil {
		n.events = append(n.events, &proto.Message{
			Kind: proto.KindEvent, Seq: c.seq, Method: api.EventClipboard, Params: encode(c.clip),
		})
		c.clip = nil
	}
	if c.bell != nil {
		n.events = append(n.events, &proto.Message{
			Kind: proto.KindEvent, Seq: c.seq, Method: api.EventBell, Params: encode(c.bell),
		})
		c.bell = nil
	}
	for _, e := range c.commands {
		n.events = append(n.events, &proto.Message{
			Kind: proto.KindEvent, Seq: max(c.seq, 1), Method: api.EventCommandEnded, Params: encode(e),
		})
	}
	c.commands = nil
	n.events = append(n.events, c.takeLargeNews()...)
	n.events = append(n.events, c.takeTold()...)
	if m := c.notification(); m != nil {
		n.events = append(n.events, m)
	}
	if m := c.farewell(); m != nil {
		n.events = append(n.events, m)
	}
	if c.paneGitDue {
		n.events = append(n.events, &proto.Message{
			Kind: proto.KindEvent, Seq: max(c.seq, 1), Method: api.EventPaneGit,
			Params: encode(api.Event{Pane: c.paneGit.pane, PaneGit: c.paneGit.wire()}),
		})
		c.paneGitDue = false
	}
	for _, id := range s.visible(c) {
		n.panes = append(n.panes, s.panes[id])
	}
	if c.popup != nil && c.inFront() {
		n.panes = append(n.panes, c.popup)
	}
	return n
}

// eventMessage is called with s.mu held.
func (s *Server) eventMessage(c *client, e state.Event) *proto.Message {
	out := api.Event{Space: e.Space, Tab: e.Tab, Stack: e.Stack, Pane: e.Pane, Group: e.Group, Client: e.Client, Code: e.Code,
		View: s.movedView(c, e)}
	if movesView(e) {
		out.Pane = s.wirePane(c, e.Tab, e.Pane)
	}
	if p := s.panes[e.Pane]; p != nil && e.Kind == state.EvPaneUpdated {
		info := s.paneFor(c, p)
		out.Info = &info
	}
	if e.Kind == state.EvSpaceMetadata {
		out.Tokens = s.spaceTokens()[e.Space]
	}
	if e.Kind == state.EvNotice {
		out.Text = s.notice
	}
	if sp, err := s.session.FindSpace(e.Space); err == nil {
		out.SpaceAgents = s.agentStatus(c, sp.Tabs...)
	}
	if info, ok := s.git[e.Space]; ok && e.Kind == state.EvSpaceGit {
		out.Git = &info
	}
	if sum, ok := s.gitFolders[e.Space]; ok && e.Kind == state.EvSpaceGit {
		out.Folder = &sum
	}
	if _, t, err := s.session.FindTab(e.Tab); err == nil {
		out.TabAgents = s.agentStatus(c, t)
	}
	return &proto.Message{Kind: proto.KindEvent, Seq: e.Seq, Method: e.Kind, Params: encode(out)}
}
