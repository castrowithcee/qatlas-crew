package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var splitWays = []struct{ label, action, direction string }{
	{"Split right", "split_vertical", api.Right}, {"Split left", "split_left", api.Left},
	{"Split up", "split_up", api.Up}, {"Split down", "split_horizontal", api.Down},
}

// The menu of a terminal splits its group, the list of actions the active one.
func TestSplitFromMenuAndList(t *testing.T) {
	for _, way := range splitWays {
		t.Run(way.label, func(t *testing.T) {
			f := startGroups(t, 200, 40, "2")
			ids := f.stacks()
			f.rightClick("pane:" + string(f.tabPane(ids[1])))
			f.requests()
			f.choose(way.label)
			f.want(fmt.Sprintf(`stack.split {"stack":%q,"direction":%q,"focus":true}`, ids[1], way.direction))
			made := f.client.Stack()
			if slices.Contains(ids, made) {
				t.Fatalf("the new group does not have the focus, %s has", made)
			}
			if got := f.actions(way.label); len(got) == 0 || got[0] != "do:"+way.action {
				t.Fatalf("found %q", got)
			}
			f.press("enter")
			f.want(fmt.Sprintf(`stack.split {"stack":%q,"direction":%q,"focus":true}`, made, way.direction))
			if len(f.stacks()) != 4 {
				t.Errorf("%d groups", len(f.stacks()))
			}
		})
	}
}

func TestTabMenuMovesBeside(t *testing.T) {
	for label, direction := range map[string]string{
		"Move right": api.Right, "Move left": api.Left, "Move up": api.Up, "Move down": api.Down,
	} {
		t.Run(label, func(t *testing.T) {
			f := startGroups(t, 200, 40, "2")
			ids := f.stacks()
			single := f.client.ActiveTab(ids[1])
			f.rightClick("tab:" + string(single))
			if slices.Contains(f.entries(), label) {
				t.Errorf("a group of one tab offers %q", f.entries())
			}
			f.press("esc")
			tab := f.model.space().StackTabs(ids[0])[1].ID // not the one in view
			f.rightClick("tab:" + string(tab))
			f.choose(label)
			f.want(fmt.Sprintf(`stack.split_tab {"tab":%q,"stack":%q,"direction":%q}`, tab, ids[0], direction),
				fmt.Sprintf(`tab.select {"id":%q}`, tab))
			now := f.stacks()
			if _, shown := f.client.Tab(); shown.ID != tab || len(now) != 3 || slices.Contains(ids, shown.Stack) {
				t.Errorf("%s is shown in %s of %v", shown.ID, shown.Stack, now)
			}
		})
	}
}

// The actions for panes are about groups.
func TestPaneActionsAreAboutGroups(t *testing.T) {
	f := startGroups(t, 200, 40, "4") // two columns of two
	ids := f.stacks()                 // in tree order: left, below it, right, below it
	do := func(action string, want ...string) {
		t.Helper()
		f.model.do(action)
		f.settle()
		f.want(want...)
	}
	focus := func(id state.ID) string { return target2(api.MethodStackFocus, id) }
	do("focus_pane_right", focus(ids[2]))
	do("focus_pane_right") // at the edge
	do("focus_pane_left", focus(ids[0]))
	do("cycle_pane_next", focus(ids[1]))
	do("cycle_pane_previous", focus(ids[0]))
	do("cycle_pane_previous", focus(ids[3]))
	do("last_pane", "stack.focus_last")
	f.on("pane:" + string(f.tabPane(ids[0])))
	f.settle()
	f.server.Requests()
	do("swap_pane_right", fmt.Sprintf(`stack.swap {"stack":%q,"with":%q}`, ids[0], ids[2]))

	active := f.client.Stack()
	width := func() int {
		for _, st := range f.model.space().Stacks() {
			if st.ID == active {
				return st.Rect.W
			}
		}
		return 0
	}
	before := width()
	f.model.do("resize_pane_right")
	f.settle()
	if got := f.server.Requests(); len(got) != 1 || got[0].Method != api.MethodStackResize || width() == before {
		t.Errorf("resize asked for %v, the width went from %d to %d", got, before, width())
	}
	do("even_panes", fmt.Sprintf(`stack.even {"stack":%q}`, active))
}

func TestZoomIsOfAGroup(t *testing.T) {
	f := startGroups(t, 200, 40, "4")
	active := f.client.Stack()
	focus := func(id state.ID) string { return target2(api.MethodStackFocus, id) }
	do := func(action string, want ...string) {
		t.Helper()
		f.model.do(action)
		f.settle()
		f.want(want...)
	}
	zoom := fmt.Sprintf(`stack.zoom {"space":%q}`, f.model.space().ID)
	do("zoom", zoom)
	if got := len(f.model.tiles(f.model.layout())); got != 1 {
		t.Fatalf("%d panes show in a zoom", got)
	}
	f.model.do("cycle_pane_next")
	f.settle()
	f.server.Requests()
	if now := f.client.Stack(); now == active || len(f.model.tiles(f.model.layout())) != 1 {
		t.Errorf("no other group alone: %s", now)
	}
	f.on("unzoom")
	f.settle()
	f.want(zoom)
	if got := len(f.model.tiles(f.model.layout())); got != 4 {
		t.Errorf("%d panes show after the zoom", got)
	}
	f.mustHave(false, "unzoom")

	other := f.stacks()[0]
	if other == f.client.Stack() {
		other = f.stacks()[1]
	}
	f.rightClick("pane:" + string(f.tabPane(other)))
	f.requests()
	f.choose("Zoom")
	f.settle()
	f.want(focus(other), zoom)
}

// The switcher of the narrow view has the tabs of all groups, and no tab moves there.
func TestNarrowViewWithGroups(t *testing.T) {
	f := startNarrow(t, 40, 30, inGroups("2"))
	ids := f.stacks()
	tabs := f.model.space().Tabs
	f.on("switch")
	f.settle()
	for _, tab := range tabs {
		f.wheelTo("sw:tab:" + string(tab.ID))
	}
	other := f.client.ActiveTab(ids[1])
	f.on("sw:tab:" + string(other))
	f.settle()
	f.want(fmt.Sprintf(`tab.select {"id":%q}`, other))
	if got := f.model.tiles(f.model.layout()); f.client.Stack() != ids[1] || len(got) != 1 {
		t.Errorf("%s is active with %d panes", f.client.Stack(), len(got))
	}
	f.on("switch")
	f.settle()
	f.wheelTo("sw:tab:" + string(f.client.ActiveTab(ids[0])))
	f.longPress("sw:tab:" + string(f.client.ActiveTab(ids[0])))
	if got := f.entries(); len(got) == 0 || slices.Contains(got, "Move right") {
		t.Errorf("menu of a tab: %q", got)
	}
}

// Moving a tab by one place passes a neighbor of its group, whatever tabs of other groups lie between them.
func TestTabMovesInItsGroup(t *testing.T) {
	f := startGroups(t, 200, 40, "2")
	ids := f.stacks()
	f.on("new:" + string(ids[0]))
	if f.model.pop != nil {
		f.press("enter")
	}
	f.settle()
	tabs := func() (out []state.ID) {
		for _, tab := range f.model.space().StackTabs(ids[0]) {
			out = append(out, tab.ID)
		}
		return out
	}
	before := tabs()
	last := len(before) - 1
	f.model.do("move_tab_previous")
	f.settle()
	if got := tabs(); got[last-1] != before[last] {
		t.Errorf("%v after moving the last of %v to the front", got, before)
	}
	f.model.do("move_tab_next")
	f.settle()
	if got := tabs(); !slices.Equal(got, before) {
		t.Errorf("%v, want %v again", got, before)
	}
}
