package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// places makes the space "one" with the panes of the tabs "1" and "logs", and
// the space "two" with a worktree.
func places(s *state.Session) {
	panes(s)
	_, _ = s.NewTab(s.Spaces[0].ID, "logs", "")
	two, _ := s.FindSpace(s.NewSpace("two", ""))
	two.Groups = []*state.Group{{ID: "g1", Name: "fix-rounding", Branch: "fix/rounding", Path: "/work/trees/rounding"}}
	two.Tabs[0].Group = "g1"
}

// going is the window over places, with a waiting agent in the second pane and
// a working one in the third.
func going(t *testing.T, width, height int) (*fixture, []state.ID) {
	t.Helper()
	f := startNarrow(t, width, height, places)
	var ids []state.ID
	for _, sp := range f.client.Spaces() {
		for _, tab := range sp.Tabs {
			ids = append(ids, tab.PaneIDs()...)
		}
	}
	dirs := []string{"/work/api", "/work/api/server", "/work/web", "/var/log", "/work/trees/rounding"}
	for i, id := range ids {
		p := api.Pane{ID: id, Status: api.StatusRunning, Dir: dirs[i]}
		switch i {
		case 1:
			p.Agent, p.AgentStatus = "claude", api.AgentBlocked
		case 2:
			p.Agent, p.AgentStatus = "codex", api.AgentWorking
		}
		f.server.Describe(p)
		if p.Agent != "" {
			f.server.SetAgents(id, p.AgentStatus)
		}
	}
	f.settle()
	f.requests()
	f.press("ctrl+b", "g")
	return f, ids
}

func (f *fixture) goList() *searchList {
	f.t.Helper()
	list, ok := f.model.pop.(*searchList)
	if !ok {
		f.t.Fatalf("no list is open: %T", f.model.pop)
	}
	return list
}

// found are the panes and spaces the list offers.
func (f *fixture) found() (out []string) {
	f.t.Helper()
	for _, r := range f.goList().layout(f.model).rows {
		if r.id != "" {
			out = append(out, r.id)
		}
	}
	return out
}

func rowsOf(ids []state.ID, i ...int) (out []string) {
	for _, n := range i {
		out = append(out, gotoPane+string(ids[n]))
	}
	return out
}

func (f *fixture) wantPanes(ids []state.ID, i ...int) {
	f.t.Helper()
	var got []string
	for _, id := range f.found() {
		if strings.HasPrefix(id, gotoPane) {
			got = append(got, id)
		}
	}
	if want := rowsOf(ids, i...); strings.Join(got, " ") != strings.Join(want, " ") {
		f.t.Errorf("panes %q, want %q", got, want)
	}
}

// The cases follow herdr (src/client/shell/tests/copy.rs), see
// THIRD_PARTY_NOTICES.md.
func TestGoToSearch(t *testing.T) {
	f, ids := going(t, wide, 24)
	for query, want := range map[string][]int{
		"":              {0, 1, 2, 3, 4},
		"ONE":           {0, 1, 2, 3},
		"logs":          {3},
		"server":        {1},
		"claude":        {1},
		"one work web":  {2},
		"web one":       {2},
		"  SER   clau ": {1},
		"fix/rounding":  {4},
		"fix-rounding":  {4},
		"two shell":     {4},
		"serverclaude":  nil,
		"claude absent": nil,
	} {
		f.goList().search(f.model, func() { f.goList().input = renaming{} })
		f.send(tea.PasteMsg{Content: query})
		t.Run(query, func(t *testing.T) {
			f.t = t
			f.wantPanes(ids, want...)
		})
		f.t = t
	}
}

func TestGoToFindsTheBranchOfASpace(t *testing.T) {
	f, ids := going(t, wide, 24)
	f.server.SetGit(f.client.Spaces()[0].ID, api.Git{Branch: "release"})
	f.settle()
	f.typeText("release")
	f.wantPanes(ids, 0, 1, 2, 3)
}

func TestGoToFilters(t *testing.T) {
	f, ids := going(t, wide, 24)
	f.press("tab")
	f.wantPanes(ids, 1)
	if got := f.found(); len(got) != 1 {
		t.Errorf("a space can be chosen while filtered: %q", got)
	}
	f.press("tab", "tab")
	f.wantPanes(ids, 2)
	f.press("shift+tab", "shift+tab")
	f.wantPanes(ids, 1)
	f.press("backspace")
	f.wantPanes(ids, 0, 1, 2, 3, 4)
	f.on("chip:3")
	f.wantPanes(ids, 2)
	f.on("chip:4")
	f.wantPanes(ids)
	f.press("enter")
	f.asks("Go to")
	f.want()
}

func TestGoToGoes(t *testing.T) {
	f, ids := going(t, wide, 24)
	if got := f.goList().chosen; got != rowsOf(ids, 0)[0] {
		t.Errorf("chosen %q, not the focused pane", got)
	}
	f.press("down", "enter")
	f.sends(api.MethodPaneFocus+" ", string(ids[1]))
	f.asks("")

	f.press("ctrl+b", "g")
	f.typeText("logs")
	f.press("enter")
	f.sends(api.MethodPaneFocus+" ", string(ids[3]))

	f.press("ctrl+b", "g")
	f.on("row:" + gotoPane + string(ids[4]))
	f.sends(api.MethodPaneFocus+" ", string(ids[4]))

	f.press("ctrl+b", "g")
	f.on("row:" + gotoSpace + string(f.client.Spaces()[0].ID))
	f.settle()
	if len(f.requests()) == 0 {
		t.Error("a space leads nowhere")
	}

	f.press("ctrl+b", "g", "esc")
	f.asks("")
	f.press("ctrl+b", "g")
	f.on("popupclose")
	f.asks("")
}

// A pane that ends takes its choice with it: nothing else is chosen.
func TestGoToAPaneEnds(t *testing.T) {
	f, ids := going(t, wide, 24)
	f.press("down")
	f.requests()
	f.server.Change(func(s *state.Session) { _ = clienttest.ClosePane(s, ids[1]) })
	f.settle()
	f.requests()
	f.press("enter")
	f.asks("Go to")
	f.want()
	f.press("down", "enter")
	f.asks("")
}

func TestGoToStaysOnItsEntry(t *testing.T) {
	f, ids := going(t, wide, 24)
	f.press("down", "down")
	f.server.Change(func(s *state.Session) { _ = clienttest.ClosePane(s, ids[1]) })
	f.settle()
	f.requests()
	f.press("enter")
	f.sends(api.MethodPaneFocus+" ", string(ids[2]))
}

func TestGoToByMouse(t *testing.T) {
	f, ids := going(t, wide, 14)
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: wide / 2, Y: 7})
	if f.goList().chosen == rowsOf(ids, 0)[0] {
		t.Error("the wheel does not move")
	}
	for range 20 {
		f.press("down")
	}
	list := f.goList()
	if last := rowsOf(ids, 4)[0]; list.chosen != last || !f.has("row:"+last) {
		t.Errorf("chosen %q is not in sight", list.chosen)
	}
	list.scrollTo(f.model, 0)
	if !f.has("row:" + list.chosen) {
		t.Errorf("chosen %q is not in sight after the bar", list.chosen)
	}
	x, y := f.find("row:" + rowsOf(ids, 1)[0])
	f.send(tea.MouseMotionMsg{X: x, Y: y})
	if list.chosen != rowsOf(ids, 1)[0] {
		t.Errorf("the pointer does not choose, %q", list.chosen)
	}
	f.tap(0, 0)
	f.asks("")
}

func TestGoToCleansNames(t *testing.T) {
	f, ids := going(t, wide, 24)
	f.server.Describe(api.Pane{ID: ids[0], Status: api.StatusRunning, Dir: "/tmp/a\x1b[31mb‮c"})
	f.settle()
	for _, line := range f.listed() {
		if strings.ContainsAny(line, "\x1b‮") {
			t.Errorf("line %q", line)
		}
	}
}

func TestGoToScreens(t *testing.T) {
	f, _ := going(t, wide, 24)
	f.snapshot("goto")
	f.press("tab")
	f.snapshot("goto_waiting")
	f.press("esc")
	f.send(tea.WindowSizeMsg{Width: 40, Height: 24})
	f.press("ctrl+b", "g")
	f.snapshot("goto_small")
	for w := range 14 {
		for h := range 14 {
			f.send(tea.WindowSizeMsg{Width: w, Height: h})
			f.model.View()
		}
	}
}
