package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// spacesNamed makes spaces with one tab each.
func spacesNamed(names ...string) func(*state.Session) {
	return func(s *state.Session) {
		for _, n := range names {
			s.NewSpace(n, "")
		}
	}
}

// grouped makes the space "app" with a tab of its own and the worktrees
// "login", with two tabs, and "search", and after it the space "docs".
func grouped(s *state.Session) {
	sp, _ := s.FindSpace(s.NewSpace("app", ""))
	login, _ := s.AddGroup(sp.ID, "login", "/w/login", "worktree/login")
	search, _ := s.AddGroup(sp.ID, "search", "/w/search", "worktree/search")
	_, _ = s.NewTab(sp.ID, "", login)
	_, _ = s.NewTab(sp.ID, "", login)
	_, _ = s.NewTab(sp.ID, "", search)
	s.NewSpace("docs", "")
}

func (f *fixture) space(name string) *state.Space {
	f.t.Helper()
	for _, sp := range f.client.Spaces() {
		if sp.Name == name {
			return sp
		}
	}
	f.t.Fatalf("no space %q", name)
	return nil
}

func (f *fixture) names() []string {
	var out []string
	for _, sp := range f.client.Spaces() {
		out = append(out, sp.Name)
	}
	return out
}

// agent puts an agent into the first pane of a tab.
func (f *fixture) agent(tab *state.Tab, name, status string) state.ID {
	f.t.Helper()
	id := tab.Pane.ID
	f.server.SetAgents(tab.ID, status)
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: name, AgentStatus: status, Program: name})
	f.settle()
	return id
}

func (f *fixture) has(id string) bool {
	return slices.ContainsFunc(f.model.router.surfaces, func(s Surface) bool { return s.ID == id })
}

func (f *fixture) mustHave(want bool, ids ...string) {
	f.t.Helper()
	for _, id := range ids {
		if f.has(id) != want {
			f.t.Errorf("%s shows: %t", id, !want)
		}
	}
}

// drag moves the left button from one place to others and lets go at the last.
func (f *fixture) drag(x, y int, to ...[2]int) {
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	for _, at := range to {
		f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: at[0], Y: at[1]})
	}
	last := to[len(to)-1]
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: last[0], Y: last[1]})
}

// stack shows both lists of the sidebar, one above the other.
func (f *fixture) stack() {
	f.model.side.Settings = func() config.SidebarSettings {
		set := config.DefaultSidebar()
		set.Content = config.SidebarStacked
		return set
	}
	f.send(wakeMsg{})
}

func TestSidebarScreens(t *testing.T) {
	f := start(t, 80, 24, spacesNamed("api", "web", "notes"))
	f.snapshot("side_no_agents")

	f.server.SetGit(f.space("api").ID, api.Git{Branch: "main", Ahead: 2, Behind: 1})
	f.server.SetGit(f.space("web").ID, api.Git{Branch: "feature/a-rather-long-branch-name", Behind: 12})
	f.server.SetAgents(f.space("api").ID, api.AgentWorking)
	f.server.SetAgents(f.space("web").ID, api.AgentBlocked)
	f.agent(f.space("api").Tabs[0], "claude", api.AgentWorking)
	f.agent(f.space("web").Tabs[0], "codex", api.AgentBlocked)
	f.snapshot("side_spaces")
	f.on("agentstab")
	f.snapshot("side_agents")
	f.stack()
	f.snapshot("side_stacked")
	f.model.side.Settings = nil
	f.send(wakeMsg{})

	f.send(tea.WindowSizeMsg{Width: 80, Height: 5})
	f.snapshot("side_low")
	for range 2 {
		for height := range 10 {
			f.send(tea.WindowSizeMsg{Width: 80, Height: height})
			f.model.View()
		}
		f.model.toggleSide()
	}
}

// "Menu" and "New space" stay at the top, whatever shows below them.
func TestSidebarButtonsStayAtTheTop(t *testing.T) {
	f := start(t, 100, 24, spacesNamed("api", "web"))
	f.agent(f.space("api").Tabs[0], "claude", api.AgentWorking)
	click := func(id string, opened func() bool) {
		t.Helper()
		if _, y := f.find(id); y != 0 {
			t.Errorf("%s is at row %d", id, y)
		}
		f.on(id)
		if !opened() {
			t.Errorf("%s opens nothing", id)
		}
		f.press("esc")
	}
	menu := func() bool { return len(f.entries()) > 0 }
	picker := func() bool { return f.model.picker != nil }
	both := func() {
		t.Helper()
		x, _ := f.find("menu")
		if next, _ := f.find("newspace"); next <= x {
			t.Error("the menu is not first")
		}
		click("menu", menu)
		click("newspace", picker)
	}
	both()
	f.on("agentstab")
	both()
	f.on("sidetoggle")
	f.mustHave(false, "newspace")
	click("menu", menu)
	f.on("sidetoggle")
	f.stack()
	both()
}

func TestSidebarWithLongAndWideNames(t *testing.T) {
	f := start(t, 70, 20, func(s *state.Session) {
		sp, _ := s.FindSpace(s.NewSpace("漢字漢字漢字漢字漢字漢字漢字", ""))
		g, _ := s.AddGroup(sp.ID, "ブランチの名前はとても長い", "", "")
		_, _ = s.NewTab(sp.ID, "👩\u200d💻 テスト用のタブの名前", g)
		s.NewSpace("\x1b[2Jevil\u202e name that is far too long for the sidebar", "")
		s.NewSpace("e\u0301 👍🏽 🇩🇪🇪🇺 ok", "")
	})
	wideSpace, evil := f.client.Spaces()[0], f.client.Spaces()[1]
	f.server.SetGit(wideSpace.ID, api.Git{Branch: "機能/とても長いブランチ名", Ahead: 1234, Behind: 5678})
	f.server.SetGit(evil.ID, api.Git{Branch: "\x1b]0;x\x07main"})
	f.agent(wideSpace.Tabs[1], "claude", api.AgentDone)
	f.agent(evil.Tabs[0], "\x1b[31magent", "odd")
	f.snapshot("side_wide_names")
	if v := f.model.View().Content; strings.Contains(v, "\x1b[2J") || strings.Contains(v, "\u202e") || strings.Contains(v, "\x1b]0") {
		t.Error("a name reached the terminal as it is")
	}

	f.model.side.Width = sideLeast
	f.send(wakeMsg{})
	f.snapshot("side_wide_names_narrow")
	f.model.method = 1 // graphemes
	f.send(wakeMsg{})
	f.snapshot("side_wide_names_grapheme")
}

// Many entries: both lists scroll, and the current one shows.
func TestSidebarScrolls(t *testing.T) {
	var names []string
	for i := range 30 {
		names = append(names, fmt.Sprintf("space-%02d", i))
	}
	f := start(t, 80, 21, spacesNamed(names...))
	for _, sp := range f.client.Spaces() {
		f.agent(sp.Tabs[0], "claude", api.AgentIdle)
	}
	at := func(i int) string { return "space:" + string(f.client.Spaces()[i].ID) }
	pane := func(i int) string { return "agent:" + string(f.client.Spaces()[i].Tabs[0].Pane.ID) }
	f.stack()
	f.snapshot("side_many")
	f.mustHave(true, at(0), pane(0), "spacebar", "agentbar")

	x, y := f.find(at(0))
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: x, Y: y}, tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: x, Y: y})
	f.mustHave(false, at(0), at(1))
	f.mustHave(true, at(2*wheelRows), pane(0))
	f.send(wakeMsg{}) // news do not scroll it back
	f.mustHave(false, at(0))
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: x, Y: y})
	f.mustHave(true, at(wheelRows))
	x, y = f.find(pane(0))
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: x, Y: y})
	f.mustHave(false, pane(0))
	f.want()

	// Another client's work, a key or a click on an agent brings it into view.
	f.client.Act(api.MethodSpaceSelect, api.Target{ID: f.client.Spaces()[20].ID})
	f.settle()
	f.mustHave(true, at(20), pane(20))
	f.snapshot("side_many_scrolled")

	// The scrollbars.
	x, y = f.find("spacebar")
	f.tap(x, y)
	f.mustHave(true, at(0))
	f.drag(x, y, [2]int{x, y + 3}, [2]int{x, y + 19})
	f.mustHave(true, at(29))
	x, y = f.find("agentbar")
	f.drag(x, y+1, [2]int{x, y + 2}, [2]int{x, 19})
	f.mustHave(true, pane(29))
	f.drag(x, y+4, [2]int{x, y + 3}, [2]int{x, 0})
	f.mustHave(true, pane(0))
}

func TestClickSpaceAndAgent(t *testing.T) {
	f := start(t, 100, 24, spacesNamed("one", "two"))
	two := f.space("two")
	f.on("space:" + string(two.ID))
	f.want(fmt.Sprintf(`space.select {"id":%q}`, two.ID))
	if f.model.space().ID != two.ID {
		t.Error("another space is open")
	}
	f.on("space:" + string(two.ID))
	f.want()

	pane := f.agent(f.space("one").Tabs[0], "claude", api.AgentBlocked)
	f.on("agentstab")
	f.on("agent:" + string(pane))
	f.want(fmt.Sprintf(`pane.focus {"id":%q}`, pane))
	if f.model.space().Name != "one" {
		t.Error("the space of the agent is not open")
	}
	f.on("spacestab")
	x, y := f.find("space:" + string(two.ID))
	f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseRight, X: x, Y: y})
	f.want()
}

// Only a pane with a known agent is one, as in herdr.
func TestOtherProgramsAreNoAgents(t *testing.T) {
	f := start(t, 100, 24, onePane)
	id := f.client.Focused()
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Program: "vim"})
	f.settle()
	f.mustHave(false, "agent:"+string(id))
}

func TestSortAgents(t *testing.T) {
	f := start(t, 100, 40, spacesNamed("a", "b", "c", "d", "e"))
	var ids []state.ID
	for i, status := range []string{api.AgentIdle, api.AgentDone, api.AgentWorking, api.AgentBlocked, api.AgentIdle} {
		ids = append(ids, f.agent(f.client.Spaces()[i].Tabs[0], "claude", status))
	}
	order := func(want ...int) {
		t.Helper()
		var got []int
		for _, e := range f.model.agentEntries() {
			got = append(got, slices.Index(ids, e.info.ID))
		}
		if !slices.Equal(got, want) {
			t.Errorf("order %v, want %v", got, want)
		}
	}
	order(0, 1, 2, 3, 4)
	f.on("agentstab")
	f.on("sort")
	order(3, 1, 2, 4, 0) // the last idle one is newer
	f.agent(f.client.Spaces()[0].Tabs[0], "claude", api.AgentBlocked)
	order(0, 3, 1, 2, 4)
	f.on("sort")
	order(0, 1, 2, 3, 4)
}

func TestDragSpaces(t *testing.T) {
	f := start(t, 100, 30, spacesNamed("a", "b", "c", "d"))
	row := func(name string) (int, int) { return f.find("space:" + string(f.space(name).ID)) }
	move := func(name string, index int) string {
		return fmt.Sprintf(`space.move {"id":%q,"index":%d}`, f.space(name).ID, index)
	}
	x, y := row("a")
	_, end := row("d")
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y + 1})
	f.snapshot("side_drag")
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y + 1})
	f.want(move("a", 1))
	f.drag(x, y, [2]int{x + 1, y + 1}, [2]int{x + 1, end + 1})
	f.want(move("b", 3))
	if got := f.names(); !slices.Equal(got, []string{"a", "c", "d", "b"}) {
		t.Errorf("order %v", got)
	}
	x, y = row("b")
	_, first := row("a")
	f.drag(x, y, [2]int{x, y - 1}, [2]int{x, first - 1})
	f.want(move("b", 0))

	f.drag(x, y, [2]int{x, y - 1}, [2]int{x, y}) // back where it was
	f.want()
	f.drag(x, y, [2]int{x, y - 1}, [2]int{60, 28}) // away
	f.want()
	if f.model.side.dragged != "" || f.model.side.slot != nil {
		t.Error("the drag goes on")
	}

	x, y = row("d")
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y - 1})
	id := f.space("d").ID
	f.server.Change(func(s *state.Session) { _ = s.CloseSpace(id) })
	f.settle()
	if f.model.side.dragged != "" || f.model.side.slot != nil {
		t.Error("the drag of a closed space goes on")
	}
}

func TestWorktreeGroups(t *testing.T) {
	f := start(t, 100, 30, grouped)
	app := f.space("app")
	login, search := app.Groups[0].ID, app.Groups[1].ID
	f.agent(app.Tabs[1], "claude", api.AgentWorking)
	f.agent(app.Tabs[3], "codex", api.AgentBlocked)
	f.server.SetAgents(app.ID, api.AgentBlocked)
	f.agent(app.Tabs[0], "claude", api.AgentIdle)
	f.snapshot("side_groups")
	f.server.Requests()

	sel := func(tab int) string { return fmt.Sprintf(`tab.select {"id":%q}`, app.Tabs[tab].ID) }
	f.on("space:" + string(login))
	f.want(sel(1))
	f.client.Act(api.MethodTabSelect, api.Target{ID: app.Tabs[2].ID})
	f.settle()
	f.on("space:" + string(app.ID))
	f.want(sel(2), sel(0)) // the first is that of the test
	f.on("space:" + string(login))
	f.want(sel(2)) // where the user was

	// Folded, the group the user is in stays, and the space has the most urgent
	// status.
	f.on("groups:" + string(app.ID))
	f.want()
	f.mustHave(true, "space:"+string(login))
	f.mustHave(false, "space:"+string(search))
	f.snapshot("side_groups_folded")
	if got := f.model.spaceEntries()[0].status; got != api.AgentBlocked {
		t.Errorf("status %q", got)
	}
	f.on("space:" + string(app.ID))
	f.want(sel(0))
	f.mustHave(false, "space:"+string(login), "space:"+string(search))

	// A group moves only with its space, which does not land inside another one.
	f.on("groups:" + string(app.ID))
	gx, gy := f.find("space:" + string(login))
	f.drag(gx, gy, [2]int{gx, gy + 1}, [2]int{gx, gy + 4})
	f.want()
	x, y := f.find("space:" + string(f.space("docs").ID))
	f.drag(x, y, [2]int{x, y - 1}, [2]int{x, gy - 1})
	f.want(fmt.Sprintf(`space.move {"id":%q,"index":0}`, f.space("docs").ID))
}

func TestSidebarWidth(t *testing.T) {
	f := start(t, 100, 21, onePane)
	x, y := f.find("edge")
	if x != sideDefault-1 {
		t.Fatalf("the edge is at %d", x)
	}
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y + 3}, tea.MouseMotionMsg{Button: tea.MouseLeft, X: 29, Y: y + 3})
	f.want(resize(70, 19))
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: 80, Y: 0}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 80, Y: 0})
	f.want(resize(100-sideMost, 19))
	x, _ = f.find("edge")
	f.drag(x, 5, [2]int{x - 1, 5}, [2]int{2, 5})
	if got := f.requests(); got[len(got)-1] != resize(100-sideLeast, 19) {
		t.Errorf("got %v", got)
	}
	x, _ = f.find("edge")
	f.tap(x, 5)
	f.clock.advance(DoubleClickWindow)
	f.tap(x, 5)
	f.want(resize(100-sideDefault, 19))
}

func TestSidebarSplit(t *testing.T) {
	f := start(t, 100, 21, onePane)
	f.stack()
	split := func(want int) {
		t.Helper()
		if _, y := f.find("split"); y != want {
			t.Errorf("the line is at row %d, want %d", y, want)
		}
	}
	split(10)
	f.drag(3, 10, [2]int{3, 11}, [2]int{3, 14})
	split(14)
	f.drag(3, 14, [2]int{3, 13}, [2]int{3, 0})
	split(3) // the list keeps its head and button
	f.drag(3, 3, [2]int{3, 5}, [2]int{3, 25})
	split(14) // the agents keep their heads and buttons
	f.tap(3, 14)
	f.tap(3, 14)
	split(10)
	f.want()
}

func TestHideSidebar(t *testing.T) {
	f := start(t, 100, 21, grouped)
	f.agent(f.space("app").Tabs[1], "claude", api.AgentWorking)
	f.on("sidetoggle")
	f.want(resize(100-sideStrip, 19))
	f.snapshot("side_hidden")
	docs := f.space("docs")
	f.on("space:" + string(docs.ID))
	f.want(fmt.Sprintf(`space.select {"id":%q}`, docs.ID))
	f.on("sidetoggle")
	f.want(resize(100-sideDefault, 19))

	f.send(keys("ctrl+b", "b")...)
	f.want(resize(100-sideStrip, 19))
	f.send(keys("ctrl+b", "f")...)
	f.want(resize(100, 20))
	f.mustHave(false, "sidetoggle")
	f.send(keys("ctrl+b", "b")...) // nothing to hide
	f.want()
	f.send(keys("ctrl+b", "f", "ctrl+b", "b")...)
	f.want(resize(100-sideStrip, 19), resize(100-sideDefault, 19))
}

// The panes get their size once, not again after the first picture.
func TestNoSidebarInNarrowTerminals(t *testing.T) {
	for _, width := range []int{1, 64, 65, 200} {
		for _, side := range []*Sidebar{{}, {Width: 30}, {Hidden: true}} {
			server, conn := clienttest.Start(t, onePane)
			room := PaneRoom(width, 20, side)
			c, err := client.Attach(conn, room, "")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(c.Close)
			f := &fixture{t: t, server: server, client: c, model: NewModel(c, room, side, nil)}
			f.send(tea.WindowSizeMsg{Width: width, Height: 20})
			f.want("git.clones")
			f.mustHave(width > narrowWidth, "sidetoggle")
		}
	}
}

func TestSpaceShowsItsLastTab(t *testing.T) {
	f, _, _ := withAreas(t, wide, 12)
	f.server.Change(func(s *state.Session) { s.NewSpace("two", "") })
	f.settle()
	f.on("area:files")
	f.on("space:" + string(f.space("two").ID))
	f.settle()
	if f.shownKind() != state.KindTerminal {
		t.Error("the files of the other space have the keyboard")
	}
	f.opensTab(state.KindFiles)
	f.on("space:" + string(f.space("one").ID))
	f.settle()
	if f.shownKind() != state.KindTerminal {
		t.Error("the space shows the tab of the other one")
	}
	f.on("space:" + string(f.space("two").ID))
	f.settle()
	if f.shownKind() != state.KindFiles {
		t.Error("the space came back with another tab")
	}
	f.on("area:files") // which has been open all the time, and now ends
	f.on("space:" + string(f.space("one").ID))
	f.on("area:files")
	pane := f.agent(f.space("one").Tabs[0], "claude", api.AgentIdle)
	f.on("agentstab")
	f.on("agent:" + string(pane))
	f.settle()
	if f.client.Focused() != pane {
		t.Error("the area hides the agent")
	}
}

func TestSidebarIsRemembered(t *testing.T) {
	file := filepath.Join(t.TempDir(), "client.json")
	side, err := LoadSidebar(file)
	if err != nil || !reflect.DeepEqual(side, &Sidebar{file: file}) {
		t.Fatalf("a missing file: %+v, %v", side, err)
	}
	f := start(t, 100, 21, grouped)
	f.model.side.Sidebar = side
	f.stack()
	f.drag(sideDefault-1, 5, [2]int{27, 5}, [2]int{29, 5})
	f.drag(3, 10, [2]int{3, 11}, [2]int{3, 14})
	f.on("sort")
	f.on("groups:" + string(f.space("app").ID))
	f.model.side.Settings = nil
	f.send(wakeMsg{})
	f.on("agentstab")
	f.on("sidetoggle")
	got, err := LoadSidebar(file)
	folded := true
	want := &Sidebar{file: file, Width: 30, Split: 0.7, Hidden: true, Folded: &folded, Urgent: true, Agents: true, Collapsed: []state.ID{f.space("app").ID}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestUnusableSidebarFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "client.json")
	for name, content := range map[string]string{
		"broken": "{", "other content": `{"format":1,"data":{"width":30,"split":"x"}}`, "newer": `{"format":99,"data":{"width":30}}`,
	} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		side, err := LoadSidebar(file)
		if err == nil || side.width() != sideDefault || side.split() != splitDefault {
			t.Errorf("%s: %+v, %v", name, side, err)
		}
		side.save()
		if after, _ := os.ReadFile(file); name == "newer" && string(after) != content {
			t.Errorf("a file of a newer version was overwritten: %s", after)
		}
	}
	for _, odd := range []Sidebar{{Width: -5, Split: -1}, {Width: 9999, Split: 7}} {
		if w, s := odd.width(), odd.split(); w < sideLeast || w > sideMost || s < splitLeast || s > splitMost {
			t.Errorf("%+v: width %d, split %g", odd, w, s)
		}
	}
}

func TestSideList(t *testing.T) {
	// herdr's cases (src/client/shell/scroll.rs), without gaps.
	l := newSideList(Rect{Height: 5}, []int{1, 3, 2}, 0)
	if l.last() != 1 || l.end() != 2 {
		t.Errorf("last %d, end %d", l.last(), l.end())
	}
	l = newSideList(Rect{Height: 5}, []int{1, 3, 2}, 99)
	if l.first != 1 || l.end() != 3 {
		t.Errorf("first %d, end %d", l.first, l.end())
	}
	for _, l := range []sideList{
		newSideList(Rect{}, []int{1, 2}, 1), newSideList(Rect{Height: 1}, []int{2, 2, 2}, 9), newSideList(Rect{Height: 3}, nil, 4),
	} {
		for i := range l.heights {
			l.reveal(i)
			l.bar()
		}
		if n := len(l.heights); l.first < 0 || l.first > max(n-1, 0) || l.end() > n {
			t.Errorf("%+v", l)
		}
	}
}
