// Package clienttest imitates a server for tests of a client. It keeps a real
// layout and answers like a server, but has no programs: tests say what their
// panes show.
package clienttest

import (
	"encoding/json"
	"errors"
	"net"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const me state.ClientID = "c1"

// Request is what a client asked for.
type Request struct {
	Method string
	Params string // JSON
}

// Server is one end of a connection.
type Server struct {
	t    testing.TB
	conn *proto.Conn
	line *line

	sendMu sync.Mutex // one frame after the other, in the order of the state

	mu       sync.Mutex
	session  *state.Session
	info     map[state.ID]api.Pane
	revision uint64
	sent     uint64 // events up to here
	attached bool
	requests []Request
	refuse   map[string]string // method to error code
	selected string            // the answer to pane.selection
	link     string            // the answer to pane.link_at
	agents   map[state.ID]string
	git      map[state.ID]api.Git
	folders  map[state.ID]api.GitFolder
	paneGit  *api.PaneGit
	dirs     api.Dirs
	answers  map[string]Answer
	notice   string
	framing  state.Framing
	problems []string // the answer to config.reload and config.check
	popup    state.ID // the pane of a popup, empty without one

	background bool // the client is in it
}

// Problems sets what the server finds wrong in the settings.
func (s *Server) Problems(problems ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.problems = problems
}

// Answer makes the result of a request from its arguments, or a refusal with a
// code. A string as result of a refusal is its message.
type Answer func(params json.RawMessage) (result any, code string)

// Start returns a server and the client's end of the connection to it. setup
// prepares the session, nil leaves it empty. An older server lacks capabilities.
func Start(t testing.TB, setup func(*state.Session), lacks ...string) (*Server, *proto.Conn) {
	t.Helper()
	near, far := net.Pipe()
	s := &Server{t: t, line: &line{Conn: near}, session: state.New(), info: map[state.ID]api.Pane{}, refuse: map[string]string{},
		agents: map[state.ID]string{}, git: map[state.ID]api.Git{},
		folders: map[state.ID]api.GitFolder{}}
	if setup != nil {
		setup(s.session)
	}
	hello := proto.Hello{
		Version: proto.Version, MinVersion: proto.MinVersion,
		Capabilities: capabilities(lacks), Program: "test",
	}
	ready := make(chan error, 1)
	go func() {
		var err error
		s.conn, err = proto.ServerHandshake(s.line, hello)
		ready <- err
	}()
	conn, err := proto.ClientHandshake(&clientEnd{far, s.line}, hello)
	if err = errors.Join(err, <-ready); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		s.serve()
	}()
	t.Cleanup(func() {
		_ = conn.Close()
		_ = s.conn.Close()
		<-ended
	})
	return s, conn
}

// Close ends the connection like a server that stops.
func (s *Server) Close() { _ = s.conn.Close() }

// Refuse lets a method fail with a code from now on.
func (s *Server) Refuse(method, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuse[method] = code
}

// Selected sets the text of the selection in every pane.
func (s *Server) Selected(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.selected = text
}

// Link sets the address at every cell.
func (s *Server) Link(url string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.link = url
}

// Copy sends text a program in a pane put on the clipboard.
func (s *Server) Copy(pane state.ID, text string) {
	s.aside(api.EventClipboard, api.Event{Pane: pane, Text: text})
}

// Ring sends the bell of a program in a pane.
func (s *Server) Ring(pane state.ID) { s.aside(api.EventBell, api.Event{Pane: pane}) }

// HandOver tells the client that another server takes over.
func (s *Server) HandOver() { s.aside(api.EventHandover, api.Event{}) }

// aside sends an event that is not part of the event log.
func (s *Server) aside(method string, e api.Event) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.mu.Lock()
	m := &proto.Message{Kind: proto.KindEvent, Method: method, Seq: s.sent, Params: s.encode(e)}
	s.mu.Unlock()
	s.send(m)
}

// Popup sets the pane of the popup, which the state then describes.
func (s *Server) Popup(id state.ID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.popup = id
}

// CommandEnded sends the end of a command.
func (s *Server) CommandEnded(e api.Event) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.mu.Lock()
	m := &proto.Message{Kind: proto.KindEvent, Method: api.EventCommandEnded, Seq: s.sent, Params: s.encode(e)}
	s.mu.Unlock()
	s.send(m)
}

// Notification sends a notification to show.
func (s *Server) Notification(n api.Notification) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.mu.Lock()
	m := &proto.Message{Kind: proto.KindEvent, Method: api.EventNotification, Seq: max(s.sent, 1),
		Params: s.encode(api.Event{Notification: &n})}
	s.mu.Unlock()
	s.send(m)
}

// Change changes the session as another client would.
func (s *Server) Change(fn func(*state.Session)) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.mu.Lock()
	fn(s.session)
	events := s.news()
	s.mu.Unlock()
	s.send(events...)
}

// Describe sets what the server says about a pane.
func (s *Server) Describe(p api.Pane) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.mu.Lock()
	s.info[p.ID] = p
	_ = s.session.NotePane(p.ID, state.EvPaneUpdated, 0)
	events := s.news()
	s.mu.Unlock()
	s.send(events...)
}

// SetAgents sets the status of the agents in a space or tab. It reaches the
// client with the next Describe of a pane there or the next state.
func (s *Server) SetAgents(id state.ID, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.agents[id] = status
}

// Silent is the result of an Answer that is never sent, as from a server that hangs.
const Silent = "no answer"

func (s *Server) silent() string { return string(s.encode(Silent)) }

// Answer lets fn answer a method from now on.
func (s *Server) Answer(method string, fn Answer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answers == nil {
		s.answers = map[string]Answer{}
	}
	s.answers[method] = fn
}

// SetDirs sets what the server answers when it is asked for folders.
func (s *Server) SetDirs(dirs api.Dirs) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dirs = dirs
}

// Notify sets what the server says about the saved session.
func (s *Server) Notify(text string) {
	s.mu.Lock()
	s.notice = text
	s.mu.Unlock()
	s.Change((*state.Session).NoteNotice)
}

func (s *Server) send(messages ...*proto.Message) {
	for _, m := range messages {
		_ = s.conn.Send(m) // the client may be gone
	}
}

// news returns the messages for new events. The caller holds mu.
func (s *Server) news() []*proto.Message {
	events, _ := s.session.EventsSince(s.sent)
	s.sent = s.session.EventSeq
	if !s.attached {
		return nil
	}
	var out []*proto.Message
	for _, e := range events {
		p := api.Event{Space: e.Space, Tab: e.Tab, Pane: e.Pane, Group: e.Group, Client: e.Client, Code: e.Code}
		if e.Kind == state.EvPaneUpdated {
			info := s.describe(e.Pane)
			p.Info, p.SpaceAgents, p.TabAgents = &info, s.agents[e.Space], s.agents[e.Tab]
		}
		if info, ok := s.git[e.Space]; ok && e.Kind == state.EvSpaceGit {
			p.Git = &info
		}
		if sum, ok := s.folders[e.Space]; ok && e.Kind == state.EvSpaceGit {
			p.Folder = &sum
		}
		if e.Kind == state.EvNotice {
			p.Text = s.notice
		}
		out = append(out, &proto.Message{Kind: proto.KindEvent, Method: e.Kind, Seq: e.Seq, Params: s.encode(p)})
	}
	return out
}

func (s *Server) encode(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		s.t.Errorf("encode: %v", err)
	}
	return b
}

func (s *Server) describe(id state.ID) api.Pane {
	if p, ok := s.info[id]; ok {
		return p
	}
	return api.Pane{ID: id, Status: api.StatusRunning}
}

func (s *Server) serve() {
	for {
		in, err := s.conn.Recv()
		if err != nil {
			return
		}
		m := in.Message
		s.sendMu.Lock()
		s.mu.Lock()
		switch m.Method {
		case api.MethodClientAttach, api.MethodStateGet, api.MethodCloseCheck, api.MethodConfigCheck: // not asked for by the user
		default:
			s.requests = append(s.requests, Request{m.Method, string(m.Params)})
		}
		answer := &proto.Message{Kind: proto.KindResponse, ID: m.ID}
		s.answer(m, answer)
		events := s.news()
		s.mu.Unlock()
		if string(answer.Result) != s.silent() {
			s.send(answer)
		}
		s.send(events...)
		s.sendMu.Unlock()
	}
}

// answer fills in the response to a request. The caller holds mu.
func (s *Server) answer(m, out *proto.Message) {
	if code := s.refuse[m.Method]; code != "" {
		out.Error = &proto.Error{Code: code, Message: "refused"}
	} else if fn := s.answers[m.Method]; fn != nil {
		result, code := fn(m.Params)
		if code != "" {
			message, ok := result.(string)
			if !ok {
				message = "refused"
			}
			out.Error = &proto.Error{Code: code, Message: message}
			return
		}
		out.Result = s.encode(result)
	} else if err := s.handle(m.Method, m.Params); err != nil {
		out.Error = &proto.Error{Code: api.CodeInvalid, Message: err.Error()}
	} else {
		out.Result = s.encode(s.result(m.Method))
	}
}

// result is what a method returns. The caller holds mu.
func (s *Server) result(method string) any {
	switch method {
	case api.MethodPaneSelection:
		return api.SelectionText{Text: s.selected}
	case api.MethodPaneLink:
		return api.Link{URL: s.link}
	case api.MethodDirList:
		return s.dirs
	case api.MethodTabCreate:
		return api.Created{Pane: s.session.LastPane(me, s.session.LastSpace(me))}
	case api.MethodConfigReload, api.MethodConfigCheck:
		return api.ConfigReloaded{Problems: s.problems}
	}
	return s.snapshot()
}

func (s *Server) snapshot() api.State {
	st := api.State{
		Seq: s.session.EventSeq, Spaces: s.session.Spaces, Panes: []api.Pane{}, AgentStatus: s.agents, Git: s.git, Folders: s.folders, PaneGit: s.paneGit,
		Notice: s.notice, Framing: s.framing,
	}
	for _, sp := range s.session.Spaces {
		for _, t := range sp.Tabs {
			for _, id := range t.PaneIDs() {
				st.Panes = append(st.Panes, s.describe(id))
			}
		}
	}
	if s.popup != "" {
		st.Panes = append(st.Panes, s.describe(s.popup))
	}
	if v, err := s.session.View(me); err == nil && !s.background {
		st.View = &api.View{Client: v.ID, Space: v.Space, Tab: v.Tab, Pane: v.Pane}
	}
	return st
}

var sides = map[string]state.Direction{
	api.Left: state.Left, api.Right: state.Right, api.Up: state.Up, api.Down: state.Down,
}

// params holds the arguments of all methods that change the layout.
type params struct {
	ID        state.ID `json:"id"`
	Space     state.ID `json:"space"`
	Pane      state.ID `json:"pane"`
	Direction string   `json:"direction"`
	Side      string   `json:"side"`
	Ratio     float64  `json:"ratio"`
	Name      string   `json:"name"`
	Index     int      `json:"index"`
	Cols      int      `json:"cols"`
	Rows      int      `json:"rows"`
	Group     state.ID `json:"group"`
	Right     string   `json:"right_click"`
	AutoName  bool     `json:"auto_name"`

	Background any `json:"background"` // a color in client.theme
}

func (s *Server) handleName(method string, p params) error {
	switch method {
	case api.MethodGroupClose:
		sp, _, err := s.session.FindPlace(p.ID)
		if err != nil {
			return err
		}
		return s.session.RemoveGroup(sp.ID, p.ID)
	case api.MethodPaneInputSet:
		info := s.describe(p.Pane)
		info.PassRight = p.Right == api.RightClickPane
		s.info[p.Pane] = info
		return s.session.NotePane(p.Pane, state.EvPaneUpdated, 0)
	case api.MethodPaneClose:
		return s.session.ClosePane(p.ID)
	case api.MethodPaneRename:
		return s.session.RenamePane(p.ID, p.Name)
	case api.MethodSpaceRename:
		return s.session.RenameSpace(p.ID, p.Name)
	case api.MethodSpacePin, api.MethodSpaceUnpin:
		return s.session.PinSpace(p.ID, method == api.MethodSpacePin)
	}
	return s.session.CloseSpace(p.ID)
}

func (s *Server) handle(method string, raw json.RawMessage) error {
	var p params
	if raw != nil {
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
	}
	focus := func(id state.ID, err error) error {
		return errors.Join(err, s.session.FocusPane(me, id))
	}
	switch method {
	case api.MethodClientAttach:
		return s.attach(p)
	case api.MethodClientBackground:
		return s.place(p.Background == true)
	case api.MethodClientResize:
		return s.session.SetSize(me, p.Cols, p.Rows)
	case api.MethodSpaceCreate:
		sp, err := s.session.FindSpace(s.newSpace(p))
		return focus(sp.Tabs[0].PaneIDs()[0], err)
	case api.MethodTabCreate:
		id, err := s.session.NewTab(p.Space, "", p.Group)
		_, tab, findErr := s.session.FindTab(id)
		if err = errors.Join(err, findErr); err != nil {
			return err
		}
		return focus(tab.PaneIDs()[0], nil)
	case api.MethodPaneSplit:
		return focus(s.session.SplitPane(p.Pane, sides[p.Direction], p.Ratio))
	}
	return s.change(method, p)
}

func (s *Server) change(method string, p params) error {
	switch method {
	case api.MethodSpaceSelect:
		return s.session.SelectSpace(me, p.ID)
	case api.MethodSpaceMove:
		return s.session.MoveSpace(p.ID, p.Index)
	case api.MethodTabClose:
		return s.session.CloseTab(p.ID)
	case api.MethodTabRename:
		return s.session.RenameTab(p.ID, p.Name)
	case api.MethodTabMove:
		return s.session.MoveTab(p.ID, p.Space, p.Index)
	case api.MethodTabSelect:
		return s.session.SelectTab(me, p.ID)
	case api.MethodPaneClose, api.MethodPaneRename, api.MethodSpaceRename, api.MethodSpaceClose, api.MethodGroupClose,
		api.MethodSpacePin, api.MethodSpaceUnpin, api.MethodPaneInputSet:
		return s.handleName(method, p)
	case api.MethodPaneFocus:
		return s.session.FocusPane(me, p.ID)
	case api.MethodPaneZoom:
		return s.session.ToggleZoom(p.ID)
	case api.MethodPaneRatio, api.MethodPaneEven:
		return s.border(method, p)
	case api.MethodPaneFocusDirection, api.MethodPaneSwap:
		to, ok, err := s.session.Neighbor(p.Pane, sides[p.Direction])
		if err != nil || !ok {
			return err
		}
		if method == api.MethodPaneSwap {
			return s.session.SwapPanes(p.Pane, to)
		}
		return s.session.FocusPane(me, to)
	}
	return nil // about programs
}

func (s *Server) border(method string, p params) error {
	if method == api.MethodPaneEven {
		return s.session.EvenRow(p.Pane, sides[p.Side])
	}
	return s.session.SetBorder(p.Pane, sides[p.Side], p.Ratio)
}
