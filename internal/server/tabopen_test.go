package server

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// drawsTabs attaches a client that knows tabs without a terminal.
func (s *testServer) drawsTabs(cols, rows int) *testClient {
	s.t.Helper()
	c := s.connect(proto.CapScreenDelta, proto.CapTabKinds)
	c.must(api.MethodClientAttach, api.Size{Cols: cols, Rows: rows}, nil)
	return c
}

func (c *testClient) open(p api.TabOpen) (out api.TabOpened) {
	c.t.Helper()
	c.must(api.MethodTabOpen, p, &out)
	return out
}

// tabIDs says whether a refusal has changed something. Programs that start meanwhile cause events of their own.
func (c *testClient) tabIDs() (ids []state.ID) {
	c.t.Helper()
	for _, sp := range c.state().Spaces {
		for _, tab := range sp.Tabs {
			ids = append(ids, tab.ID)
		}
	}
	return ids
}

func tabIn(t *testing.T, st api.State, id state.ID) state.Tab {
	t.Helper()
	for _, sp := range st.Spaces {
		for _, tab := range sp.Tabs {
			if tab.ID == id {
				return *tab
			}
		}
	}
	t.Fatalf("tab %s is gone", id)
	return state.Tab{}
}

func TestOpenTabShowsTheOneThatIsThere(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c := s.drawsTabs(100, 40)
	dir := t.TempDir()
	home := c.space(api.Launch{Dir: dir})
	fake.next(t)
	left := c.stacks(home.Space)[0].ID
	files := c.open(api.TabOpen{Kind: state.KindFiles, Focus: true})
	c.waitEvent(state.EvTabCreated, func(e api.Event) bool { return e.Tab == files.Tab && e.Stack == left })
	shown := c.waitEvent(state.EvClientView, func(e api.Event) bool { return e.Tab == files.Tab })
	if shown.Pane != "" || shown.View == nil || shown.View.Pane != "" || shown.View.Terminal != home.Pane {
		t.Errorf("event %+v, view %+v", shown, shown.View)
	}
	st := c.state()
	if tab := tabIn(t, st, files.Tab); files.AlreadyOpen || tab.Kind != state.KindFiles || tab.Dir != dir || tab.Pane.ID != "" {
		t.Errorf("opened %+v: %+v", files, tab)
	}
	if len(st.Panes) != 1 || st.View.Tab != files.Tab || st.View.Terminal != home.Pane {
		t.Errorf("panes %+v, view %+v", st.Panes, st.View)
	}
}

// Requests that name the tab are about the folder it shows, wherever the terminal of the space goes.
func TestRequestsAboutTheFolderOfATab(t *testing.T) {
	c, at, dir := gitSpace(t)
	files := c.open(api.TabOpen{Kind: state.KindFiles, Space: at.Space})
	other := t.TempDir()
	first := c.state().Spaces[0].Tabs[0].Pane.ID
	c.must(api.MethodTabCreate, api.TabCreate{Space: at.Space, Launch: api.Launch{Dir: other}}, nil)
	c.must(api.MethodPaneClose, api.Target{ID: first}, nil)
	var list api.FileList
	c.must(api.MethodFilesList, api.FilesList{FilesAt: api.FilesAt{Space: at.Space}}, &list)
	if list.Root != other {
		t.Fatalf("the space is in %q, want %q", list.Root, other)
	}
	c.must(api.MethodFilesList, api.FilesList{FilesAt: api.FilesAt{Space: files.Tab}}, &list)
	var repos api.GitRepos
	c.must(api.MethodGitRepos, api.GitReposList{Space: files.Tab}, &repos)
	var path api.FullPath
	c.must(api.MethodPathOf, api.PathAt{FilesAt: api.FilesAt{Space: files.Tab, Path: "a"}}, &path)
	if list.Root != dir || repos.Root != dir || path.Path != filepath.Join(dir, "a") {
		t.Errorf("files of %q, repositories of %q, path %q, want %q", list.Root, repos.Root, path.Path, dir)
	}
	var status api.GitStatus
	c.must(api.MethodGitStatus, api.GitStatusRead{GitAt: api.GitAt{Space: files.Tab, Repo: at.Repo}}, &status)
	c.wantCode(api.CodeNotFound, api.MethodFilesList, api.FilesList{FilesAt: api.FilesAt{Space: "tb_none"}})
}

func TestOpenTabFindsTheOneOfAnotherStack(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c := s.drawsTabs(100, 40)
	dir := t.TempDir()
	home := c.space(api.Launch{Dir: dir})
	fake.next(t)
	left := c.stacks(home.Space)[0].ID
	files := c.open(api.TabOpen{Kind: state.KindFiles, Focus: true})
	var right api.StackCreated
	c.must(api.MethodStackSplit, api.StackSplit{Stack: left, Direction: api.Right, Focus: true}, &right)
	if o := fake.next(t).opts; o.Dir != dir { // the active tab there shows files
		t.Errorf("a program beside the files starts in %q", o.Dir)
	}
	again := c.open(api.TabOpen{Kind: state.KindFiles, Space: home.Space, Stack: right.Stack, Focus: true})
	if want := (api.TabOpened{Space: home.Space, Stack: left, Tab: files.Tab, AlreadyOpen: true}); again != want {
		t.Errorf("opened again %+v, want %+v", again, want)
	}
	if v := c.state().View; v.Tab != files.Tab || v.Stack != left || v.Terminal != right.Pane {
		t.Errorf("view %+v", v)
	}
	// Without the focus nothing is shown.
	git := c.open(api.TabOpen{Kind: state.KindGit, Stack: right.Stack})
	if v := c.state().View; git.Stack != right.Stack || v.Tab != files.Tab {
		t.Errorf("opened %+v, view %+v", git, v)
	}

	before := c.tabIDs()
	c.wantCode(api.CodeInvalid, api.MethodTabOpen, api.TabOpen{})
	c.wantCode(api.CodeInvalid, api.MethodTabOpen, api.TabOpen{Kind: "file"})
	c.wantCode(api.CodeNotFound, api.MethodTabOpen, api.TabOpen{Kind: state.KindGit, Space: "sp_none"})
	c.wantCode(api.CodeNotFound, api.MethodTabOpen, api.TabOpen{Kind: state.KindGit, Group: "gr_none"})
	c.wantCode(api.CodeNotFound, api.MethodTabOpen, api.TabOpen{Kind: state.KindGit, Stack: "st_none"})
	if got := c.tabIDs(); !slices.Equal(got, before) {
		t.Errorf("a refusal changed the tabs %v to %v", before, got)
	}
}

func TestTabsOfAWorktreeAreItsOwn(t *testing.T) {
	c, at, dir, trees := treeSpace(t)
	path := filepath.Join(trees, "topic")
	made := addTree(t, c, at, "topic", true, path)
	own := c.open(api.TabOpen{Kind: state.KindGit, Group: made.Group})
	main := c.open(api.TabOpen{Kind: state.KindGit})
	st := c.state()
	if a, b := tabIn(t, st, own.Tab), tabIn(t, st, main.Tab); !samePath(a.Dir, path) || a.Group != made.Group || !samePath(b.Dir, dir) || b.Group != "" {
		t.Errorf("tabs %+v and %+v", a, b)
	}
	if again := c.open(api.TabOpen{Kind: state.KindGit, Group: made.Group}); again.Tab != own.Tab {
		t.Errorf("opened again %+v", again)
	}
	// It is not the terminal of the worktree: opening that starts one.
	c.must(api.MethodPaneClose, api.Target{ID: made.Pane}, nil)
	var opened api.WorktreeOpened
	c.must(api.MethodGitWorktreeOpen, api.WorktreeOpen{GitAt: at, Path: path}, &opened)
	if opened.Group != made.Group || opened.Pane == "" || opened.Tab == own.Tab {
		t.Errorf("opened %+v", opened)
	}
	c.must(api.MethodGroupClose, api.Target{ID: made.Group}, nil)
	for _, tab := range c.state().Spaces[0].Tabs {
		if tab.ID == own.Tab {
			t.Error("the tab of the worktree is left")
		}
	}
}

func TestCloseTabWithoutATerminal(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c := s.drawsTabs(80, 24)
	dir := t.TempDir()
	home := c.space(api.Launch{Dir: dir})
	term := fake.next(t)
	files := c.open(api.TabOpen{Kind: state.KindFiles, Focus: true})
	if got := c.closeCheck(files.Tab); got.Unknown || len(got.Programs) != 0 {
		t.Errorf("closing would end %+v", got)
	}
	c.must(api.MethodTabClose, api.Target{ID: files.Tab}, nil)
	if v := c.state().View; v.Pane != home.Pane {
		t.Errorf("view %+v", v)
	}
	files = c.open(api.TabOpen{Kind: state.KindFiles})
	term.exit(pty.Result{})
	c.waitEvent(state.EvTabClosed, func(e api.Event) bool { return e.Tab == home.Tab })
	st := c.state()
	if len(st.Spaces) != 1 || st.View.Tab != files.Tab || st.View.Terminal != "" || len(st.Panes) != 0 {
		t.Fatalf("state %s", encode(st))
	}
	// The space has its folder from the tab now.
	git := c.open(api.TabOpen{Kind: state.KindGit})
	if tab := tabIn(t, c.state(), git.Tab); tab.Dir != dir {
		t.Errorf("git shows %q", tab.Dir)
	}
	var fresh api.Created
	c.must(api.MethodTabCreate, api.TabCreate{}, &fresh)
	if o := fake.next(t).opts; o.Dir != dir {
		t.Errorf("a new tab starts in %q", o.Dir)
	}
	for _, id := range []state.ID{fresh.Tab, git.Tab, files.Tab} {
		c.must(api.MethodTabClose, api.Target{ID: id}, nil)
	}
	if st := c.state(); len(st.Spaces) != 0 {
		t.Errorf("the space is left: %s", encode(st))
	}
}

func TestPaneMethodsRefuseATabWithoutATerminal(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c := s.drawsTabs(80, 24)
	c.space(api.Launch{})
	fake.next(t)
	id := c.open(api.TabOpen{Kind: state.KindFiles, Focus: true}).Tab
	for method, params := range map[string]any{
		api.MethodPaneInput:          api.PaneInput{Pane: id, Data: []byte("x")},
		api.MethodPaneKey:            api.PaneKey{Pane: id, Key: api.Key{Rune: 'x'}},
		api.MethodPanePaste:          api.PanePaste{Pane: id, Text: "x"},
		api.MethodPaneRead:           api.PaneRead{Pane: id},
		api.MethodPaneClose:          api.Target{ID: id},
		api.MethodPaneClear:          api.Target{ID: id},
		api.MethodPaneRetry:          api.Target{ID: id},
		api.MethodPaneRename:         api.Rename{ID: id, Name: "x"},
		api.MethodPaneSplit:          api.PaneSplit{Pane: id, Direction: api.Right},
		api.MethodPaneMove:           api.PaneMove{Pane: id, NewSpace: true},
		api.MethodPaneZoom:           api.PaneZoom{ID: id},
		api.MethodPaneSwap:           api.PaneSwap{Pane: id, Direction: api.Right},
		api.MethodPaneScroll:         api.PaneScroll{Pane: id, Lines: 1},
		api.MethodPaneProcesses:      api.Target{ID: id},
		api.MethodPaneInset:          api.PaneInset{Pane: id, Cols: 3},
		api.MethodPaneInputSet:       api.PaneInputSet{Pane: id, RightClick: api.RightClickPane},
		api.MethodPaneReportAgent:    api.PaneReportAgent{Pane: id, Source: "qcrew:claude", Agent: "claude", State: api.AgentIdle, Seq: 1},
		api.MethodPaneReportMetadata: api.PaneReportMetadata{Pane: id, Source: "s", Title: "x"},
		api.MethodPaneEditScrollback: api.PaneScrollback{Pane: id},
		api.MethodCommandRun:         api.CommandRun{Pane: id, Type: api.CommandInPane, Command: "true"},
		api.MethodEventsWait:         api.EventsWait{Event: state.EvPaneUpdated, Pane: id},
		api.MethodPromptOpen:         api.PromptOpen{Pane: id},
		proto.MethodScreenResync:     api.Target{ID: id},
		api.MethodAgentStart:         api.AgentStart{Pane: id, Name: "a", Kind: "claude"},
		api.MethodPathOf:             api.PathAt{Pane: id},
	} {
		var e *proto.Error
		if err := c.call(method, params, nil); !errors.As(err, &e) || e.Code != api.CodeInvalid ||
			!strings.Contains(e.Message, "shows files and has no terminal") {
			t.Errorf("%s: %v", method, err)
		}
	}
	s.connect().wantCode(api.CodeInvalid, api.MethodTerminalObserve, api.Target{ID: id})
	var e *proto.Error
	if err := c.call(api.MethodPaneInput, api.PaneInput{}, nil); !errors.As(err, &e) || !strings.Contains(e.Message, "no terminal is active") {
		t.Errorf("without a pane: %v", err)
	}
}

func TestFocusGoesToATabWithoutATerminal(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c := s.drawsTabs(80, 24)
	home := c.space(api.Launch{})
	fake.next(t)
	id := c.open(api.TabOpen{Kind: state.KindFiles, Focus: true}).Tab
	var out api.StackCreated
	c.must(api.MethodStackSplitTab, api.StackSplitTab{Tab: id, Stack: c.stacks(home.Space)[0].ID, Direction: api.Right}, &out)
	c.must(api.MethodPaneFocus, api.Target{ID: home.Pane}, nil)
	var next api.Target
	c.must(api.MethodPaneFocusDirection, api.PaneDirection{Pane: home.Pane, Direction: api.Right}, &next)
	if v := c.state().View; next.ID != id || v.Tab != id {
		t.Errorf("to the right is %q, view %+v", next.ID, v)
	}
	c.must(api.MethodPaneFocusLast, nil, nil)
	c.must(api.MethodPaneSwap, api.PaneSwap{Pane: home.Pane, Direction: api.Right}, nil)
	if v, all := c.state().View, c.stacks(home.Space); v.Tab != home.Tab || all[0].ID != out.Stack {
		t.Errorf("view %+v, stacks %+v", v, all)
	}
}

func TestRestoreTabsWithoutATerminal(t *testing.T) {
	save, dir := t.TempDir(), t.TempDir()
	fake := newFake()
	s := startSaved(t, fake, save, time.Hour)
	c := s.drawsTabs(80, 24)
	c.space(api.Launch{Dir: dir})
	fake.next(t)
	files := c.open(api.TabOpen{Kind: state.KindFiles, Focus: true})
	before := c.state()
	s.stop()

	fake = newFake()
	s = startSaved(t, fake, save, time.Hour)
	c = s.drawsTabs(80, 24)
	fake.next(t)
	after := c.state()
	if a, b := encode(before.Spaces), encode(after.Spaces); string(a) != string(b) || after.Notice != "" {
		t.Errorf("restored %s, want %s, notice %q", b, a, after.Notice)
	}
	if after.View.Tab != files.Tab || len(after.Panes) != 1 {
		t.Errorf("view %+v, panes %+v", after.View, after.Panes)
	}
	s.stop()

	// A folder that is none is refused like any other bad session.
	file := filepath.Join(save, "state.json")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var v state.Saved
	bad := strings.Replace(string(encode(before.Spaces)), `"dir":`+string(encode(dir)), `"dir":"nowhere"`, 1)
	if err := v.UnmarshalJSON([]byte(`{"names":true,"session":{"id":"se_1","next_id":99,"spaces":` + bad + `}}`)); err != nil {
		t.Fatal(err, string(b))
	}
	if checkSaved(&v) == nil {
		t.Error("a folder that is not absolute was taken")
	}
}

func TestHandoverKeepsTabsWithoutATerminal(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server()
	c := s.drawsTabs(80, 24)
	made := c.space(api.Launch{Dir: t.TempDir()})
	term := fake.next(t)
	term.print(t, "still here")
	c.waitScreen(made.Pane, "still here")
	files := c.open(api.TabOpen{Kind: state.KindFiles, Focus: true})
	before := c.state()
	s.connect().must(api.MethodServerHandover, api.Handover{KeepAll: true}, nil)
	wait(t, "Serve to return", s.ended)

	c = h.server().drawsTabs(80, 24)
	after := c.state()
	if a, b := encode(before.Spaces), encode(after.Spaces); string(a) != string(b) || after.View.Tab != files.Tab {
		t.Errorf("taken over %s, want %s, view %+v", b, a, after.View)
	}
	c.must(api.MethodPaneFocus, api.Target{ID: made.Pane}, nil)
	c.waitScreen(made.Pane, "still here")
}

// An older client takes every tab for a terminal, so it gets a pane that did not start.
func TestOlderClientGetsAPaneForEveryTab(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	home := c.space(api.Launch{})
	fake.next(t)
	files := c.open(api.TabOpen{Kind: state.KindFiles, Focus: true})
	e := c.waitEvent(state.EvClientView, func(e api.Event) bool { return e.Tab == files.Tab })
	st := c.state()
	if e.Pane != files.Tab || e.View == nil || e.View.Pane != files.Tab || st.View.Pane != files.Tab {
		t.Errorf("event %+v, view %+v", e, st.View)
	}
	i := slices.IndexFunc(st.Panes, func(p api.Pane) bool { return p.ID == files.Tab })
	if len(st.Panes) != 2 || i < 0 || st.Panes[i].Status != api.StatusFailed || !strings.Contains(st.Panes[i].Error, "newer version") {
		t.Errorf("panes %+v", st.Panes)
	}
	if !strings.Contains(string(encode(st.Spaces)), `"root":{"pane":{"id":"`+string(files.Tab)+`"}}`) {
		t.Errorf("spaces %s", encode(st.Spaces))
	}
	// It goes there and back as to any other pane.
	c.must(api.MethodPaneFocus, api.Target{ID: home.Pane}, nil)
	c.must(api.MethodPaneFocus, api.Target{ID: files.Tab}, nil)
	c.must(api.MethodTabClose, api.Target{ID: files.Tab}, nil)
	if st := c.state(); st.View.Pane != home.Pane || len(st.Panes) != 1 {
		t.Errorf("state %s", encode(st))
	}
}

func TestLayoutWithTabsWithoutATerminal(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c := s.drawsTabs(100, 40)
	dir, other := t.TempDir(), t.TempDir()
	files := api.LayoutTerminal{Kind: state.KindFiles, Dir: dir}
	git := api.LayoutTerminal{Kind: state.KindGit, Name: "changes", Dir: other}
	term := api.LayoutTerminal{Name: "edit", Dir: dir}
	apply := func(p api.LayoutApply, root *api.LayoutStack) (out api.LayoutApplied) {
		t.Helper()
		p.Layout = api.Layout{Format: api.LayoutFormat, Root: root}
		c.must(api.MethodLayoutApply, p, &out)
		return out
	}
	want := beside(api.Right, 0.7, stackOf(files, term), stackOf(git))
	made := apply(api.LayoutApply{NewSpace: true, Focus: true}, want)
	wantLayout(t, c.exported(made.Space).Root, want)
	if v := c.state().View; made.Panes[0] != "" || made.Panes[1] == "" || made.Panes[2] != "" || v.Tab != made.Tabs[0] {
		t.Errorf("applied %+v, view %+v", made, v)
	}
	wantLayout(t, c.exported(made.Tabs[2]).Root, stackOf(git))

	// What the space has already stays as it is, and a stack only for that is left out.
	again := apply(api.LayoutApply{Space: made.Space}, want)
	if again.Tabs[0] != made.Tabs[0] || again.Tabs[2] != made.Tabs[2] || again.Tabs[1] == made.Tabs[1] {
		t.Errorf("applied again %+v after %+v", again, made)
	}
	if got := len(c.stacks(made.Space)); got != 2 {
		t.Errorf("%d stacks", got)
	}
	// An exported space can have one more of a kind, from a worktree.
	twice := apply(api.LayoutApply{NewSpace: true}, beside(api.Down, 0.5, stackOf(files), stackOf(files, term)))
	if twice.Tabs[0] != twice.Tabs[1] || twice.Tabs[0] == "" {
		t.Errorf("applied %+v", twice)
	}
	// Without a folder it is that of the tab it replaces.
	replaced := apply(api.LayoutApply{Tab: twice.Tabs[2]}, stackOf(api.LayoutTerminal{Kind: state.KindOverview}))
	if tab := tabIn(t, c.state(), replaced.Tabs[0]); tab.Dir != dir {
		t.Errorf("the overview shows %q", tab.Dir)
	}

	for what, p := range map[string]api.LayoutApply{
		"all there": {Space: made.Space, Layout: api.Layout{Root: stackOf(files)}},
		"in place":  {Tab: made.Tabs[0], Layout: api.Layout{Root: stackOf(files, term)}},
		"unknown":   {NewSpace: true, Layout: api.Layout{Root: stackOf(api.LayoutTerminal{Kind: "file", Dir: dir})}},
		"a command": {NewSpace: true, Layout: api.Layout{Root: stackOf(api.LayoutTerminal{Kind: "git", Command: []string{"x"}})}},
	} {
		p.Layout.Format = api.LayoutFormat
		before := c.tabIDs()
		c.wantCode(api.CodeInvalid, api.MethodLayoutApply, p)
		if !slices.Equal(c.tabIDs(), before) {
			t.Errorf("%s: the refusal changed something", what)
		}
	}
}

func TestStatusOfATabWithoutATerminal(t *testing.T) {
	c, at, _, trees := treeSpace(t)
	path := filepath.Join(trees, "topic")
	made := addTree(t, c, at, "topic", true, path)
	own := c.open(api.TabOpen{Kind: state.KindFiles, Group: made.Group, Focus: true})
	got := c.waitEvent(api.EventPaneGit, func(e api.Event) bool { return e.PaneGit != nil && e.PaneGit.Pane == own.Tab })
	if !samePath(got.PaneGit.Dir, path) || got.PaneGit.Git == nil || got.PaneGit.Git.Branch != "topic" {
		t.Errorf("stand %+v", got.PaneGit)
	}
}

func TestOpenFilesInTabs(t *testing.T) {
	c, at, dir := gitSpace(t)
	outside := t.TempDir()
	open := func(root, path string) api.TabOpened {
		t.Helper()
		return c.open(api.TabOpen{Kind: state.KindFile, Space: at.Space, Dir: root, Path: path})
	}
	first, second := open("", "cmd/main.go"), open("", "main.go")
	if first.Tab == second.Tab || first.AlreadyOpen || second.AlreadyOpen {
		t.Fatalf("opened %+v and %+v", first, second)
	}
	for _, again := range []api.TabOpened{open("", "cmd/main.go"), open(dir, "cmd/main.go"), open(filepath.Join(dir, "cmd")+"/", "main.go")} {
		if again.Tab != first.Tab || !again.AlreadyOpen {
			t.Errorf("opened again %+v, want %+v", again, first)
		}
	}
	far := open(outside, "hosts") // it need not be there
	st := c.state()
	if a, b := tabIn(t, st, first.Tab), tabIn(t, st, far.Tab); a.Dir != dir || a.Path != "cmd/main.go" || b.Dir != outside || b.Path != "hosts" {
		t.Errorf("tabs %+v and %+v", a, b)
	}
	var path api.FullPath
	c.must(api.MethodPathOf, api.PathAt{FilesAt: api.FilesAt{Space: far.Tab, Path: "hosts"}}, &path)
	if path.Path != filepath.Join(outside, "hosts") {
		t.Errorf("path %q", path.Path)
	}
	for _, bad := range []api.TabOpen{
		{Kind: state.KindFile}, {Kind: state.KindFile, Path: "../x"}, {Kind: state.KindFile, Path: "/etc/hosts"},
		{Kind: state.KindFile, Dir: "here", Path: "x"}, {Kind: state.KindFiles, Path: "x"}, {Kind: state.KindGit, Dir: dir},
	} {
		c.wantCode(api.CodeInvalid, api.MethodTabOpen, bad)
	}
}

func TestLayoutAndSessionKeepFiles(t *testing.T) {
	save, dir := t.TempDir(), t.TempDir()
	fake := newFake()
	s := startSaved(t, fake, save, time.Hour)
	c := s.drawsTabs(80, 24)
	file := func(path string) api.LayoutTerminal {
		return api.LayoutTerminal{Kind: state.KindFile, Dir: dir, Path: path}
	}
	want := stackOf(file("a.go"), file("b.go"))
	var made, again api.LayoutApplied
	layout := api.Layout{Format: api.LayoutFormat, Root: want}
	c.must(api.MethodLayoutApply, api.LayoutApply{NewSpace: true, Layout: layout}, &made)
	wantLayout(t, c.exported(made.Space).Root, want)
	layout.Root = stackOf(file("b.go"), file("c.go"), file("c.go"))
	c.must(api.MethodLayoutApply, api.LayoutApply{Space: made.Space, Layout: layout}, &again)
	if again.Tabs[0] != made.Tabs[1] || again.Tabs[1] != again.Tabs[2] || again.Tabs[1] == "" {
		t.Errorf("applied again %+v after %+v", again, made)
	}
	for _, bad := range []api.LayoutTerminal{file(""), file("../x"), {Kind: state.KindFiles, Dir: dir, Path: "x"}, {Path: "x"}} {
		c.wantCode(api.CodeInvalid, api.MethodLayoutApply,
			api.LayoutApply{NewSpace: true, Layout: api.Layout{Format: api.LayoutFormat, Root: stackOf(bad)}})
	}
	before := c.state()
	s.stop()

	s = startSaved(t, newFake(), save, time.Hour)
	c = s.drawsTabs(80, 24)
	if a, b := encode(before.Spaces), encode(c.state().Spaces); string(a) != string(b) {
		t.Errorf("restored %s, want %s", b, a)
	}
}
