package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func threeTabs(s *state.Session) {
	onePane(s)
	_, _ = s.NewTab(s.Spaces[0].ID, "build", "")
	_, _ = s.NewTab(s.Spaces[0].ID, "\x1b]0;evil\x07logs", "")
}

func manyTabs(s *state.Session) {
	onePane(s)
	for range 29 {
		_, _ = s.NewTab(s.Spaces[0].ID, "", "")
	}
}

func (f *fixture) tabIDs() []state.ID {
	var out []state.ID
	for _, t := range f.model.space().Tabs {
		out = append(out, t.ID)
	}
	return out
}

func (f *fixture) current() state.ID {
	_, t := f.client.Tab()
	return t.ID
}

func TestTabRow(t *testing.T) {
	f := start(t, 60, 3, threeTabs)
	f.snapshot("row_tabs")
	f.send(tea.WindowSizeMsg{Width: 18, Height: 3})
	f.snapshot("row_narrow")
}

func TestThirtyTabs(t *testing.T) {
	for _, width := range []int{40, 80, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			f := start(t, width, 3, manyTabs)
			f.model.areas.list = []Area{&testArea{title: "Files", available: true}, &testArea{title: "Git", available: true}}
			f.send(wakeMsg{})
			for i, id := range f.tabIDs() {
				f.model.client.Act("tab.select", map[string]any{"id": id})
				f.settle()
				f.find("tab:" + string(id))
				for _, s := range []string{"area:1", "area:2", "full", "new"} {
					f.find(s)
				}
				if i == 15 {
					f.snapshot(fmt.Sprintf("row_thirty_%d", width))
				}
			}
		})
	}
}

func TestTabGestures(t *testing.T) {
	f := start(t, wide, 5, threeTabs)
	ids := f.tabIDs()
	sel := func(id state.ID) string { return fmt.Sprintf(`tab.select {"id":%q}`, id) }

	f.on("tab:" + string(ids[1]))
	f.want(sel(ids[1])) // on release

	x, y := f.find("tab:" + string(ids[0]))
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 1, Y: y})
	f.want()
	tx, _ := f.find("tab:" + string(ids[2]))
	tx += 6 // behind its middle
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: tx, Y: y})
	if d := f.model.tabDrop; d == nil || d.index != 3 {
		t.Errorf("mark %+v", d)
	}
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: tx, Y: y})
	f.want(fmt.Sprintf(`tab.move {"id":%q,"space":%q,"index":2}`, ids[0], f.model.space().ID))

	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: left + 1, Y: 0})
	if got := f.requests(); len(got) != 1 || !strings.HasPrefix(got[0], "tab.select") {
		t.Errorf("the wheel: %v", got)
	}
	f.on("new")
	f.press("enter")
	f.want(fmt.Sprintf(`tab.create {"space":%q,"focus":true}`, f.model.space().ID))

	id := f.current()
	f.on("close:" + string(id))
	f.want(fmt.Sprintf(`tab.close {"id":%q}`, id))
}

func TestOverflowArrows(t *testing.T) {
	f := start(t, 40, 3, manyTabs)
	ids := f.tabIDs()
	shows := func(id state.ID) bool {
		return slices.ContainsFunc(f.model.router.surfaces, func(s Surface) bool { return s.ID == "tab:"+string(id) })
	}
	f.on("next")
	f.want() // the arrows only move the row
	if f.current() != ids[0] || shows(ids[0]) || !shows(ids[1]) {
		t.Errorf("after ›: current %s", f.current())
	}
	for range 40 {
		f.on("next")
	}
	f.want()
	if !shows(ids[len(ids)-1]) {
		t.Error("the last tab is not reached")
	}
	f.on("prev")
	f.want()
	for range 40 {
		f.on("prev")
	}
	if !shows(ids[0]) {
		t.Error("the first tab is not reached")
	}
	// Another shown tab is brought into view again.
	f.on("next")
	f.send(keys("ctrl+b", "n")...)
	f.want(fmt.Sprintf(`tab.select {"id":%q}`, ids[1]))
	if !shows(ids[1]) {
		t.Error("the shown tab is out of view")
	}
}

func TestTabDropMark(t *testing.T) {
	f := start(t, wide, 5, threeTabs)
	ids := f.tabIDs()
	x, y := f.find("tab:" + string(ids[2]))
	first, _ := f.find("tab:" + string(ids[0]))
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 1, Y: y},
		tea.MouseMotionMsg{Button: tea.MouseLeft, X: first + 1, Y: y})
	if d := f.model.tabDrop; d == nil || d.index != 0 || d.x != first {
		t.Fatalf("mark %+v", d)
	}
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: 0, Y: y + 2}) // on the sidebar
	if f.model.tabDrop != nil {
		t.Error("a mark outside the row")
	}
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 0, Y: y + 2})
	f.want()
}

func (f *fixture) doubleClick(id string) {
	x, y := f.find(id)
	f.tap(x+1, y)
	f.tap(x+1, y)
}

func (f *fixture) typeText(s string) {
	for _, r := range s {
		f.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func named(id state.ID, name string) string {
	return fmt.Sprintf(`tab.rename {"id":%q,"name":%q}`, id, name)
}

func TestRenameInPlace(t *testing.T) {
	f := start(t, 60, 3, threeTabs)
	ids := f.tabIDs()
	// The number of an unnamed tab is no name of it.
	f.send(keys("ctrl+b", "shift+t")...)
	f.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	f.want()

	f.doubleClick("tab:" + string(ids[0]))
	f.requests()
	f.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	f.typeText("web")
	f.send(tea.KeyPressMsg{Code: tea.KeyLeft}, tea.KeyPressMsg{Code: tea.KeyDelete}, tea.KeyPressMsg{Code: tea.KeyHome})
	f.send(tea.PasteMsg{Content: "my \x1b"})
	f.snapshot("row_rename")
	f.want()
	f.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	f.want(named(ids[0], "my we"))

	// Escape changes nothing, and an empty name takes the name away.
	f.send(keys("ctrl+b", "shift+t")...)
	f.typeText("x")
	f.send(keys("esc")...)
	f.want()
	f.send(keys("ctrl+b", "shift+t")...)
	for range 5 {
		f.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	f.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	f.want(named(ids[0], ""))

	// A click elsewhere takes the name.
	f.send(keys("ctrl+b", "shift+t")...)
	f.typeText("!")
	f.tap(5, 2)
	f.want(named(ids[0], "1!"))
}

func TestFullScreen(t *testing.T) {
	f := start(t, 40, 6, onePane)
	f.send(keys("ctrl+b", "f")...)
	f.want(resize(40, 6))
	f.snapshot("full")

	// A terminal without motion reports: the first tap shows the way out.
	f.tap(1, 0)
	f.want()
	f.snapshot("full_peek")
	f.tap(1, 0)
	f.want(resize(40, 4))

	// The pointer at the top shows it too.
	f.send(keys("ctrl+b", "f")...)
	f.want(resize(40, 6))
	f.send(tea.MouseMotionMsg{X: 20, Y: 0})
	f.tap(1, 0)
	f.want(resize(40, 4))

	// The button in the row enters it, the key leaves it.
	f.on("full")
	f.want(resize(40, 6))
	f.send(keys("ctrl+b", "f")...)
	f.want(resize(40, 4))
}

func startTabs(t *testing.T, width int, setup func(*state.Session), change func(*config.Tabs)) *fixture {
	t.Helper()
	tabs := config.DefaultTabs()
	change(&tabs)
	side := &Sidebar{Narrow: func() int { return 0 }, Tabs: func() config.Tabs { return tabs }}
	return startSide(t, width, 6, side, setup)
}

func TestCloseSignAndLeastWidth(t *testing.T) {
	for _, c := range []struct {
		sign   string
		width  int
		closes []bool // of the three tabs, the first is the current one
	}{
		{config.CloseSignActive, 8, []bool{true, false, false}},
		{config.CloseSignEvery, 4, []bool{true, true, true}},
		{config.CloseSignNone, 12, []bool{false, false, false}},
	} {
		t.Run(c.sign, func(t *testing.T) {
			f := startTabs(t, wide, threeTabs, func(tabs *config.Tabs) { tabs.CloseSign, tabs.MinWidth = c.sign, c.width })
			shown := map[string]int{}
			for _, it := range f.model.bar(f.model.layout().groups[0]) {
				shown[it.id] += it.w
			}
			for i, id := range f.tabIDs() {
				got := shown["close:"+string(id)] > 0
				if got != c.closes[i] {
					t.Errorf("tab %d: close sign %t", i, got)
				}
				if w := shown["tab:"+string(id)] + shown["close:"+string(id)]; w < c.width {
					t.Errorf("tab %d is %d wide", i, w)
				}
			}
		})
	}
}

func TestNewTabAsksForName(t *testing.T) {
	f := start(t, wide, 12, threeTabs)
	sp := f.model.space().ID
	plain := fmt.Sprintf(`tab.create {"space":%q,"focus":true}`, sp)
	named := fmt.Sprintf(`tab.create {"space":%q,"name":"api","focus":true}`, sp)

	f.send(keys("ctrl+b", "c")...)
	f.snapshot("dialog_new_tab")
	f.want()
	f.typeText("api") // replaces the selected number
	f.press("enter")
	f.want(named)

	f.on("new")
	f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	f.want()

	f.on("new")
	f.press("enter") // the number as it is leaves the tab unnamed
	f.want(plain)

	off := startTabs(t, wide, threeTabs, func(tabs *config.Tabs) { tabs.AskName = false })
	off.on("new")
	off.want(fmt.Sprintf(`tab.create {"space":%q,"focus":true}`, off.model.space().ID))
}

func TestSplitButton(t *testing.T) {
	f := start(t, wide, 12, onePane)
	for label, direction := range map[string]string{
		"Split right": api.Right, "Split left": api.Left, "Split up": api.Up, "Split down": api.Down,
	} {
		id := f.client.Stack()
		f.on("splitpane")
		f.pick(label)
		f.want(fmt.Sprintf(`stack.split {"stack":%q,"direction":%q,"focus":true}`, id, direction))
	}
}

// The row offers to split at any time, and to put an area beside the terminal
// only in an area.
func TestRowButtons(t *testing.T) {
	f := start(t, wide, 12, onePane)
	f.model.areas.list = []Area{&testArea{title: "Files", available: true}}
	has := func(id string) bool {
		return slices.ContainsFunc(f.model.bar(f.model.layout().groups[0]), func(it barItem) bool { return it.id == id })
	}
	check := func(beside bool) {
		t.Helper()
		if split := has(f.ownSurface("splitpane")); !split || has("beside") != beside {
			t.Errorf("split %t, beside %t", split, has("beside"))
		}
	}
	check(false)
	f.model.openArea(1)
	check(true)
	f.model.toggleBeside()
	check(true)
}
