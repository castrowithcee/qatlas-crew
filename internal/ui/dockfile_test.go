package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func savedSidebar(t *testing.T, file string) *Sidebar {
	t.Helper()
	side, err := LoadSidebar(file)
	if err != nil {
		t.Fatal(err)
	}
	side.Narrow = func() int { return 0 }
	return side
}

func TestSecondSidebarComesBack(t *testing.T) {
	file := filepath.Join(t.TempDir(), "client.json")
	saved := func() Dock { return savedSidebar(t, file).Dock }
	f := startSide(t, 160, 12, savedSidebar(t, file), onePane)
	f.offer(&testArea{title: "Files"}, &testArea{title: "Git"})
	f.on("area:files")
	f.on("area:git")
	f.on("view:files")
	want := Dock{Columns: [][]DockGroup{{{Views: []state.Kind{state.KindFiles, state.KindGit}, Front: state.KindFiles}}}}
	if got := saved(); !reflect.DeepEqual(got, want) {
		t.Fatalf("saved %+v", got)
	}
	// Only the end of a drag is saved.
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: 115, Y: 5}, tea.MouseMotionMsg{Button: tea.MouseLeft, X: 100, Y: 5})
	if got := saved().Width; got != 0 {
		t.Errorf("saved %d while dragging", got)
	}
	f.letGo(100, 5)
	want.Width = 60
	if got := saved(); !reflect.DeepEqual(got, want) {
		t.Fatalf("saved %+v", got)
	}

	// The next client of the same size tells the server of the same room, with the keyboard at the terminal.
	next := savedSidebar(t, file)
	if room := PaneRoom(160, 12, next); room != PaneRoom(160, 12, f.model.side.Sidebar) || room.Cols != f.model.room.Cols {
		t.Errorf("starts with %+v, had %+v", room, f.model.room)
	}
	g := startSide(t, 160, 12, next, onePane)
	files := &testArea{title: "Files"}
	g.offer(files, &testArea{title: "Git"})
	g.mustHave(true, "areabody:files", "view:git")
	g.took(files, "shown")
	if g.shownKind() != state.KindTerminal || !reflect.DeepEqual(next.Dock, want) {
		t.Errorf("%q has the keyboard, the sidebar is %+v", g.shownKind(), next.Dock)
	}

	g.on("viewclose:files")
	g.on("viewclose:git")
	if got := saved(); len(got.Columns) != 0 || got.Width != 60 {
		t.Errorf("saved %+v", got)
	}
}

func writeDock(t *testing.T, file, dock string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(`{"format":1,"data":{"dock":`+dock+`}}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSavedSecondSidebarIsChecked(t *testing.T) {
	for name, c := range map[string]struct {
		saved string
		want  Dock
	}{
		"unknown kinds and doubles": {
			`{"columns":[[{"views":["git","later","git"],"front":"later"}],[{"views":["git","files"],"front":"files"}]]}`,
			Dock{Columns: [][]DockGroup{{{Views: []state.Kind{"git"}, Front: "git"}},
				{{Views: []state.Kind{"files"}, Front: "files"}}}},
		},
		"empty groups and columns": {
			`{"columns":[[{}],[],[{"views":["later"]},{"views":["overview"]}]],"width":-4}`,
			Dock{Columns: [][]DockGroup{{{Views: []state.Kind{"overview"}, Front: "overview"}}}},
		},
		"nothing left": {`{"columns":[[{"views":[""]}]],"width":50}`, Dock{Columns: [][]DockGroup{}, Width: 50}},
	} {
		file := filepath.Join(t.TempDir(), "client.json")
		writeDock(t, file, c.saved)
		if got := savedSidebar(t, file).Dock; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}
