package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// besideRig is a user interface at the space "here" with a terminal of its own. An agent works in the space "there".
type besideRig struct {
	*fixture
	own, agent *state.Tab
	pane       state.ID // of the agent
	mirrorTab  state.ID
}

func startBeside(t *testing.T, f *fixture) *besideRig {
	t.Helper()
	b := &besideRig{fixture: f, own: f.space("here").Tabs[0], agent: f.space("there").Tabs[0]}
	b.pane = f.agent(b.agent, "claude", api.AgentWorking)
	b.describe("/there")
	f.model.side.Agents = true
	f.model.selectTab(b.own.ID)
	f.settle()
	f.server.Requests()
	return b
}

func newBeside(t *testing.T) *besideRig {
	t.Helper()
	return startBeside(t, start(t, wide+40, 24, spacesNamed("here", "there")))
}

func (b *besideRig) describe(dir string) {
	b.server.Describe(api.Pane{ID: b.pane, Status: api.StatusRunning, Agent: "claude", AgentStatus: api.AgentWorking, Dir: dir})
	b.settle()
}

// openMirror shows the agent beside the terminal.
func (b *besideRig) openMirror() *besideRig {
	b.t.Helper()
	b.model.agentMenu(b.pane, 1, 1)
	b.choose("Open beside")
	b.settle()
	b.mirrorTab = b.client.Stack()
	if _, tab := b.client.Tab(); tab.Of != b.pane {
		b.t.Fatalf("shows %+v", tab)
	} else {
		b.mirrorTab = tab.ID
	}
	b.server.Requests()
	return b
}

// isMirror checks that the mirror is active, and with it the pane of the agent.
func (b *besideRig) isMirror() {
	b.t.Helper()
	b.settle()
	sp, tab := b.client.Tab()
	if sp.Name != "here" || tab.Of != b.pane || b.client.Focused() != b.pane {
		b.t.Errorf("at %+v of %s, pane %s", tab, sp.Name, b.client.Focused())
	}
}

func (b *besideRig) isAt(tab state.ID) {
	b.t.Helper()
	b.settle()
	if _, now := b.client.Tab(); now.ID != tab {
		b.t.Errorf("at %+v, want %s", now, tab)
	}
}

func TestOpenBesideInTheMenus(t *testing.T) {
	for name, menu := range map[string]func(b *besideRig){
		"agent": func(b *besideRig) { b.rightClick("agent:" + string(b.pane)) },
		"space": func(b *besideRig) {
			b.model.side.Agents = false
			b.model.relayout()
			b.rightClick("space:" + string(b.space("there").ID))
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBeside(t)
			stack := b.client.Stack()
			for i, active := range []state.ID{b.own.ID, b.own.ID} { // the second time it is open already
				menu(b)
				if i == 0 {
					b.wantTableIcons()
				}
				b.choose("Open beside")
				b.isMirror()
				stacks := b.stacks()
				if len(stacks) != 2 || stacks[0] != stack || b.client.Stack() != stacks[1] || b.client.ActiveTab(stack) != active {
					t.Fatalf("groups %v, active %s", stacks, b.client.Stack())
				}
				b.model.selectTab(b.own.ID)
				b.settle()
			}
			if n := len(b.space("here").Tabs); n != 2 {
				t.Errorf("%d tabs", n)
			}
		})
	}
}

func (f *fixture) offersBeside(open func(m *Model)) bool {
	f.t.Helper()
	open(f.model)
	defer f.model.closePopup()
	return slices.Contains(f.entries(), "Open beside")
}

func TestWhereNothingOpensBeside(t *testing.T) {
	b := newBeside(t)
	here, there := b.space("here").ID, b.space("there").ID
	mine := b.agent.Pane.ID
	b.agent = b.own
	own := b.fixture.agent(b.own, "codex", api.AgentIdle)
	for name, c := range map[string]struct {
		open func(m *Model)
		want bool
	}{
		"agent there": {func(m *Model) { m.agentMenu(mine, 1, 1) }, true},
		"space there": {func(m *Model) { m.spaceMenu(there, 1, 1) }, true},
		"agent here":  {func(m *Model) { m.agentMenu(own, 1, 1) }, false},
		"space here":  {func(m *Model) { m.spaceMenu(here, 1, 1) }, false},
	} {
		if got := b.offersBeside(c.open); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	old := startBeside(t, startSide(t, wide, 24, &Sidebar{Narrow: func() int { return 0 }}, spacesNamed("here", "there"), proto.CapTabMirrors))
	if old.offersBeside(func(m *Model) { m.agentMenu(old.pane, 1, 1) }) || old.offersBeside(func(m *Model) { m.spaceMenu(old.space("there").ID, 1, 1) }) {
		t.Error("offered with an older server")
	}
	old.grabAgent(old.zoneMiddle(old.client.Stack(), dropIn))
	if old.model.aim != nil {
		t.Error("tiles with an older server")
	}
}

func TestOpenBesideInTheNarrowView(t *testing.T) {
	b := startBeside(t, startNarrow(t, 52, 20, spacesNamed("here", "there")))
	b.openMirror()
	b.isMirror()
	if len(b.stacks()) != 1 || !strings.Contains(b.screen(), "here · ") || !strings.Contains(b.screen(), "there") {
		t.Errorf("groups %v\n%s", b.stacks(), b.screen())
	}
	b.on("switch")
	b.longPress("sw:tab:" + string(b.mirrorTab))
	b.choose("Go to agent")
	b.isAt(b.agent.ID)
}

// grabAgent holds the button on the agent in the sidebar and moves the pointer to the places in turn.
func (b *besideRig) grabAgent(to ...[2]int) {
	x, y := b.find("agent:" + string(b.pane))
	b.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 1, Y: y})
	for _, at := range to {
		b.dragTo(at[0], at[1])
	}
}

func (b *besideRig) dropAgentAt(at [2]int) {
	b.grabAgent(at)
	b.letGo(at[0], at[1])
	b.settle()
}

// at is where the mirror is: the group and its place there.
func (b *besideRig) at() string {
	b.t.Helper()
	b.isMirror()
	sp, tab := b.client.Tab()
	return fmt.Sprintf("%d of %v", slices.Index(sp.StackTabs(tab.Stack), tab), stackRects(sp, tab.Stack))
}

func stackRects(sp *state.Space, id state.ID) state.Rect {
	for _, st := range sp.Stacks() {
		if st.ID == id {
			return st.Rect
		}
	}
	return state.Rect{}
}

// TestDropAnAgentOnEveryPlace drops one that is not in the space yet and one that is, from the same start, which has two
// groups. The mirror is then in the first group of the space or beside it.
func TestDropAnAgentOnEveryPlace(t *testing.T) {
	for _, side := range allSides {
		for _, open := range []bool{false, true} {
			t.Run(fmt.Sprintf("side %d, open %v", side, open), func(t *testing.T) {
				b := newBeside(t)
				b.model.splitStack(b.client.Stack(), api.Right)
				b.settle()
				second := b.stacks()[1]
				if open { // in the second group, not in sight
					sp := b.space("here")
					b.client.OpenTab(api.TabOpen{Kind: state.KindMirror, Space: sp.ID, Of: b.pane, Stack: second}, func(api.TabOpened, error) {})
					b.settle()
				}
				b.model.selectTab(b.own.ID)
				b.settle()
				b.server.Requests()
				first := b.stacks()[0]
				b.dropAgentAt(b.zoneMiddle(first, side))
				got := b.at()
				sp, tab := b.client.Tab()
				n := 2
				if side != dropIn {
					n = 3
					next, ok := sp.Neighbor(tab.Stack, map[dropSide]state.Direction{dropLeft: state.Right, dropRight: state.Left,
						dropUp: state.Down, dropDown: state.Up}[side])
					if !ok || next != first {
						t.Errorf("beside %s, %s", next, got)
					}
				} else if tab.Stack != first || sp.StackTabs(first)[1] != tab {
					t.Errorf("at %s", got)
				}
				if len(b.stacks()) != n || len(sp.Tabs) != 3 {
					t.Errorf("%d groups, %d tabs", len(b.stacks()), len(sp.Tabs))
				}
				if b.model.aim != nil || b.model.tabDrop != nil {
					t.Error("still dragging")
				}
				if b.space("there").Tabs[0].Pane.ID != b.pane {
					t.Error("the agent has moved")
				}
			})
		}
	}
}

func TestDropAnAgentIntoARow(t *testing.T) {
	b := newBeside(t)
	x, y := b.find("tab:" + string(b.own.ID))
	b.grabAgent([2]int{x, y})
	if d := b.model.tabDrop; d == nil || d.index != 0 {
		t.Fatalf("mark %+v", d)
	}
	b.letGo(x, y)
	b.isMirror()
	if tabs := b.space("here").Tabs; len(tabs) != 2 || tabs[0].Of != b.pane {
		t.Errorf("tabs %+v", tabs)
	}
	// Open already, it moves to the end, and shows also where it stays.
	next := "new:" + string(b.client.Stack())
	for range 2 {
		b.model.selectTab(b.own.ID)
		b.settle()
		x, y = b.find(next)
		b.dropAgentAt([2]int{x - 1, y})
		b.isMirror()
		if tabs := b.space("here").Tabs; len(tabs) != 2 || tabs[1].Of != b.pane {
			t.Errorf("tabs %+v", tabs)
		}
	}
	b.model.selectTab(b.own.ID)
	b.settle()
	b.dropAgentAt(b.zoneMiddle(b.client.Stack(), dropIn))
	b.isMirror()
}

func TestDragsOfAnAgentThatDoNothing(t *testing.T) {
	for name, drag := range map[string]func(b *besideRig){
		"esc": func(b *besideRig) {
			at := b.zoneMiddle(b.client.Stack(), dropLeft)
			b.grabAgent(at)
			b.press("esc")
			b.letGo(at[0], at[1])
		},
		"outside": func(b *besideRig) {
			at := [2]int{b.model.width / 2, b.model.height - 1}
			b.grabAgent(b.zoneMiddle(b.client.Stack(), dropLeft), at)
			b.letGo(at[0], at[1])
		},
		"in the sidebar": func(b *besideRig) {
			x, y := b.find("agent:" + string(b.pane))
			b.grabAgent([2]int{x + 3, y + 1})
			b.letGo(x+3, y+1)
		},
	} {
		b := newBeside(t)
		drag(b)
		b.want()
		b.isAt(b.own.ID)
		if b.model.aim != nil || b.model.tabDrop != nil {
			t.Errorf("%s: still dragging", name)
		}
	}
	// One of the space itself has no tiles.
	b := newBeside(t)
	b.model.selectTab(b.agent.ID)
	b.settle()
	b.server.Requests()
	at := b.zoneMiddle(b.client.Stack(), dropLeft)
	b.grabAgent(at)
	if b.model.aim != nil {
		t.Error("tiles for an agent of the space")
	}
	b.letGo(at[0], at[1])
	b.want()
}

func TestAgentsOfAnotherMachineStayThere(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "devbox")
		f.settle()
		f.model.side.Agents = true
		f.server = f.servers["devbox"]
		v, _ := f.model.viewOf(f.id("devbox"))
		pane := v.c.Spaces()[0].Tabs[0].Pane.ID
		f.server.Describe(api.Pane{ID: pane, Status: api.StatusRunning, Agent: "claude", AgentStatus: api.AgentIdle})
		f.settle()
		x, y := f.find("agent:" + string(scopedID(v.ID, pane)))
		f.fixture.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 1, Y: y})
		f.dragTo(f.model.width/2, 8)
		if f.model.aim != nil {
			t.Error("tiles for an agent of another machine")
		}
		f.fixture.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: f.model.width / 2, Y: 8})
		f.settle()
		if f.model.machine.now.ID == v.ID {
			t.Error("went to the other machine")
		}
	})
}

// TestEveryWayToCloseAMirror ends nothing and asks nothing, though the agent works.
func TestEveryWayToCloseAMirror(t *testing.T) {
	for name, close := range map[string]func(b *besideRig){
		"sign":       func(b *besideRig) { b.on("close:" + string(b.mirrorTab)) },
		"menu":       func(b *besideRig) { b.model.tabMenu(b.mirrorTab, 1, 1); b.choose("Close") },
		"pane menu":  func(b *besideRig) { b.model.paneMenu(b.pane, 1, 1); b.choose("Close pane") },
		"close_tab":  func(b *besideRig) { b.model.do("close_tab") },
		"close_pane": func(b *besideRig) { b.model.do(actClosePane) },
		"list": func(b *besideRig) {
			b.actions("close the pane")
			b.press("enter")
		},
	} {
		for _, when := range []string{config.ConfirmRunning, config.ConfirmAlways, config.ConfirmNever} {
			t.Run(name+" "+when, func(t *testing.T) {
				b := newBeside(t)
				b.model.side.Tabs = func() config.Tabs {
					tabs := config.DefaultTabs()
					tabs.ConfirmClose = when
					return tabs
				}
				b.server.Answer(api.MethodCloseCheck, func(json.RawMessage) (any, string) {
					return api.CloseCheck{Programs: []string{"claude"}}, ""
				})
				b.openMirror()
				close(b)
				got := b.requests()
				if b.model.pop != nil || !slices.Contains(got, fmt.Sprintf(`tab.close {"id":%q}`, b.mirrorTab)) ||
					slices.ContainsFunc(got, func(r string) bool { return strings.HasPrefix(r, api.MethodPaneClose) }) {
					t.Errorf("asked %v, sent %v", b.model.pop, got)
				}
				b.isAt(b.own.ID)
				if len(b.stacks()) != 1 || b.space("there").Tabs[0].Pane.ID != b.pane {
					t.Error("not only the mirror has closed")
				}
			})
		}
	}
}

// TestNoActionEndsTheAgentOfAMirror runs each with the mirror active.
func TestNoActionEndsTheAgentOfAMirror(t *testing.T) {
	b := newBeside(t).openMirror()
	for _, a := range config.Actions {
		if a.Navigate || a.Name == actDetach {
			continue
		}
		b.model.pop, b.model.picker, b.model.rename = nil, nil, nil
		b.model.leaveMode()
		if b.space("here").ShowingPane(b.pane) == nil {
			b.openMirror()
		}
		b.model.selectTab(b.mirrorTab)
		b.isMirror()
		b.server.Requests()
		b.model.perform(config.Target{Action: a.Name, Index: 1})
		for _, r := range b.requests() {
			if strings.HasPrefix(r, api.MethodPaneClose) || strings.HasPrefix(r, "tab.close") && !strings.Contains(r, string(b.mirrorTab)) {
				t.Errorf("%s: %s", a.Name, r)
			}
		}
	}
}

// TestCloseAsksWhereSomethingEnds: the original with its agent, and the space with a mirror as its last tab.
func TestCloseAsksWhereSomethingEnds(t *testing.T) {
	b := newBeside(t)
	b.server.Answer(api.MethodCloseCheck, func(raw json.RawMessage) (any, string) {
		if strings.Contains(string(raw), string(b.pane)) {
			return api.CloseCheck{Programs: []string{"claude"}}, ""
		}
		return api.CloseCheck{}, ""
	})
	b.openMirror()
	b.model.goToPane(b.pane)
	b.isAt(b.agent.ID)
	b.model.do(actClosePane)
	b.settle()
	if d, ok := b.model.pop.(*dialog); !ok || d.title != "Close pane?" || !slices.Contains(d.lines, "Still running: claude") {
		t.Fatalf("question %+v", b.model.pop)
	}
	b.press("esc")

	b.server.Change(func(s *state.Session) { _ = s.CloseTab(b.own.ID) })
	b.model.selectTab(b.mirrorTab)
	b.isMirror()
	b.model.do(actClosePane)
	b.settle()
	if d, ok := b.model.pop.(*dialog); !ok || d.title != "Close tab?" || !strings.Contains(d.lines[0], "so the space closes") || len(d.lines) != 1 {
		t.Fatalf("question %+v", b.model.pop)
	}
	b.press("enter")
	b.settle()
	if names := b.names(); !slices.Equal(names, []string{"there"}) {
		t.Errorf("spaces %v", names)
	}
}

// TestClosedMirrorLeavesTheAgentAlone when what the user picks from the list was meant for the mirror.
func TestClosedMirrorLeavesTheAgentAlone(t *testing.T) {
	b := newBeside(t).openMirror()
	b.actions("close the pane")
	b.server.Change(func(s *state.Session) { _ = s.CloseTab(b.mirrorTab) })
	b.settle()
	b.server.Requests()
	b.press("enter")
	b.want()
	b.isAt(b.own.ID)
}

func TestMirrorGoesWithTheAgent(t *testing.T) {
	b := newBeside(t).openMirror()
	b.server.Change(func(s *state.Session) { _ = s.CloseTab(b.agent.ID) })
	b.isAt(b.own.ID)
	if len(b.stacks()) != 1 || b.model.pop != nil {
		t.Errorf("groups %v, asked %v", b.stacks(), b.model.pop)
	}
}

func TestAgentShowsOnceInTheLists(t *testing.T) {
	b := newBeside(t).openMirror()
	count := 0
	for _, e := range b.model.agentEntries() {
		if e.info.Agent == "claude" {
			count++
		}
	}
	if count != 1 || b.model.agentEntries()[0].space.Name != "there" {
		t.Errorf("%d agents", count)
	}
	for _, e := range b.model.spaceEntries() {
		if e.space.Name == "here" && e.status != "" {
			t.Errorf("the space with the mirror is %s", e.status)
		}
	}
	rows := b.model.gotoRows([]string{"claude"}, 0, 100)
	if len(rows) != 2 || rows[1].id != gotoPane+string(b.pane) {
		t.Errorf("found %+v", rows)
	}
	if got := b.model.numbered("focus_agent"); !slices.Equal(got, []string{"claude in there"}) {
		t.Errorf("agents by number %v", got)
	}
	b.model.showGoTo()
	if list := b.model.pop.(*searchList); list.chosen != gotoPane+string(b.pane) {
		t.Errorf("marked %q", list.chosen)
	}
	b.model.closePopup()

	// Whatever goes to the agent goes to its space, also from the mirror.
	for name, to := range map[string]func(){
		"click": func() { b.on("agent:" + string(b.pane)) },
		"menu":  func() { b.model.tabMenu(b.mirrorTab, 1, 1); b.choose("Go to agent") },
		"key":   func() { b.model.do("next_agent") },
		"by number": func() {
			b.model.client.Ordered(func() { b.model.switchAgent(1) })
		},
	} {
		b.model.selectTab(b.mirrorTab)
		b.isMirror()
		to()
		b.settle()
		if _, tab := b.client.Tab(); tab.ID != b.agent.ID {
			t.Errorf("%s: at %+v", name, tab)
		}
	}
}

func TestMenusOfAMirror(t *testing.T) {
	b := newBeside(t).openMirror()
	b.model.tabMenu(b.mirrorTab, 1, 1)
	b.wantEntries("New tab", "Go to agent", "Copy path", "Close")
	b.wantTableIcons()
	b.choose("Copy path")
	b.want(fmt.Sprintf(`path.of {"pane":%q}`, b.pane))
	b.model.paneMenu(b.pane, 1, 1)
	b.wantTableIcons()
	if slices.Contains(b.entries(), "Move to…") {
		t.Error("offers to move the agent")
	}
	b.choose("Split down")
	b.settle()
	if sp, _ := b.client.Tab(); sp.Name != "here" || len(b.stacks()) != 3 {
		t.Errorf("split in %s, groups %v", sp.Name, b.stacks())
	}
	b.model.startRename(b.mirrorTab)
	if b.model.rename != nil {
		t.Error("renames a mirror")
	}
}

// TestUseAMirror types, pastes and points at both places. The screen has the size of one of them.
func TestUseAMirror(t *testing.T) {
	b := newBeside(t).openMirror()
	ownPane := b.own.Pane.ID
	b.server.Show(ownPane, clienttest.Screen(30, 10, "own"))
	for name, size := range map[string][2]int{"larger": {150, 40}, "smaller": {20, 6}} {
		s := clienttest.Screen(size[0], size[1], "first line", "second line")
		s.Mouse, s.Cursor = proto.MouseMotion, proto.Cursor{X: 3, Y: 1, Visible: true}
		b.server.Show(b.pane, s)
		b.settle()
		b.model.selectTab(b.own.ID)
		b.isAt(b.own.ID)
		b.server.Requests()

		x, y := b.find("pane:" + string(b.pane))
		b.tap(x+4, y+1)
		b.isMirror()
		var got []string
		for _, r := range b.requests() {
			if !strings.HasPrefix(r, api.MethodPaneMouse) {
				got = append(got, r)
			} else if !strings.Contains(r, fmt.Sprintf(`"pane":%q,`, b.pane)) || !strings.Contains(r, `"col":4,"row":1`) {
				t.Errorf("%s: mouse at %s", name, r)
			}
		}
		if want := fmt.Sprintf(`tab.select {"id":%q}`, b.mirrorTab); len(got) != 1 || got[0] != want {
			t.Errorf("%s: sent %v, want %s", name, got, want)
		}
		b.model.dirty = true
		if got := b.cursorText(b.model.View()); !strings.HasPrefix(got, fmt.Sprintf("%d,%d ", x+3, y+1)) {
			t.Errorf("%s: cursor %s, want it at %d,%d", name, got, x+3, y+1)
		}
	}
	b.typeText("y")
	b.send(tea.PasteMsg{Content: "more"})
	b.want(typed(b.pane, "y"), fmt.Sprintf(`pane.paste {"pane":%q,"text":"more"}`, b.pane))
	b.model.selectTab(b.own.ID)
	b.isAt(b.own.ID)
	b.server.Requests()
	b.typeText("n")
	b.want(typed(ownPane, "n"))
}

// TestSelectInAMirrorOfAnotherSize marks no cell that does not show.
func TestSelectInAMirrorOfAnotherSize(t *testing.T) {
	b := newBeside(t).openMirror()
	b.server.Show(b.pane, clienttest.Screen(150, 40, "first line", "second line"))
	b.settle()
	b.server.Requests()
	x, y := b.find("pane:" + string(b.pane))
	b.drag(x+2, y+1, [2]int{b.model.width - 1, y + 2})
	b.letGo(b.model.width-1, y+2)
	var last string
	for _, r := range b.requests() {
		if strings.HasPrefix(r, api.MethodPaneSelectExtend) {
			last = r
		}
	}
	want := fmt.Sprintf(`"pane":%q,"col":%d,"row":2`, b.pane, b.model.width-1-x)
	if !strings.Contains(last, want) {
		t.Errorf("extended %s, want %s", last, want)
	}
}

func TestPromptOfAMirror(t *testing.T) {
	b := newBeside(t).openMirror()
	b.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) { return api.PromptOpened{Text: "a text"}, "" })
	b.model.selectTab(b.own.ID)
	b.settle()
	b.model.openPrompt(b.pane, nil)
	b.isMirror()
	if p := b.placed(); p.w.pane != b.pane || p.room.X <= b.model.layout().panes.X {
		t.Errorf("placed %+v", p)
	}
	b.model.closePane()
	b.settle()
	if len(b.model.prompts) != 1 {
		t.Error("closing the mirror has closed the prompt")
	}
}

func TestMirrorOnTheScreen(t *testing.T) {
	b := newBeside(t)
	b.show(b.own.Pane.ID, cursorAt(2, 1), "own terminal", "$")
	b.openMirror()
	b.show(b.pane, cursorAt(2, 1), "the agent of there", ">")
	b.snapshot("mirror_beside")
	b.model.selectTab(b.own.ID)
	b.server.Show(b.pane, clienttest.Screen(20, 6, "the size of another", "place"))
	b.settle()
	b.snapshot("mirror_smaller")
	b.server.Show(b.pane, clienttest.Screen(100, 40, strings.Repeat("0123456789", 10), "wide"))
	b.settle()
	b.grabAgent(b.zoneMiddle(b.stacks()[0], dropDown))
	b.snapshot("mirror_drag")
}

// origins are the names of the spaces and worktrees with the line of a mirror in the list.
func (f *fixture) origins() (out []string) {
	f.t.Helper()
	f.settle()
	entries := f.model.spaceRows()
	marked := f.model.mirrorOrigins(entries)
	for _, e := range entries {
		switch {
		case !marked[e.key()]:
		case e.group != nil:
			out = append(out, e.group.Name)
		default:
			out = append(out, e.space.Name)
		}
	}
	return out
}

func TestListMarksWhereAMirrorComesFrom(t *testing.T) {
	b := newBeside(t)
	b.model.side.Agents = false
	if got := b.origins(); got != nil {
		t.Errorf("without a mirror: %q", got)
	}
	b.openMirror()
	b.snapshot("mirror_origin")
	b.model.selectTab(b.own.ID)
	if got := b.origins(); !slices.Equal(got, []string{"there"}) {
		t.Errorf("beside the active tab: %q", got)
	}
	b.model.selectTab(b.agent.ID)
	if got := b.origins(); got != nil {
		t.Errorf("in the space of the agent: %q", got)
	}
	b.model.selectTab(b.mirrorTab)
	b.settle()
	b.model.do("close_tab")
	if got := b.origins(); got != nil {
		t.Errorf("closed: %q", got)
	}
}

func TestListMarksTheWorktreeOfAMirror(t *testing.T) {
	f := start(t, wide+40, 24, grouped)
	app, docs := f.space("app"), f.space("docs")
	i := slices.IndexFunc(app.Tabs, func(t *state.Tab) bool { return t.Group != "" })
	pane := f.agent(app.Tabs[i], "claude", api.AgentWorking)
	f.model.selectTab(docs.Tabs[0].ID)
	f.settle()
	besideEntry(pane).run(f.model)
	if got := f.origins(); !slices.Equal(got, []string{"login"}) {
		t.Errorf("marked %q", got)
	}
	f.model.sideClick(target{kind: onGroups, id: app.ID})
	if got := f.origins(); !slices.Equal(got, []string{"app"}) {
		t.Errorf("collapsed: marked %q", got)
	}
}

func TestTitleOfAMirror(t *testing.T) {
	b := newBeside(t).openMirror()
	b.server.Change(func(s *state.Session) { _ = s.RenamePane(b.pane, "worker") })
	b.settle()
	for placeholder, want := range map[string]string{config.TitleWorkspace: "here", config.TitleTab: "there", config.TitlePane: "worker"} {
		if got := b.model.titleValue(placeholder); got != want {
			t.Errorf("%s: %q, want %q", placeholder, got, want)
		}
	}
	if got := b.model.paneTitle(b.space("here").Tabs[1]); got != "worker" {
		t.Errorf("frame %q", got)
	}
}
