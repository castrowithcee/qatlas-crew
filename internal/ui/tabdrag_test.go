package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// grabTab holds the button on a tab and moves the pointer to the places in turn.
func (f *fixture) grabTab(id state.ID, to ...[2]int) {
	x, y := f.find("tab:" + string(id))
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 1, Y: y})
	for _, at := range to {
		f.dragTo(at[0], at[1])
	}
}

// zoneMiddle is a point of the tile of a group, which need not be offered.
func (f *fixture) zoneMiddle(stack state.ID, side dropSide) [2]int {
	for _, z := range dropZones(f.model.layout().group(stack).at, func(dropSide) bool { return true }) {
		if z.side == side {
			return [2]int{z.at.X + z.at.Width/2, z.at.Y + z.at.Height/2}
		}
	}
	f.t.Fatalf("no zone %d in %s", side, stack)
	return [2]int{}
}

// moved are the requests that change where tabs are.
func (f *fixture) moved() (out []string) {
	for _, r := range f.requests() {
		if strings.HasPrefix(r, "stack.move_tab") || strings.HasPrefix(r, "stack.split_tab") ||
			strings.HasPrefix(r, "tab.move") {
			out = append(out, r)
		}
	}
	return out
}

var allSides = []dropSide{dropIn, dropLeft, dropRight, dropUp, dropDown}

// TestDropATabOnEveryPlace drags a tab of the first group, which has two, to each tile of each group.
func TestDropATabOnEveryPlace(t *testing.T) {
	for name, count := range map[string]int{"2": 2, "3": 3} {
		for target := range count {
			for _, side := range allSides {
				t.Run(fmt.Sprintf("%s groups, group %d, side %d", name, target, side), func(t *testing.T) {
					f := startGroups(t, wide, 30, name)
					stacks := f.stacks()
					tab, to := f.model.space().StackTabs(stacks[0])[0].ID, stacks[target]
					at := f.zoneMiddle(to, side)
					want := ""
					switch {
					case side != dropIn:
						want = fmt.Sprintf(`stack.split_tab {"tab":%q,"stack":%q,"direction":%q}`, tab, to,
							directionNames[dropDirections[side]])
					case target > 0:
						want = fmt.Sprintf(`stack.move_tab {"tab":%q,"stack":%q,"index":1}`, tab, to)
					}
					f.grabTab(tab, at)
					f.letGo(at[0], at[1])
					if got := f.moved(); strings.Join(got, "\n") != want {
						t.Errorf("got %v, want %s", got, want)
					}
					if want != "" && f.client.ActiveTab(f.client.Stack()) != tab {
						t.Error("the moved tab is not shown")
					}
				})
			}
		}
	}
}

// TestTabZonesThatChangeNothing are not offered: around a lone tab its own group, and the side of a neighbor that it
// is on already.
func TestTabZonesThatChangeNothing(t *testing.T) {
	for _, c := range []struct {
		name     string
		from, to int
		absent   []dropSide
	}{
		{"2", 0, 0, []dropSide{dropIn}},
		{"2", 1, 1, allSides},
		{"2", 1, 0, []dropSide{dropRight}},
		{"2_below", 1, 0, []dropSide{dropDown}},
		{"3", 2, 1, []dropSide{dropDown}},
		{"3", 2, 0, nil},
	} {
		f := startGroups(t, wide, 30, c.name)
		stacks := f.stacks()
		tab := f.model.space().StackTabs(stacks[c.from])[0].ID
		var got []dropSide
		for _, side := range allSides {
			if !f.model.movesTab(tab, stacks[c.to], side) {
				got = append(got, side)
			}
		}
		if !slices.Equal(got, c.absent) {
			t.Errorf("%s from %d to %d: absent %v, want %v", c.name, c.from, c.to, got, c.absent)
		}
	}
}

func TestDropATabIntoTheRowOfAnotherGroup(t *testing.T) {
	f := startGroups(t, wide, 30, "2")
	stacks := f.stacks()
	tab := f.model.space().StackTabs(stacks[0])[0].ID
	x, y := f.find("tab:" + string(f.client.ActiveTab(stacks[1])))
	f.grabTab(tab, [2]int{x, y})
	if d := f.model.tabDrop; d == nil || d.index != 0 {
		t.Fatalf("mark %+v", d)
	}
	f.letGo(x, y)
	want := fmt.Sprintf(`stack.move_tab {"tab":%q,"stack":%q,"index":0}`, tab, stacks[1])
	if got := f.moved(); strings.Join(got, "\n") != want {
		t.Errorf("got %v, want %s", got, want)
	}
}

func TestCancelATabDrag(t *testing.T) {
	for _, how := range []string{"esc", "outside"} {
		f := startGroups(t, wide, 30, "2")
		tab := f.model.space().StackTabs(f.stacks()[0])[0].ID
		at := f.zoneMiddle(f.stacks()[1], dropLeft)
		f.grabTab(tab, at)
		if how == "esc" {
			f.press("esc")
		} else {
			at = [2]int{wide / 2, 29} // below the panes
			f.dragTo(at[0], at[1])
		}
		f.letGo(at[0], at[1])
		if got := f.requests(); slices.ContainsFunc(got, func(r string) bool {
			return !strings.HasPrefix(r, api.MethodStackFocus)
		}) {
			t.Errorf("%s: %v", how, got)
		}
		if f.model.aim != nil || f.model.tabDrop != nil {
			t.Errorf("%s: still dragging", how)
		}
	}
}

// TestAClickOnATabThatSlips off its row by a cell moves nothing.
func TestAClickOnATabThatSlips(t *testing.T) {
	f := startGroups(t, wide, 30, "2")
	tab := f.model.space().StackTabs(f.stacks()[0])[0].ID
	x, y := f.find("tab:" + string(tab))
	f.grabTab(tab, [2]int{x + 1, y + 1})
	f.letGo(x+1, y+1)
	if got := f.moved(); len(got) != 0 {
		t.Errorf("moved: %v", got)
	}
}

// TestDragATabOverAProgramWithTheMouse sends it nothing, the wheel included.
func TestDragATabOverAProgramWithTheMouse(t *testing.T) {
	f := startGroups(t, wide, 30, "2")
	stacks := f.stacks()
	tab := f.model.space().StackTabs(stacks[0])[0].ID
	for _, tile := range f.model.tiles(f.model.layout()) {
		f.show(tile.id, func(s *proto.Screen) { s.Mouse = proto.MouseMotion }, "program")
	}
	f.server.Requests()
	at := f.zoneMiddle(stacks[1], dropIn)
	f.grabTab(tab, at)
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: at[0], Y: at[1]})
	f.letGo(at[0], at[1])
	for _, r := range f.requests() {
		if strings.HasPrefix(r, api.MethodPaneMouse) || strings.HasPrefix(r, api.MethodClientResize) {
			t.Errorf("sent %s", r)
		}
	}
}

// TestTabZonesOnTheScreen shows the tiles in a dark and a light theme, with the one under the pointer standing out.
func TestTabZonesOnTheScreen(t *testing.T) {
	for theme, name := range map[string]string{"dark": "dracula", "light": "solarized light"} {
		f := startGroups(t, 100, 20, "2")
		look.Use(look.Resolve(name, tui.ProfileTrueColor, f.model.colors.terminal))
		t.Cleanup(func() { look.Use(look.Resolve("terminal", tui.ProfileANSI16, f.model.colors.terminal)) })
		stacks := f.stacks()
		tab := f.model.space().StackTabs(stacks[0])[0].ID
		f.grabTab(tab, f.zoneMiddle(stacks[1], dropLeft))
		f.snapshot("tab_zones_" + theme)
		f.dragTo(f.zoneMiddle(stacks[1], dropIn)[0], f.zoneMiddle(stacks[1], dropIn)[1])
		f.snapshot("tab_zones_in_" + theme)
	}
}
