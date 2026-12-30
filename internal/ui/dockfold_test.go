package ui

import (
	"path/filepath"
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func (f *fixture) isFolded(want bool) {
	f.t.Helper()
	f.settle()
	if got := f.model.side.Dock.Folded; got != want || f.has("dockfold") == want {
		f.t.Errorf("collapsed: %t, want %t, the button shows: %t", got, want, f.has("dockfold"))
	}
}

func TestCollapsingKeepsTheViewsAndTheirPlaces(t *testing.T) {
	for _, side := range []DockSide{DockRight, DockLeft, DockTop, DockBottom} {
		f := startGroups(t, 160, 30, "1")
		f.on("area:files")
		f.on("area:git")
		f.model.shiftView(state.KindGit, dropDown)
		f.model.side.Dock.Side = side
		f.model.relayout()
		f.settle()
		dock := f.model.side.Dock.clone()
		files, git, button := f.docked("areabody:files"), f.docked("areabody:git"), f.docked("dockfold")
		if button.Width != f.model.layout().dockAt.Width || button.Y != max(files.Y+files.Height, git.Y+git.Height) {
			t.Errorf("%q: the button is at %+v", side, button)
		}

		f.on("dockfold")
		f.isFolded(true)
		if f.shownKind() != state.KindTerminal || len(f.model.layout().dock) != 0 || f.model.dockSize() != 0 {
			t.Errorf("%q: %q has the keyboard, something shows", side, f.shownKind())
		}
		if room, l := f.model.layout().panes, f.model.mainRoom(); room.Width != l.Width || room.Height != l.Height-1 {
			t.Errorf("%q: the tabs have %+v of %+v", side, room, l)
		}
		f.mustHave(true, "area:overview", "area:files", "area:git")
		f.mustHave(false, "view:files", "view:git")

		f.on("area:files")
		f.isFolded(false)
		dock.last = f.model.side.Dock.last
		if f.shownKind() != state.KindFiles || !reflect.DeepEqual(f.model.side.Dock.Columns, dock.Columns) ||
			f.docked("areabody:files") != files || f.docked("areabody:git") != git {
			t.Errorf("%q: %q came back to %+v", side, f.shownKind(), f.model.side.Dock.Columns)
		}
	}
}

func TestACollapsedSidebarOpensForEveryWayToAView(t *testing.T) {
	for name, way := range map[string]func(f *fixture){
		"an icon of a view that was not open": func(f *fixture) { f.on("area:overview") },
		"the action":                          func(f *fixture) { f.model.do("toggle_second_sidebar") },
		"the next area":                       func(f *fixture) { f.model.do("cycle_area") },
		"full width":                          func(f *fixture) { f.model.do(actFullWidth) },
		"a wider window after the narrow view": func(f *fixture) {
			f.send(tea.WindowSizeMsg{Width: 60, Height: 30})
			f.model.openArea(state.KindGit)
			f.settle()
			f.send(tea.WindowSizeMsg{Width: 160, Height: 30})
		},
	} {
		f := startGroups(t, 160, 30, "1")
		f.on("area:files")
		f.model.do("toggle_second_sidebar")
		f.isFolded(true)
		way(f)
		f.settle()
		if f.model.side.Dock.Folded || f.shownKind() == state.KindTerminal || !f.model.viewShows(f.shownKind()) {
			t.Errorf("%s: collapsed %t, %q has the keyboard", name, f.model.side.Dock.Folded, f.shownKind())
		}
	}
}

func TestCollapsingFromFullWidthAndWithWork(t *testing.T) {
	f := startGroups(t, 160, 30, "1")
	made := f.each()
	f.on("area:files")
	(*made)[0].work = WorkAtRisk
	f.on("viewsize")
	f.isLarge(true)
	f.model.do("toggle_second_sidebar")
	f.isFolded(true)
	f.isLarge(false)
	if f.model.unsaved("") != WorkAtRisk {
		t.Error("the work is gone")
	}
	f.on("area:files")
	f.isLarge(false)
	if len(*made) != 1 || f.model.unsaved("") != WorkAtRisk {
		t.Errorf("%d views were made", len(*made))
	}
}

func TestACollapsedSidebarStaysSoAfterARestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "client.json")
	f := startSide(t, 160, 12, savedSidebar(t, file), onePane)
	f.offer(&testArea{title: "Files"}, &testArea{title: "Git"})
	f.on("area:files")
	f.on("dockfold")

	next := savedSidebar(t, file)
	if !next.Dock.Folded || PaneRoom(160, 12, next).Cols != f.model.room.Cols {
		t.Fatalf("saved %+v", next.Dock)
	}
	g := startSide(t, 160, 12, next, onePane)
	g.offer(&testArea{title: "Files"}, &testArea{title: "Git"})
	g.isFolded(true)
	g.on("area:files")
	g.isFolded(false)

	writeDock(t, file, `{"columns":[[{"views":["files"]}]]}`)
	if savedSidebar(t, file).Dock.Folded {
		t.Error("a file without the field is collapsed")
	}
}
