package server

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// seesMirrors attaches a client that knows mirrors.
func (s *testServer) seesMirrors(cols, rows int) *testClient {
	s.t.Helper()
	c := s.connect(proto.CapScreenDelta, proto.CapTabKinds, proto.CapTabMirrors)
	c.must(api.MethodClientAttach, api.Size{Cols: cols, Rows: rows}, nil)
	return c
}

// beside is a server with two spaces. The client is in the first one, which mirrors the
// terminal of the second one on the right of its own.
type besideRig struct {
	s            *testServer
	fake         *fakeStarter
	c            *testClient
	here, agent  api.Created
	term, second *fakeTerm // of agent and here
	mirror       api.TabOpened
}

func besideOn(t *testing.T, s *testServer, fake *fakeStarter, c *testClient) *besideRig {
	t.Helper()
	b := &besideRig{s: s, fake: fake, c: c}
	b.agent = c.space(api.Launch{Dir: t.TempDir()})
	b.term = fake.next(t)
	b.here = c.space(api.Launch{Dir: t.TempDir()})
	b.second = fake.next(t)
	b.mirror = c.open(api.TabOpen{Kind: state.KindMirror, Space: b.here.Space, Of: b.agent.Pane, Side: api.Right, Focus: true})
	return b
}

func newBeside(t *testing.T) *besideRig {
	t.Helper()
	fake := newFake()
	s := startServer(t, fake)
	return besideOn(t, s, fake, s.seesMirrors(100, 30))
}

// wants compares the size the program is to have. It is settled once a request is answered.
func (b *besideRig) wants(what string, cols, rows uint16) {
	b.s.t.Helper()
	if got := b.s.pane(b.agent.Pane).wanted(); got.Cols != cols || got.Rows != rows {
		b.s.t.Errorf("%s: the program has %dx%d, want %dx%d", what, got.Cols, got.Rows, cols, rows)
	}
	b.term.waitSize(b.s.t, cols, rows)
}

func TestMirrorBringsTheTerminal(t *testing.T) {
	b := newBeside(t)
	st := b.c.state()
	v := st.View
	if v.Space != b.here.Space || v.Tab != b.mirror.Tab || v.Pane != b.agent.Pane || v.Terminal != "" || len(v.Shown) != 2 || len(st.Panes) != 2 {
		t.Errorf("view %+v, panes %+v", v, st.Panes)
	}
	if tab := tabIn(t, st, b.mirror.Tab); tab.Kind != state.KindMirror || tab.Of != b.agent.Pane || b.mirror.Stack == b.c.stacks(b.here.Space)[0].ID {
		t.Errorf("tab %+v in %+v", tab, b.mirror)
	}
	b.term.print(t, "from over there")
	b.c.waitScreen(b.agent.Pane, "from over there")
	b.c.typeText(b.agent.Pane, "yes")
	b.term.waitInput(t, "yes")
	b.c.must(api.MethodPaneScroll, api.PaneScroll{Pane: b.agent.Pane, Lines: -1}, nil)
	e := b.c.waitEvent(state.EvClientView, func(e api.Event) bool { return e.Tab == b.mirror.Tab })
	if e.Pane != b.agent.Pane || e.Space != b.here.Space || e.View.Pane != b.agent.Pane {
		t.Errorf("event %+v, view %+v", e, e.View)
	}
}

func TestWhereAMirrorOpens(t *testing.T) {
	b := newBeside(t)
	again := b.c.open(api.TabOpen{Kind: state.KindMirror, Space: b.here.Space, Of: b.agent.Space, Side: api.Left})
	if want := b.mirror; again.Tab != want.Tab || again.Stack != want.Stack || !again.AlreadyOpen {
		t.Errorf("opened again %+v, want %+v", again, want)
	}
	first := 0
	b.c.must(api.MethodTabClose, api.Target{ID: b.mirror.Tab}, nil)
	at := b.c.open(api.TabOpen{Kind: state.KindMirror, Space: b.here.Space, Of: b.agent.Tab, Index: &first})
	if tabs := b.c.stacks(b.here.Space)[0].Tabs; tabs[0] != at.Tab || len(tabs) != 2 {
		t.Errorf("tabs %v, want %s first", tabs, at.Tab)
	}
}

func TestRefusedMirrors(t *testing.T) {
	b := newBeside(t)
	files := b.c.open(api.TabOpen{Kind: state.KindFiles, Space: b.agent.Space})
	minus, zero := -1, 0
	before := b.c.tabIDs()
	mirror := func(change func(*api.TabOpen)) api.TabOpen {
		p := api.TabOpen{Kind: state.KindMirror, Space: b.agent.Space, Of: b.here.Pane}
		change(&p)
		return p
	}
	for code, all := range map[string][]api.TabOpen{
		api.CodeInvalid: {
			mirror(func(p *api.TabOpen) { p.Of = "" }), mirror(func(p *api.TabOpen) { p.Of = b.agent.Pane }),
			mirror(func(p *api.TabOpen) { p.Of = b.mirror.Tab }), mirror(func(p *api.TabOpen) { p.Space, p.Of = b.here.Space, files.Tab }),
			mirror(func(p *api.TabOpen) { p.Index = &minus }), mirror(func(p *api.TabOpen) { p.Index, p.Side = &zero, api.Up }),
			mirror(func(p *api.TabOpen) { p.Ratio = 0.5 }), mirror(func(p *api.TabOpen) { p.Side, p.Ratio = api.Up, 2 }),
			mirror(func(p *api.TabOpen) { p.Side = "middle" }), {Kind: state.KindFile, Path: "a", Of: b.agent.Pane},
		},
		api.CodeNotFound: {
			mirror(func(p *api.TabOpen) { p.Of = "pn_none" }), {Kind: state.KindGit, Of: "pn_none"},
			mirror(func(p *api.TabOpen) { p.Space = "sp_none" }),
		},
	} {
		for _, p := range all {
			b.c.wantCode(code, api.MethodTabOpen, p)
		}
	}
	if got := b.c.tabIDs(); !slices.Equal(got, before) {
		t.Errorf("a refusal changed the tabs %v to %v", before, got)
	}
	var e *proto.Error
	if err := b.c.call(api.MethodPaneClose, api.Target{ID: b.mirror.Tab}, nil); !errors.As(err, &e) || !strings.Contains(e.Message, "mirrors pane") {
		t.Errorf("closing the pane of a mirror: %v", err)
	}
}

func TestSizeAtBothPlaces(t *testing.T) {
	b := newBeside(t)
	b.wants("opened", 49, 30)
	other := b.s.seesMirrors(80, 24)
	other.must(api.MethodPaneFocus, api.Target{ID: b.agent.Pane}, nil)
	b.wants("focused there", 79, 24)
	b.term.print(t, "for both")
	other.waitScreen(b.agent.Pane, "for both")
	b.c.waitScreen(b.agent.Pane, "for both")

	b.c.must(api.MethodClientResize, api.Size{Cols: 120, Rows: 40}, nil)
	b.wants("resized here", 79, 24)
	b.c.typeText(b.agent.Pane, "x")
	b.wants("typed here", 59, 40)
	other.must(api.MethodClientResize, api.Size{Cols: 70, Rows: 20}, nil)
	b.wants("resized there", 59, 40)
	b.c.must(api.MethodPaneFocus, api.Target{ID: b.here.Pane}, nil)
	b.wants("used the tab beside it", 59, 40)

	// What covers a part of it counts only where it has its size from.
	other.must(api.MethodPaneInset, api.PaneInset{Pane: b.agent.Pane, Rows: 5}, nil)
	b.wants("covered there", 59, 40)
	b.c.must(api.MethodPaneInset, api.PaneInset{Pane: b.agent.Pane, Rows: 3}, nil)
	b.wants("covered here", 59, 37)
	other.typeText(b.agent.Pane, "x")
	b.wants("typed there", 69, 15)
	b.c.typeText(b.agent.Pane, "x")
	b.wants("typed here again", 59, 37)
	b.c.must(api.MethodTabSelect, api.Target{ID: b.agent.Tab}, nil)
	b.wants("went to the agent", 119, 35)

	b.c.must(api.MethodTabSelect, api.Target{ID: b.mirror.Tab}, nil)
	b.wants("back at the mirror", 59, 37)
	_ = b.c.conn.Close()
	b.term.waitSize(t, 69, 15)
}

func TestClosingAMirrorEndsNothing(t *testing.T) {
	for what, target := range map[string]func(b *besideRig) (string, state.ID){
		"tab":   func(b *besideRig) (string, state.ID) { return api.MethodTabClose, b.mirror.Tab },
		"space": func(b *besideRig) (string, state.ID) { return api.MethodSpaceClose, b.here.Space },
	} {
		b := newBeside(t)
		b.term.front(claudeJob)
		if got := b.c.closeCheck(b.mirror.Tab); got.Unknown || len(got.Programs) != 0 {
			t.Errorf("%s: closing would end %+v", what, got)
		}
		method, id := target(b)
		b.c.must(method, api.Target{ID: id}, nil)
		b.term.print(t, "still here")
		b.c.must(api.MethodPaneFocus, api.Target{ID: b.agent.Pane}, nil)
		b.c.waitScreen(b.agent.Pane, "still here")
		b.wants(what, 99, 30)
	}
}

func TestMirrorEndsWithTheProgram(t *testing.T) {
	b := newBeside(t)
	b.term.exit(pty.Result{})
	b.c.waitEvent(state.EvTabClosed, func(e api.Event) bool { return e.Tab == b.mirror.Tab })
	st := b.c.state()
	if len(st.Spaces) != 1 || len(b.c.stacks(b.here.Space)) != 1 || st.View.Tab != b.here.Tab {
		t.Errorf("state %s", encode(st))
	}
	b.second.waitSize(t, 99, 30)
}

// Whoever sees the mirror sees the agent, which counts only for its own space.
func TestAgentInAMirror(t *testing.T) {
	b := newBeside(t)
	b.term.print(t, report("working"))
	b.c.waitStatus(b.agent.Pane, "claude", api.AgentWorking)
	b.term.print(t, report("idle"))
	b.c.waitStatus(b.agent.Pane, "claude", api.AgentIdle)
	st := b.c.state()
	if st.AgentStatus[b.here.Space] != "" || st.AgentStatus[b.mirror.Tab] != "" || st.AgentStatus[b.agent.Space] != api.AgentIdle {
		t.Errorf("status %+v", st.AgentStatus)
	}
	var list api.Agents
	b.c.must(api.MethodAgentList, nil, &list)
	if len(list.Agents) != 1 || !list.Agents[0].Focused || list.Agents[0].Space != b.agent.Space {
		t.Errorf("agents %+v", list.Agents)
	}
}

// The folder of the agent opens beside its mirror, once for each folder.
func TestTabsForTheFolderOfAMirror(t *testing.T) {
	c, at, dir := gitSpace(t)
	pane := c.state().Spaces[0].Tabs[0].Pane.ID
	other := t.TempDir()
	here := c.space(api.Launch{Dir: other})
	open := func(kind state.Kind, of state.ID) api.TabOpened {
		t.Helper()
		return c.open(api.TabOpen{Kind: kind, Space: here.Space, Of: of, Focus: true})
	}
	mirror := c.open(api.TabOpen{Kind: state.KindMirror, Space: here.Space, Of: pane})
	files, own := open(state.KindFiles, mirror.Tab), open(state.KindFiles, here.Pane)
	git := open(state.KindGit, files.Tab)
	st := c.state()
	if a, b := tabIn(t, st, files.Tab), tabIn(t, st, own.Tab); !samePath(a.Dir, dir) || !a.Away || !samePath(b.Dir, other) || b.Away {
		t.Errorf("tabs %+v and %+v", a, b)
	}
	if again := open(state.KindFiles, pane); again.Tab != files.Tab || !again.AlreadyOpen || files.Space != here.Space {
		t.Errorf("opened again %+v, want %+v", again, files)
	}
	if plain := c.open(api.TabOpen{Kind: state.KindFiles, Space: here.Space}); plain.Tab != own.Tab {
		t.Errorf("the files of the space are %+v, want %+v", plain, own)
	}
	var status api.GitStatus
	c.must(api.MethodGitStatus, api.GitStatusRead{GitAt: api.GitAt{Space: git.Tab, Repo: at.Repo}}, &status)
	var list api.FileList
	c.must(api.MethodFilesList, api.FilesList{FilesAt: api.FilesAt{Space: mirror.Tab}}, &list)
	if !samePath(list.Root, dir) {
		t.Errorf("the mirror is in %q", list.Root)
	}
	c.must(api.MethodTabSelect, api.Target{ID: mirror.Tab}, nil)
	stand := c.waitEvent(api.EventPaneGit, func(e api.Event) bool { return e.PaneGit != nil && e.PaneGit.Pane == mirror.Tab })
	if !samePath(stand.PaneGit.Dir, dir) || stand.PaneGit.Folder == nil {
		t.Errorf("stand %+v", stand.PaneGit)
	}
	// Also with nothing in the space that has its own folder.
	c.must(api.MethodPaneClose, api.Target{ID: here.Pane}, nil)
	c.must(api.MethodTabClose, api.Target{ID: own.Tab}, nil)
	if again := open(state.KindFiles, mirror.Tab); again.Tab != files.Tab {
		t.Errorf("opened again %+v, want %+v", again, files)
	}
}

// What a client opens from a pane goes beside where it has it.
func TestOpenedFromAMirror(t *testing.T) {
	b := newBeside(t)
	b.c.must(api.MethodCommandRun, api.CommandRun{Pane: b.agent.Pane, Type: api.CommandInPane, Command: "true"}, nil)
	b.fake.next(t)
	if v := b.c.state().View; v.Space != b.here.Space || len(b.c.stacks(b.here.Space)) != 3 || len(b.c.stacks(b.agent.Space)) != 1 {
		t.Errorf("view %+v", v)
	}
	var made api.StackCreated
	b.c.must(api.MethodStackSplit, api.StackSplit{Stack: b.mirror.Stack, Direction: api.Down}, &made)
	if o, want := b.fake.next(t).opts, b.s.pane(b.agent.Pane).lastDir(); made.Space != b.here.Space || !samePath(o.Dir, want) {
		t.Errorf("made %+v in %q, want %q", made, o.Dir, want)
	}
}

func TestRestoreMirrors(t *testing.T) {
	save := t.TempDir()
	fake := newFake()
	s := startSaved(t, fake, save, time.Hour)
	b := besideOn(t, s, fake, s.seesMirrors(100, 30))
	before := b.c.state()
	s.stop()

	fake = newFake()
	s = startSaved(t, fake, save, time.Hour)
	c := s.seesMirrors(100, 30)
	fake.next(t)
	fake.next(t)
	after := c.state()
	if a, z := encode(before.Spaces), encode(after.Spaces); string(a) != string(z) || after.Notice != "" || after.View.Tab != b.mirror.Tab {
		t.Errorf("restored %s, want %s, view %+v", z, a, after.View)
	}
}

func TestHandoverKeepsMirrors(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server()
	b := besideOn(t, s, fake, s.seesMirrors(100, 30))
	b.wants("before", 49, 30)
	b.term.print(t, "still here")
	b.c.waitScreen(b.agent.Pane, "still here")
	resized := b.term.resizes()
	s.connect().must(api.MethodServerHandover, api.Handover{KeepAll: true}, nil)
	wait(t, "Serve to return", s.ended)

	c := h.server().seesMirrors(100, 30)
	c.waitScreen(b.agent.Pane, "still here")
	if v := c.state().View; v.Tab != b.mirror.Tab || v.Pane != b.agent.Pane || b.term.resizes() != resized {
		t.Errorf("view %+v, resized %d times", v, b.term.resizes()-resized)
	}
}

func TestOlderClientsKeepOffTheTerminalOfAMirror(t *testing.T) {
	b := newBeside(t)
	kinds := b.s.drawsTabs(100, 30)
	plain, _ := b.s.attach(100, 30)
	for what, c := range map[string]*testClient{"knows kinds": kinds, "knows panes": plain} {
		c.must(api.MethodTabSelect, api.Target{ID: b.here.Tab}, nil)
		c.must(api.MethodTabSelect, api.Target{ID: b.mirror.Tab}, nil)
		want := state.ID("")
		if c == plain {
			want = b.mirror.Tab
		}
		e := c.waitEvent(state.EvClientView, func(e api.Event) bool { return e.Tab == b.mirror.Tab && e.View != nil })
		if v := c.state().View; v.Pane != want || e.Pane != want || e.View.Pane != want {
			t.Errorf("%s: view %+v, event %+v", what, v, e)
		}
	}
	st := plain.state()
	i := slices.IndexFunc(st.Panes, func(p api.Pane) bool { return p.ID == b.mirror.Tab })
	if i < 0 || st.Panes[i].Status != api.StatusFailed || !strings.Contains(st.Panes[i].Error, "another space") {
		t.Errorf("panes %+v", st.Panes)
	}
	plain.wantCode(api.CodeInvalid, api.MethodPaneClose, api.Target{ID: st.View.Pane})
	plain.must(api.MethodTabClose, api.Target{ID: b.mirror.Tab}, nil)
	b.term.print(t, "still here")
	b.c.must(api.MethodPaneFocus, api.Target{ID: b.agent.Pane}, nil)
	b.c.waitScreen(b.agent.Pane, "still here")
}

func TestLayoutLeavesMirrorsOut(t *testing.T) {
	b := newBeside(t)
	away := b.c.open(api.TabOpen{Kind: state.KindFiles, Space: b.here.Space, Of: b.agent.Pane})
	got := b.c.exported(b.here.Space).Root
	if got.Direction != "" || len(got.Tabs) != 1 || got.Tabs[0].Kind != state.KindTerminal {
		t.Errorf("exported %+v", got)
	}
	for _, id := range []state.ID{b.mirror.Tab, away.Tab} {
		b.c.wantCode(api.CodeInvalid, api.MethodLayoutExport, api.Target{ID: id})
	}
	var made api.LayoutApplied
	b.c.must(api.MethodLayoutApply, api.LayoutApply{Tab: b.mirror.Tab, Layout: api.Layout{Format: api.LayoutFormat, Root: got}}, &made)
	b.fake.next(t)
	if !testutil.Wait(deadline, func() bool { return b.s.pane(b.agent.Pane) != nil && len(b.c.stacks(b.here.Space)) == 2 }) || made.Space != b.here.Space {
		t.Errorf("applied %+v", made)
	}
	b.wants("mirror replaced", 99, 30)
}

func TestMirroredWorktreeIsItsOwn(t *testing.T) {
	c, at, dir, trees := treeSpace(t)
	path := filepath.Join(trees, "topic")
	made := addTree(t, c, at, "topic", true, path)
	other := c.space(api.Launch{Dir: path})
	// Its folder is that of a worktree the space has a group for.
	git := c.open(api.TabOpen{Kind: state.KindGit, Space: at.Space, Of: other.Pane})
	if tab := tabIn(t, c.state(), git.Tab); tab.Group != made.Group || tab.Away {
		t.Errorf("opened %+v", tab)
	}
	// A space with nothing but a mirror is not that of the repository.
	repo := filepath.Join(dir, filepath.FromSlash(at.Repo))
	agent := c.space(api.Launch{Dir: repo})
	c.open(api.TabOpen{Kind: state.KindMirror, Space: other.Space, Of: agent.Pane})
	c.must(api.MethodPaneClose, api.Target{ID: other.Pane}, nil)
	var opened api.WorktreeOpened
	c.must(api.MethodGitWorktreeOpen, api.WorktreeOpen{GitAt: at, Path: repo}, &opened)
	if opened.Space != agent.Space {
		t.Errorf("opened %+v", opened)
	}
}
