package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// grabView holds the button on the tab of a view and moves the pointer to the places in turn.
func (f *fixture) grabView(kind state.Kind, to ...[2]int) {
	f.t.Helper()
	x, y := f.find("view:" + string(kind))
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 1, Y: y})
	for _, at := range to {
		f.dragTo(at[0], at[1])
	}
}

func (f *fixture) dropView(kind state.Kind, at [2]int) {
	f.t.Helper()
	f.grabView(kind, at)
	f.letGo(at[0], at[1])
}

func middleOf(zones []dropZone, side dropSide) [2]int {
	z := zones[slices.IndexFunc(zones, func(z dropZone) bool { return z.side == side })].at
	return [2]int{z.X + z.Width/2, z.Y + z.Height/2}
}

func anySide(dropSide) bool { return true }

// overView is a point of the tile of the group with a view in front, which need not be offered.
func (f *fixture) overView(front state.Kind, side dropSide) [2]int {
	f.t.Helper()
	return middleOf(dropZones(f.docked("areabody:"+string(front)), anySide), side)
}

// atEdge is a point of the tile at an edge of the terminals, or of the view that covers them.
func (f *fixture) atEdge(side dropSide) [2]int {
	l := f.model.layout()
	room := l.panes
	if l.covered {
		room = l.dock[0].at
	}
	return middleOf(edgeZones(room, anySide), side)
}

// placesOf are the sides of the tiles that show.
func (f *fixture) placesOf() (out []dropSide) {
	for _, z := range f.model.viewPlaces(f.model.aim.x, f.model.aim.y).zones {
		out = append(out, z.side)
	}
	slices.Sort(out)
	return out
}

// onlyRoom fails for everything the server was told but the room of the groups.
func (f *fixture) onlyRoom() {
	f.t.Helper()
	for _, r := range f.requests() {
		if !strings.HasPrefix(r, "client.resize") {
			f.t.Errorf("sent %s", r)
		}
	}
}

func (f *fixture) isDropped() {
	f.t.Helper()
	if f.model.aim != nil || f.model.tabDrop != nil {
		f.t.Error("still dragging")
	}
}

func TestDropAViewOnEveryPlace(t *testing.T) {
	for _, c := range []struct {
		from       string
		kind, over state.Kind
		want       [5]string // by dropSide, "" without a tile
	}{
		{"files git*", "git", "git", [5]string{"", "git|files", "files|git", "git/files", "files/git"}},
		{"files* git", "git", "files", [5]string{"", "git|files", "files|git", "git/files", "files/git"}},
		{"files", "files", "files", [5]string{}},
		{"files|git", "git", "files", [5]string{"files git*", "git|files", "", "git/files", "files/git"}},
		{"files|git", "git", "git", [5]string{}},
		{"files|git/overview", "files", "overview", [5]string{"git/overview files*", "", "git/overview|files",
			"git/files/overview", "git/overview/files"}},
		{"files|git/overview", "overview", "git", [5]string{"files|git overview*", "files|overview|git",
			"files|git|overview", "files|overview/git", ""}},
	} {
		for _, side := range allSides {
			f := arranged(t, 200, 40, DockRight, c.from)
			f.grabView(c.kind, f.overView(c.over, side))
			var tiles []dropSide
			for _, one := range allSides {
				if c.want[one] != "" {
					tiles = append(tiles, one)
				}
			}
			if got := f.placesOf(); !slices.Equal(got, tiles) {
				t.Errorf("%s: %s over %s has the tiles %v, want %v", c.from, c.kind, c.over, got, tiles)
			}
			f.letGo(f.model.aim.x, f.model.aim.y)
			want := c.want[side]
			if want == "" {
				want = dockOf(c.from).arrangement()
			} else if f.shownKind() != c.kind {
				t.Errorf("%s: %s has the keyboard, not %s", c.from, f.shownKind(), c.kind)
			}
			f.isArranged(want)
			f.isDropped()
			f.onlyRoom()
		}
	}
}

func TestDropTheSecondSidebarAtEveryEdge(t *testing.T) {
	for from := range dockNames {
		for side, to := range edgeSides {
			f := arranged(t, 200, 40, from, "files git*|overview")
			f.grabView(state.KindFiles, f.atEdge(side))
			var tiles []dropSide
			for _, one := range allSides[1:] {
				if edgeSides[one] != from {
					tiles = append(tiles, one)
				}
			}
			if got := f.placesOf(); !slices.Equal(got, tiles) {
				t.Errorf("from %s: tiles %v, want %v", dockNames[from], got, tiles)
			}
			shown := f.model.viewPlaces(f.model.aim.x, f.model.aim.y).gives
			f.letGo(f.model.aim.x, f.model.aim.y)
			if got := f.model.side.Dock.Side; got != to {
				t.Errorf("from %s to %s: it is at %q", dockNames[from], dockNames[to], got)
			}
			want := "files* git|overview"
			if from == to {
				want = "files git*|overview"
			} else if at := f.model.layout().dockAt; shown != at {
				t.Errorf("from %s to %s: %v stood out, it is at %v", dockNames[from], dockNames[to], shown, at)
			}
			f.isArranged(want)
			f.onlyRoom()
		}
	}
}

func TestOrderViewsByDragging(t *testing.T) {
	f := arranged(t, 200, 40, DockRight, "overview files* git")
	drop := func(kind, before state.Kind, want string) {
		t.Helper()
		at := f.docked("view:" + string(before))
		f.dropView(kind, [2]int{at.X, at.Y})
		f.isArranged(want)
		f.isDropped()
	}
	drop("git", "overview", "git* overview files")
	drop("git", "files", "overview git* files")
	drop("overview", "git", "overview git* files") // which it is before already
	row := f.model.layout().dock[0].row
	f.dropView("overview", [2]int{row.X + row.Width - 20, row.Y})
	f.isArranged("git files overview*")

	f = arranged(t, 200, 40, DockRight, "overview* files|git")
	at := f.docked("view:files")
	f.grabView("git", [2]int{at.X, at.Y})
	if d := f.model.tabDrop; d == nil || d.index != 1 || d.x != at.X-1 {
		t.Errorf("mark %+v", d)
	}
	f.letGo(at.X, at.Y)
	f.isArranged("overview git* files")
	f.onlyRoom()
}

// arrangedAs names where the views and their sidebar are.
func arrangedAs(d *Dock) string { return dockNames[d.Side] + " " + d.arrangement() }

// plainDock is d without what says nothing about where views are: the order of tabs, the one in front and sizes.
func plainDock(d Dock) Dock {
	d = d.clone()
	for _, column := range d.Columns {
		for i := range column {
			slices.Sort(column[i].Views)
			column[i].Front, column[i].Share = column[i].Views[0], 0
		}
	}
	return Dock{Columns: d.Columns, Side: d.Side}
}

// reach takes a step with each view from each arrangement that such steps find, and returns their names. start brings
// back the arrangement with that view in front.
func (f *fixture) reach(step func(kind state.Kind, start func(), found func(Dock))) map[string]bool {
	first := *dockOf("overview files git")
	seen, next := map[string]bool{arrangedAs(&first): true}, []Dock{first}
	found := func(d Dock) {
		if d = plainDock(d); !seen[arrangedAs(&d)] {
			seen[arrangedAs(&d)] = true
			next = append(next, d)
		}
	}
	for len(next) > 0 {
		from := next[0]
		next = next[1:]
		for _, kind := range from.together("").Views {
			start := func() {
				f.model.side.Dock, f.model.dock = from.clone(), dockState{}
				f.model.openArea(kind)
			}
			start()
			step(kind, start, found)
		}
	}
	return seen
}

func (f *fixture) stepByMenu(kind state.Kind, start func(), found func(Dock)) {
	for _, e := range f.model.viewEntries(kind) {
		if strings.HasPrefix(e.label, "Move ") || strings.HasPrefix(e.label, "Sidebar ") || e.label == "Show as tabs" {
			start()
			e.run(f.model)
			found(f.model.side.Dock)
		}
	}
}

// stepByDragging drags a view to each tile that leads to an arrangement not made before.
func (f *fixture) stepByDragging(made map[string]bool) func(state.Kind, func(), func(Dock)) {
	return func(kind state.Kind, start func(), found func(Dock)) {
		var places [][2]int
		for _, side := range allSides[1:] {
			places = append(places, f.atEdge(side))
		}
		for _, b := range f.model.layout().dock {
			for _, side := range allSides {
				places = append(places, f.overView(b.Front, side))
			}
		}
		for _, at := range places {
			f.model.aim = &tabAim{view: kind, left: true}
			change := f.model.viewPlaces(at[0], at[1]).change
			f.model.aim = nil
			if change == nil {
				continue
			}
			want := f.model.side.Dock.clone()
			change(&want)
			if want = plainDock(want); made[arrangedAs(&want)] {
				continue
			}
			made[arrangedAs(&want)] = true
			// The tiles come once the tab has left its row, also that right below it.
			f.grabView(kind, [2]int{at[0], f.docked("view:"+string(kind)).Y + 2}, at)
			f.letGo(at[0], at[1])
			if got := plainDock(f.model.side.Dock); arrangedAs(&got) != arrangedAs(&want) {
				f.t.Errorf("%s at %v made %s, want %s", kind, at, arrangedAs(&got), arrangedAs(&want))
			}
			found(f.model.side.Dock)
			start()
		}
	}
}

// TestEveryArrangementOfTheMenuByDragging reaches each arrangement that the menus lead to by dragging tabs alone.
func TestEveryArrangementOfTheMenuByDragging(t *testing.T) {
	for _, size := range [][2]int{{116, 24}, {80, 24}} {
		f := arranged(t, size[0], size[1], DockRight, "overview files git")
		f.model.side.file = "" // thousands of steps need not be saved
		chosen, dragged := f.reach(f.stepByMenu), f.reach(f.stepByDragging(map[string]bool{}))
		if len(chosen) < 50 {
			t.Errorf("%v: the menus lead to %d arrangements", size, len(chosen))
		}
		for a := range chosen {
			if !dragged[a] {
				t.Errorf("%v: no way to %s", size, a)
			}
		}
	}
}

func TestCancelTheDragOfAView(t *testing.T) {
	outside := [2]int{100, 39} // on the status line
	for name, cancel := range map[string]func(f *fixture){
		"esc":            func(f *fixture) { f.press("esc") },
		"outside":        func(f *fixture) { f.dragTo(outside[0], outside[1]) },
		"over the row":   func(f *fixture) { f.dragTo(100, 0) },
		"over the lists": func(f *fixture) { f.dragTo(3, 10) },
		"another size":   func(f *fixture) { f.send(tea.WindowSizeMsg{Width: 190, Height: 40}) },
		"less rows":      func(f *fixture) { f.send(tea.WindowSizeMsg{Width: 200, Height: 38}) },
		"narrow":         func(f *fixture) { f.send(tea.WindowSizeMsg{Width: 40, Height: 40}) },
		"tiny":           func(f *fixture) { f.send(tea.WindowSizeMsg{Width: 3, Height: 2}) },
		"closed":         func(f *fixture) { f.model.closeView(state.KindGit) },
		"another closed": func(f *fixture) { f.model.closeView(state.KindFiles) },
		"another opened": func(f *fixture) { f.model.openArea(state.KindOverview) },
		"full width":     func(f *fixture) { f.model.openArea(state.KindGit); f.model.toggleFullWidth() },
		"full screen":    func(f *fixture) { f.model.toggleFull() },
		"a dialog":       func(f *fixture) { f.model.viewMenu(state.KindGit, 5, 5) },
		"no focus":       func(f *fixture) { f.send(tea.BlurMsg{}) },
		"another space": func(f *fixture) {
			f.model.selectTab(f.space("web").Tabs[0].ID)
		},
	} {
		for place, at := range map[string]func(f *fixture) [2]int{
			"group": func(f *fixture) [2]int { return f.overView(state.KindFiles, dropDown) },
			"edge":  func(f *fixture) [2]int { return f.atEdge(dropLeft) },
			"row":   func(f *fixture) [2]int { r := f.docked("view:files"); return [2]int{r.X, r.Y} },
		} {
			f := start(t, 200, 40, spacesNamed("api", "web"))
			f.offer(&testArea{title: "Overview"}, &testArea{title: "Files"}, &testArea{title: "Git"})
			f.model.side.Dock = *dockOf("files|git")
			f.model.relayout()
			f.settle()
			to := at(f)
			f.grabView(state.KindGit, to)
			if f.model.viewPlaces(to[0], to[1]).change == nil && f.model.tabDrop == nil {
				t.Fatalf("%s: no place", place)
			}
			cancel(f)
			f.settle()
			want, side := f.model.side.Dock.arrangement(), f.model.side.Dock.Side
			if away := f.model.aim; away != nil {
				to = [2]int{away.x, away.y} // the pointer went elsewhere
			}
			f.letGo(to[0], to[1])
			if got := f.model.side.Dock.arrangement(); got != want || f.model.side.Dock.Side != side || side != DockRight {
				t.Errorf("%s, %s: %s at %q, want %s", name, place, got, f.model.side.Dock.Side, want)
			}
			f.isDropped()
		}
	}
}

// Another machine ends the drag as well, though it may have a view of the same name at the same place.
func TestAnotherMachineEndsTheDragOfAView(t *testing.T) {
	f := arranged(t, 200, 40, DockRight, "files|git")
	at := f.overView(state.KindFiles, dropDown)
	f.grabView(state.KindGit, at)
	f.model.forget()
	f.isDropped()
	f.letGo(at[0], at[1])
	f.isArranged("files|git")
}

// A click whose pointer slips by a cell moves nothing, and one that does not is a click.
func TestAClickOnAViewThatSlips(t *testing.T) {
	f := arranged(t, 200, 40, DockRight, "files* git")
	x, y := f.find("view:git")
	for _, to := range [][2]int{{x + 1, y + 1}, {x + 2, y}, {x + 1, y - 1}} {
		f.dropView(state.KindGit, to)
		f.isArranged("files* git")
		f.isDropped()
	}
	f.on("view:git")
	f.isArranged("files git*")
	f.onlyRoom()
}

// In full width a view cannot go anywhere, also not over the tabs of the space.
func TestNoPlacesInFullWidth(t *testing.T) {
	f := arranged(t, 200, 40, DockRight, "files|git")
	f.on("viewsize:git")
	f.isLarge(true)
	for _, x := range []int{30, 113, 195} {
		for _, y := range []int{0, 1, 2, 20, 38} {
			f.grabView(state.KindFiles, [2]int{x, y})
			if at := f.model.viewPlaces(x, y); len(at.zones) > 0 || f.model.tabDrop != nil {
				t.Errorf("at %d,%d: %+v", x, y, at)
			}
			f.letGo(x, y)
			f.isArranged("files|git")
		}
	}
	f.isLarge(true)
	f.onlyRoom()
}

// Where the views show as tabs of one group for want of room, the tiles take a view out only if that shows.
func TestDragAViewInLittleRoom(t *testing.T) {
	f := arranged(t, 116, 16, DockRight, "files")
	f.model.side.Dock = *dockOf("files|git|overview")
	f.model.relayout()
	f.settle()
	f.on("view:git")
	f.settle()
	at := f.overView(state.KindGit, dropDown)
	x, y := f.find("view:files")
	f.grabView(state.KindGit, at)
	if got := f.placesOf(); len(got) > 0 {
		t.Errorf("tiles %v", got)
	}
	f.dragTo(x, y)
	if f.model.tabDrop != nil {
		t.Error("a mark for an order that is none")
	}
	f.letGo(x, y)
	f.isArranged("files|git|overview")

	// In 80 columns a view covers the terminals, and the sidebar has room above and below them alone.
	f = arranged(t, 80, 24, DockRight, "files git*")
	f.model.openArea(state.KindGit)
	f.settle()
	f.grabView(state.KindGit, f.atEdge(dropUp))
	if got := f.placesOf(); !slices.Equal(got, []dropSide{dropUp, dropDown}) {
		t.Errorf("tiles %v", got)
	}
	f.letGo(f.model.aim.x, f.model.aim.y)
	f.settle()
	if f.model.side.Dock.Side != DockTop || f.model.layout().covered {
		t.Errorf("it is at %q", f.model.side.Dock.Side)
	}
}

// Tabs of the space and views never mix.
func TestTabsStayOutOfTheSecondSidebar(t *testing.T) {
	for side := range dockNames {
		f := arranged(t, 200, 40, side, "files|git")
		tab := f.model.space().StackTabs(f.stacks()[0])[0].ID
		row := f.docked("view:git")
		places := [][2]int{{row.X + 1, row.Y}}
		for _, one := range allSides {
			places = append(places, f.overView(state.KindFiles, one))
		}
		for _, at := range places {
			f.grabTab(tab, at)
			if _, zones := f.model.zonesAt(tab, at[0], at[1]); len(zones) > 0 || f.model.tabDrop != nil {
				t.Errorf("%s: a place for a tab at %v", dockNames[side], at)
			}
			f.letGo(at[0], at[1])
		}
		if got := f.moved(); len(got) > 0 {
			t.Errorf("%s: moved %v", dockNames[side], got)
		}
		f.isArranged("files|git")
	}
}

// A dropped view is where it was dropped after a restart, in the same size.
func TestDroppedViewComesBack(t *testing.T) {
	f := arranged(t, 200, 41, DockRight, "files git*")
	f.dropView(state.KindGit, f.overView(state.KindGit, dropDown))
	f.settle()
	f.dropView(state.KindFiles, f.atEdge(dropLeft))
	f.isArranged("files/git")
	g := startSide(t, 200, 41, savedSidebar(t, f.model.side.file), inGroups("2"))
	g.offer(&testArea{title: "Overview"}, &testArea{title: "Files"}, &testArea{title: "Git"})
	if got, want := g.onScreen(), f.onScreen(); !slices.Equal(got, want) || g.model.side.Dock.Side != DockLeft {
		t.Errorf("came back as %v, was %v", got, want)
	}
}

func TestPlacesForAViewOnTheScreen(t *testing.T) {
	f := arranged(t, 160, 30, DockRight, "overview|files git*")
	f.grabView(state.KindGit, f.overView(state.KindGit, dropDown))
	f.snapshot("dock_drag_beside")
	at := f.atEdge(dropDown)
	f.dragTo(at[0], at[1])
	f.snapshot("dock_drag_edge")
	at = f.overView(state.KindOverview, dropIn)
	f.dragTo(at[0], at[1])
	f.snapshot("dock_drag_in")
}
