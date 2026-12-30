package ui

import (
	"cmp"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var dockNames = map[DockSide]string{DockRight: "right", DockLeft: "left", DockTop: "top", DockBottom: "bottom"}

// arranged starts with a second sidebar and two groups of tabs, the one with the keyboard on the left.
func arranged(t *testing.T, width, height int, side DockSide, views string) *fixture {
	t.Helper()
	file := filepath.Join(t.TempDir(), "client.json")
	saved := savedSidebar(t, file)
	saved.Dock = *dockOf(views)
	saved.Dock.Side = side
	f := startSide(t, width, height, saved, inGroups("2"))
	f.offer(&testArea{title: "Overview"}, &testArea{title: "Files"}, &testArea{title: "Git"})
	f.write()
	f.server.Requests()
	return f
}

func (f *fixture) isArranged(want string) {
	f.t.Helper()
	f.settle()
	if got := f.model.side.Dock.arrangement(); got != want {
		f.t.Errorf("the views are %q, want %q", got, want)
	}
}

// onScreen are the views in front, with where they are.
func (f *fixture) onScreen() (out []string) {
	f.settle()
	for _, b := range f.model.layout().dock {
		out = append(out, fmt.Sprintf("%s %v", b.Front, b.whole()))
	}
	return out
}

func TestSecondSidebarAtEverySide(t *testing.T) {
	for side, want := range map[DockSide]struct {
		cols, rows int
		views      []string
	}{
		DockRight:  {134 - 58, 27, []string{"git {103 2 28 27}", "overview {132 2 28 14}", "files {132 16 28 13}"}},
		DockLeft:   {134 - 58, 27, []string{"git {26 1 28 28}", "overview {55 1 28 14}", "files {55 15 28 14}"}},
		DockTop:    {134, 28 - 2 - 10, []string{"git {26 2 67 10}", "overview {94 2 66 5}", "files {94 7 66 5}"}},
		DockBottom: {134, 28 - 1 - 10, []string{"git {26 19 67 10}", "overview {94 19 66 5}", "files {94 24 66 5}"}},
	} {
		name := dockNames[side]
		f := arranged(t, 160, 30, side, "git|overview/files")
		before := arranged(t, 160, 30, side, "git|overview/files")
		for _, kind := range []state.Kind{state.KindOverview, state.KindFiles, state.KindGit} {
			before.on("viewclose:" + string(kind))
			before.settle()
		}
		if got := f.onScreen(); !slices.Equal(got, want.views) {
			t.Errorf("%s: %v, want %v", name, got, want.views)
		}
		if f.model.room.Cols != want.cols || f.model.room.Rows != want.rows {
			t.Errorf("%s: the server was told %+v, want %dx%d", name, f.model.room, want.cols, want.rows)
		}
		if room := PaneRoom(160, 30, f.model.side.Sidebar); room.Cols != want.cols || room.Rows != want.rows {
			t.Errorf("%s: a client starts with %+v", name, room)
		}
		if got, now := before.docked("area:git"), f.docked("area:git"); got.X+got.Width != now.X+now.Width || now.Y != 1 {
			t.Errorf("%s: the buttons end at %v, without the sidebar at %v", name, now, got)
		}
		if side != DockLeft && !slices.Equal(f.toolbar(), before.toolbar()) { // there the tabs need the room
			t.Errorf("%s: the buttons are at %v, without the sidebar at %v", name, f.toolbar(), before.toolbar())
		}
		if side := f.model.layout().side; side.X != 0 || side.Y != 1 || side.Width != left {
			t.Errorf("%s: spaces and agents are at %+v", name, side)
		}
		f.on("areabody:files")
		f.settle()
		f.snapshot("dock_side_" + name)
	}
}

func TestFullWidthFromEverySide(t *testing.T) {
	for side, name := range dockNames {
		f := arranged(t, 160, 30, side, "git|overview/files")
		before, end := f.onScreen(), f.docked("area:git")
		f.on("viewsize:git")
		f.isLarge(true)
		f.want() // no program gets another size
		if got := f.onScreen(); !slices.Equal(got, []string{"git {26 2 134 27}"}) || f.docked("area:git") != end {
			t.Errorf("%s: in full width %v, the buttons end at %v", name, got, f.docked("area:git"))
		}
		f.mustHave(true, "view:overview", "view:files", "view:git")
		f.on("view:files")
		f.isLarge(true)
		f.on("viewsize")
		f.isLarge(false)
		f.want()
		if got := f.onScreen(); !slices.Equal(got, before) || f.shownKind() != state.KindFiles {
			t.Errorf("%s: back from full width %v with %s", name, got, f.shownKind())
		}
	}
}

// Nothing of what is on the screen lies over something else or beyond it, at any side and with any groups of tabs.
func TestNothingOverlapsTheSecondSidebar(t *testing.T) {
	for name := range groupsOf {
		for side := range dockNames {
			for _, size := range [][2]int{{160, 40}, {120, 24}, {97, 18}, {70, 12}} {
				f := startGroups(t, size[0], size[1], name)
				f.model.side.Dock = *dockOf("git files|overview")
				f.model.side.Dock.Side = side
				f.model.relayout()
				f.settle()
				f.model.View()
				l := f.model.layout()
				var parts []Rect
				for _, g := range l.groups {
					parts = append(parts, g.row, g.at)
				}
				for _, b := range l.dock {
					parts = append(parts, b.row, b.at)
				}
				seen := map[point]bool{}
				for _, r := range parts {
					for x := r.X; x < r.X+r.Width; x++ {
						for y := r.Y; y < r.Y+r.Height; y++ {
							if seen[point{x, y}] || x < l.main.X || x >= l.main.X+l.main.Width || y >= l.main.Y+l.main.Height {
								t.Fatalf("%s groups, %s in %v: %+v at %d,%d", name, dockNames[side], size, r, x, y)
							}
							seen[point{x, y}] = true
						}
					}
				}
				if len(l.dock) == 0 != (size[1] == 12) {
					t.Errorf("%s groups, %s in %v: %d groups of views", name, dockNames[side], size, len(l.dock))
				}
			}
		}
	}
}

func (f *fixture) hold(id string) {
	x, y := f.find(id)
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.clock.advance(LongPressDelay)
	f.send(longMsg{}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
}

func TestMenuOfAView(t *testing.T) {
	sides := []string{"Sidebar left", "Sidebar top", "Sidebar bottom"}
	menu := func(parts ...string) []string { return append(append(parts, sides...), "Close") }
	for _, c := range []struct {
		views string
		kind  state.Kind
		want  []string
	}{
		{"files", state.KindFiles, menu("Full width")},
		{"files git*", state.KindFiles, menu("Full width", "Move right", "Move left", "Move up", "Move down")},
		{"files|git", state.KindFiles, menu("Full width", "Move right", "Show as tabs")},
		{"files/git", state.KindGit, menu("Full width", "Move right", "Move left", "Move up", "Show as tabs")},
	} {
		for way, open := range map[string]func(*fixture){
			"Options":     func(f *fixture) { f.on("view:" + string(c.kind)); f.on("viewoptions:" + string(c.kind)) },
			"right-click": func(f *fixture) { f.rightClick("view:" + string(c.kind)) },
			"long press":  func(f *fixture) { f.hold("view:" + string(c.kind)) },
		} {
			f := arranged(t, 160, 40, DockRight, c.views)
			open(f)
			f.settle()
			if got := f.entries(); !slices.Equal(got, c.want) {
				t.Errorf("%s, %s: %q, want %q", c.views, way, got, c.want)
				continue
			}
			f.wantTableIcons()
			if f.shownKind() != c.kind {
				t.Errorf("%s, %s: %s has the keyboard", c.views, way, f.shownKind())
			}
		}
	}
	f := arranged(t, 160, 30, DockRight, "files git*")
	f.rightClick("view:git")
	f.snapshot("dock_menu")
	f.choose("Full width")
	f.isLarge(true)
	f.on("viewoptions")
	f.wantEntries(menu("With terminal")...)
	f.choose("With terminal")
	f.isLarge(false)
	f.on("viewoptions")
	f.choose("Close")
	f.isArranged("files")
}

// The menu offers nothing that the window has no room to show.
func TestMenuOfAViewInLittleRoom(t *testing.T) {
	for _, c := range []struct {
		width, height int
		side          DockSide
		want          []string
	}{
		{115, 40, DockRight, []string{"Full width", "Move up", "Move down", "Sidebar left", "Sidebar top", "Sidebar bottom", "Close"}},
		{116, 40, DockRight, []string{"Full width", "Move right", "Move left", "Move up", "Move down", "Sidebar left", "Sidebar top", "Sidebar bottom", "Close"}},
		{160, 18, DockBottom, []string{"Full width", "Move right", "Move left", "Sidebar right", "Sidebar left", "Sidebar top", "Close"}},
		{160, 12, DockLeft, []string{"Full width", "Move right", "Move left", "Move up", "Move down", "Sidebar right", "Close"}},
		{80, 24, DockRight, []string{"Sidebar top", "Sidebar bottom", "Close"}},
		{80, 12, DockRight, []string{"Close"}},
	} {
		f := arranged(t, c.width, c.height, c.side, "files git*")
		f.model.openArea(state.KindGit)
		f.settle()
		f.on("viewoptions")
		f.settle()
		if got := f.entries(); !slices.Equal(got, c.want) {
			t.Errorf("%dx%d: %q, want %q", c.width, c.height, got, c.want)
		}
	}
}

func TestMoveViewsByTheMenu(t *testing.T) {
	f := arranged(t, 200, 40, DockRight, "files git*")
	step := func(kind state.Kind, label, want string) {
		t.Helper()
		f.rightClick("view:" + string(kind))
		f.choose(label)
		f.isArranged(want)
		if f.shownKind() != kind {
			t.Errorf("after %s %s has the keyboard", label, f.shownKind())
		}
	}
	step(state.KindGit, "Move right", "files|git")
	step(state.KindGit, "Move left", "git|files")
	step(state.KindGit, "Show as tabs", "git* files")
	step(state.KindFiles, "Move down", "git/files")
	step(state.KindFiles, "Move up", "files/git")
	f.on("areabody:git")
	f.on("area:overview") // a new view goes to the group with the keyboard
	f.isArranged("files/git overview*")
	step(state.KindOverview, "Move left", "overview|files/git")
	step(state.KindOverview, "Show as tabs", "overview* files git")
	f.dropView(state.KindGit, f.overView(state.KindOverview, dropLeft))
	f.isArranged("git|overview* files")
	f.dropView(state.KindGit, f.overView(state.KindOverview, dropIn))
	f.isArranged("overview files git*")
	step(state.KindOverview, "Move right", "files* git|overview")
	step(state.KindOverview, "Show as tabs", "files git overview*")
	for side, label := range map[DockSide]string{DockLeft: "Sidebar left", DockTop: "Sidebar top", DockBottom: "Sidebar bottom"} {
		step(state.KindFiles, label, "files* git overview")
		if f.model.side.Dock.Side != side {
			t.Errorf("%s: it is at %q", label, f.model.side.Dock.Side)
		}
	}
	f.on("viewsize")
	f.isLarge(true)
	step(state.KindFiles, "Sidebar right", "files* git overview")
	f.isLarge(false)
	f.mustHave(true, "dockedge")
}

// Another column makes the sidebar wider, also one that was dragged narrow.
func TestColumnsMakeTheSecondSidebarWider(t *testing.T) {
	f := arranged(t, 200, 40, DockRight, "files git*")
	f.model.side.Dock.Width = 40
	f.model.relayout()
	f.on("viewoptions:git")
	f.choose("Move right")
	f.settle()
	if got := f.model.dockSize(); got != 174*44/100 {
		t.Errorf("%d columns", got)
	}
}

func TestDragTheLineToTheSecondSidebar(t *testing.T) {
	for side, c := range map[DockSide]struct {
		id     string // of the line
		start  int
		to     [][3]int // where the pointer goes and the size that makes
		across bool
	}{
		DockRight:  {"dockedge", 45, [][3]int{{100, 9, 60}, {0, 9, 94}, {159, 9, 30}}, true},
		DockLeft:   {"dockedge", 45, [][3]int{{85, 9, 60}, {159, 9, 94}, {0, 9, 30}}, true},
		DockTop:    {"row:", 14, [][3]int{{150, 22, 20}, {150, 39, 28}, {150, 0, 6}}, false},
		DockBottom: {"dockrow:git", 14, [][3]int{{150, 19, 20}, {150, 0, 29}, {150, 39, 6}}, false},
	} {
		f := arranged(t, 160, 40, side, "files git*")
		line := func() (x, y int) {
			id := c.id
			if side == DockTop {
				id += string(f.stacks()[1])
			}
			r := f.docked(id)
			if c.across {
				return r.X, 9
			}
			return r.X + r.Width - 20, r.Y // where the row has no button
		}
		size := func(want int) {
			t.Helper()
			f.settle()
			if got := f.model.dockSize(); got != want {
				t.Errorf("%s: %d, want %d", dockNames[side], got, want)
			}
			rows, cols := 37, 134
			switch side {
			case DockTop:
				rows -= want + 1
			case DockBottom:
				rows -= want
			default:
				cols -= want
			}
			if f.model.room.Rows != rows || f.model.room.Cols != cols {
				t.Errorf("%s: the server was told %+v, want %dx%d", dockNames[side], f.model.room, cols, rows)
			}
		}
		size(c.start)
		for _, to := range c.to {
			x, y := line()
			f.drag(x, y, [2]int{to[0], to[1]})
			size(to[2])
		}
		x, y := line()
		f.tap(x, y)
		f.tap(x, y)
		size(c.start)
	}
}

func TestDragLinesBetweenViews(t *testing.T) {
	f := arranged(t, 200, 41, DockRight, "files|git/overview")
	if got, want := f.onScreen(), []string{"files {125 2 37 38}", "git {163 2 37 19}", "overview {163 21 37 19}"}; !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	f.drag(162, 9, [2]int{160, 9}, [2]int{155, 9})
	f.drag(195, 21, [2]int{195, 25}, [2]int{195, 31}) // on a button nothing moves
	f.drag(185, 21, [2]int{185, 25}, [2]int{185, 31})
	want := []string{"files {125 2 30 38}", "git {156 2 44 29}", "overview {156 31 44 9}"}
	if got := f.onScreen(); !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	f.want() // the terminals keep their room

	// A view has its least in any case.
	f.drag(155, 9, [2]int{0, 9})
	f.drag(185, 31, [2]int{185, 200})
	if got, want := f.onScreen(), []string{"files {125 2 24 38}", "git {150 2 50 33}", "overview {150 35 50 5}"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	for _, at := range [][2]int{{149, 9}, {185, 35}} {
		f.tap(at[0], at[1])
		f.tap(at[0], at[1])
	}
	if got, want := f.onScreen(), []string{"files {125 2 37 38}", "git {163 2 37 19}", "overview {163 21 37 19}"}; !slices.Equal(got, want) {
		t.Errorf("evened out %v, want %v", got, want)
	}
}

func TestArrangementComesBack(t *testing.T) {
	for side := range dockNames {
		f := arranged(t, 200, 41, side, "files git*")
		saved := func() *Sidebar { return savedSidebar(t, f.model.side.file) }
		f.on("viewoptions:git")
		f.choose("Move right")
		f.settle()
		if side != DockRight {
			f.on("viewoptions:git")
			f.choose("Sidebar right")
			f.settle()
			f.on("viewoptions:git")
			f.choose("Sidebar " + dockNames[side])
			f.settle()
		}
		at := f.docked("dockcut:1")
		f.drag(at.X, at.Y+2, [2]int{at.X - 4, at.Y + 2})
		f.on("viewoptions:files")
		f.choose("Close")
		f.on("area:files") // goes to git, which has the keyboard no more
		f.settle()
		f.on("viewoptions:files")
		f.choose("Move down")
		f.settle()
		f.isArranged("git/files")
		row := f.docked("dockrow:files")
		f.drag(row.X+row.Width-20, row.Y, [2]int{row.X, row.Y + 1})
		f.settle()

		next := saved()
		if room := PaneRoom(200, 41, next); room.Cols != f.model.room.Cols || room.Rows != f.model.room.Rows {
			t.Errorf("%s: starts with %+v, had %+v", dockNames[side], room, f.model.room)
		}
		g := startSide(t, 200, 41, next, inGroups("2"))
		g.offer(&testArea{title: "Overview"}, &testArea{title: "Files"}, &testArea{title: "Git"})
		if got, want := g.onScreen(), f.onScreen(); !slices.Equal(got, want) {
			t.Errorf("%s: came back as %v, was %v", dockNames[side], got, want)
		}
		if next.Dock.Side != side {
			t.Errorf("%s: came back at %q", dockNames[side], next.Dock.Side)
		}
	}
}

// What the window has no room for comes back with the room.
func TestArrangementOutlivesASmallWindow(t *testing.T) {
	f := arranged(t, 200, 40, DockRight, "files|git/overview")
	want := f.onScreen()
	size := func(width, height int) { f.send(tea.WindowSizeMsg{Width: width, Height: height}); f.settle() }
	f.on("areabody:overview")
	size(100, 40)
	if got := f.onScreen(); !slices.Equal(got, []string{"overview {71 2 29 37}"}) {
		t.Errorf("with little width %v", got)
	}
	f.mustHave(true, "view:files", "view:git", "view:overview")
	f.snapshot("dock_together")
	f.on("view:files")
	f.on("pane:" + string(f.paneIDs()[0]))
	if got := f.onScreen(); !slices.Equal(got, []string{"files {71 2 29 37}"}) || f.shownKind() != state.KindTerminal {
		t.Errorf("the view chosen last is gone: %v", got)
	}
	f.on("area:files") // it shows, so it closes
	f.isArranged("git/overview")
	f.on("area:files")
	f.on("viewoptions")
	f.choose("Move up")
	f.isArranged("files/git/overview")
	f.press("esc")
	size(80, 40)
	f.mustHave(false, "areabody:files", "areabody:git", "areabody:overview")
	f.on("area:files")
	f.mustHave(true, "areabody:files", "view:git", "view:overview")
	f.on("view:git")
	f.on("viewclose:git")
	f.isArranged("files/overview")
	if f.shownKind() != state.KindOverview {
		t.Errorf("%s follows", f.shownKind())
	}
	size(40, 40)
	size(200, 40)
	f.on("viewoptions:overview")
	f.choose("Move right")
	f.isArranged("files|overview")
	if got := f.onScreen(); len(got) != 2 || got[0] != want[0] {
		t.Errorf("back it is %v, was %v", got, want)
	}
}

func TestKeyboardBetweenTheViews(t *testing.T) {
	// From the group of tabs on the left. The view opened last goes before the others that are as near.
	for side, steps := range map[DockSide][][2]string{
		DockRight: {{"right", "terminal"}, {"right", "files"}, {"right", "git"}, {"down", "overview"}, {"down", "overview"},
			{"left", "files"}, {"left", "terminal"}, {"right", "files"}},
		DockLeft: {{"up", "terminal"}, {"left", "git"}, {"down", "overview"}, {"right", "terminal"}, {"left", "overview"},
			{"left", "files"}, {"left", "files"}, {"right", "git"}},
		DockTop: {{"up", "files"}, {"right", "git"}, {"down", "overview"}, {"down", "terminal"}, {"up", "files"},
			{"up", "files"}, {"down", "terminal"}},
		DockBottom: {{"down", "files"}, {"right", "git"}, {"down", "overview"}, {"up", "git"}, {"up", "terminal"},
			{"down", "files"}},
	} {
		f := arranged(t, 200, 41, side, "files|git/overview")
		for i, step := range steps {
			f.model.do("focus_pane_" + step[0])
			f.settle()
			if got := cmp.Or(string(f.shownKind()), "terminal"); got != step[1] {
				t.Fatalf("%s: step %d, %s, leads to %s, want %s", dockNames[side], i, step[0], got, step[1])
			}
		}
	}
}

// The mouse reaches each view where it is, and only that one.
func TestMouseInEveryGroupOfViews(t *testing.T) {
	for side := range dockNames {
		f := start(t, 200, 40, onePane)
		areas := map[state.Kind]*testArea{state.KindOverview: {title: "Overview"}, state.KindFiles: {title: "Files"}, state.KindGit: {title: "Git"}}
		f.offer(areas[state.KindOverview], areas[state.KindFiles], areas[state.KindGit])
		f.model.side.Dock = *dockOf("files|git/overview")
		f.model.side.Dock.Side = side
		f.model.relayout()
		f.settle()
		if n := f.everySurface(dockNames[side]); n < 12 {
			t.Errorf("%s: only %d targets", dockNames[side], n)
		}
		for kind, a := range areas {
			a.take()
			at := f.docked("areabody:" + string(kind))
			f.tap(at.X+3, at.Y+2)
			f.settle()
			f.took(a, "click 3,2")
			if f.shownKind() != kind {
				t.Errorf("%s: %s has the keyboard, not %s", dockNames[side], f.shownKind(), kind)
			}
			v := f.model.View()
			if x, y := v.Cursor.X, v.Cursor.Y; x != at.X+1 || y != at.Y+1 {
				t.Errorf("%s: the cursor of %s is at %d,%d", dockNames[side], kind, x, y)
			}
		}
		for _, a := range areas {
			f.took(a)
		}
	}
}

// Diffs go to a tab from every group of views at every side.
func TestDiffsFromEveryGroupOfViews(t *testing.T) {
	for side := range dockNames {
		r := withDiffs(start(t, 200, 40, onePane))
		r.model.side.Dock = *dockOf("files|overview/git")
		r.model.side.Dock.Side = side
		r.model.relayout()
		view := r.git()
		r.shows(view, "a.go")
		r.on("viewsize")
		r.on("viewsize")
		if want := []bool{true, false, true}; !slices.Equal(view.apart, want) {
			t.Errorf("%s: was told %v, want %v", dockNames[side], view.apart, want)
		}
		r.count(1)
		r.isArranged("files|overview/git")
	}
}

// A program with the mouse gets it where it is on its own screen.
func TestTerminalsBesideTheSecondSidebar(t *testing.T) {
	for side := range dockNames {
		f := arranged(t, 160, 40, side, "files")
		for _, tile := range f.model.tiles(f.model.layout()) {
			f.show(tile.id, func(s *proto.Screen) { s.Mouse = proto.MouseButtons }, "program")
			f.server.Requests()
			f.tap(tile.inner.X+2, tile.inner.Y+3)
			got := strings.Join(f.requests(), "\n")
			for _, part := range []string{"pane.mouse", string(tile.id), `"col":2`, `"row":3`} {
				if !strings.Contains(got, part) {
					t.Errorf("%s: %s, want %s", dockNames[side], got, part)
				}
			}
		}
	}
}

func TestHiddenSidebarBesideTheSecondOne(t *testing.T) {
	for side := range dockNames {
		f := arranged(t, 160, 30, side, "files|git")
		f.model.side.Settings = func() config.SidebarSettings {
			set := config.DefaultSidebar()
			set.WhenHidden = config.SidebarGone
			return set
		}
		f.model.side.Hidden = true
		f.model.relayout()
		f.settle()
		at := f.docked("sidetoggle")
		if at.Y != 1 || side != DockLeft && at.X != 0 {
			t.Errorf("%s: the way back is at %+v", dockNames[side], at)
		}
		f.mustHave(true, "area:overview", "area:files", "area:git", "actions")
	}
}

func TestDamagedArrangements(t *testing.T) {
	files := []DockGroup{{Views: []state.Kind{"files"}, Front: "files"}}
	git := []DockGroup{{Views: []state.Kind{"git"}, Front: "git"}}
	for name, c := range map[string]struct {
		saved string
		want  Dock
	}{
		"of an earlier version": {`{"columns":[[{"views":["files"],"front":"files"}]],"width":50}`,
			Dock{Columns: [][]DockGroup{files}, Width: 50}},
		"an unknown side": {`{"columns":[[{"views":["files"]}]],"side":"behind"}`, Dock{Columns: [][]DockGroup{files}}},
		"wrong types": {`{"columns":[[{"views":["files"],"front":7,"share":"much"}]],"side":3,"width":"x","height":[],"widths":{}}`,
			Dock{Columns: [][]DockGroup{files}}},
		"a wrong view": {`{"columns":[[{"views":["files",4]}],"none",[{"views":["git"]}]],"large":7}`,
			Dock{Columns: [][]DockGroup{files, git}}},
		"sizes without sense": {`{"columns":[[{"views":["files"],"share":-3}],[{"views":["git"],"share":1e300}]],
			"widths":[0,1e-9],"height":-5}`, Dock{Columns: [][]DockGroup{files, git}}},
		"too many widths": {`{"columns":[[{"views":["files"]}],[{"views":["git"]}]],"widths":[1,1,1]}`,
			Dock{Columns: [][]DockGroup{files, git}}},
		"enormous sizes": {`{"columns":[[{"views":["files"]}],[{"views":["git"]}]],"side":"top","width":999999999,"height":999999999}`,
			Dock{Columns: [][]DockGroup{files, git}, Side: DockTop, Width: 999999999, Height: 999999999}},
	} {
		file := filepath.Join(t.TempDir(), "client.json")
		writeDock(t, file, c.saved)
		side := savedSidebar(t, file)
		if !reflect.DeepEqual(side.Dock, c.want) {
			t.Errorf("%s: %+v, want %+v", name, side.Dock, c.want)
		}
		f := startSide(t, 160, 30, side, onePane)
		f.offer(&testArea{title: "Files"}, &testArea{title: "Git"})
		f.mustHave(true, "areabody:files")
	}
}
