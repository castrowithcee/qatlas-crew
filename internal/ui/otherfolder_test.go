package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// kindAt is what has the keyboard, and the folder if it is not that of the space.
func (b *besideRig) kindAt() string {
	b.settle()
	if k := b.model.viewWithKeys(); k != "" {
		if a := b.model.activeArea(); a.Away {
			return string(k) + " " + a.Dir
		}
		return string(k)
	}
	_, tab := b.client.Tab()
	if tab.Away || tab.Kind == state.KindFile {
		return string(tab.Kind) + " " + tab.Dir
	}
	return string(tab.Kind)
}

func (b *besideRig) wantKind(want string) {
	b.t.Helper()
	if got := b.kindAt(); got != want {
		b.t.Errorf("shows %q, want %q", got, want)
	}
}

func TestViewsOfTheFolderOfAMirror(t *testing.T) {
	b := newBeside(t)
	made := b.each()
	b.openMirror()
	b.stand(api.PaneGit{Git: &api.Git{Branch: "topic", Files: 3}})
	for _, kind := range []state.Kind{state.KindOverview, state.KindFiles, state.KindGit} {
		b.on("area:" + string(kind))
		b.wantKind(string(kind) + " /there")
		if got := b.model.terminal(); got != b.pane {
			t.Errorf("goes with %s", got)
		}
		if a := (*made)[len(*made)-1]; a.place != (AreaShown{b.space("here").ID, b.mirrorTab}) {
			t.Errorf("%s is about %+v", kind, a.place)
		}
		b.press("esc")
		b.isMirror()
	}
	// The space has its own beside them, and coming back finds those of before.
	b.model.selectTab(b.own.ID)
	b.settle()
	for _, kind := range []state.Kind{state.KindFiles, state.KindGit} {
		b.opens(kind)
		b.wantKind(string(kind))
	}
	b.model.selectTab(b.mirrorTab)
	b.settle()
	for _, kind := range []state.Kind{state.KindFiles, state.KindGit} {
		b.opens(kind)
		b.wantKind(string(kind) + " /there")
	}
	if n := len(b.space("here").Tabs); n != 2 || len(*made) != 5 {
		t.Errorf("%d tabs, %d views", n, len(*made))
	}
	// The folder of the space is not another one for being that of an agent.
	b.describe("/work")
	b.server.Describe(api.Pane{ID: b.own.Pane.ID, Status: api.StatusRunning, Dir: "/work"})
	b.opens(state.KindFiles)
	b.wantKind("files")
}

// A shell beside may go through many folders, whose views do not pile up.
func TestViewsOfPassedFoldersEnd(t *testing.T) {
	b := newBeside(t)
	b.each()
	b.openMirror()
	b.opens(state.KindGit)
	b.model.activeArea().Area.(*workArea).work = WorkAtRisk
	for _, dir := range []string{"/a", "/b", "/c", "/d", "/e"} {
		b.describe(dir)
		b.wantKind("git " + dir)
	}
	if n := len(b.model.areas.tabs); n != 3 || b.model.unsaved("") != WorkAtRisk {
		t.Errorf("%d views in place of the one with work, that of now and the last one, work %d", n, b.model.unsaved(""))
	}
}

func (b *besideRig) active() *state.Tab {
	_, tab := b.client.Tab()
	return tab
}

// TestFileOfAMirrorAndBack also where the file is not below the folder of the agent, which the user can go up from.
func TestFileOfAMirrorAndBack(t *testing.T) {
	for _, root := range []string{"/there", "/"} {
		b := newBeside(t)
		b.each()
		b.openMirror()
		b.opens(state.KindFiles)
		files := b.model.activeArea()
		areaHost{b.model, files}.OpenFile(api.FilesAt{Root: root, Path: "main.go"}, FileSpot{})
		b.wantKind("file " + root)
		b.opens(state.KindGit)
		b.wantKind("git /there")
		b.opens(state.KindFiles)
		if b.model.activeArea() != files {
			t.Error("the files are not those of before")
		}
	}
}

func TestTabOfAMirrorComesBackWithItsWork(t *testing.T) {
	b := newBeside(t)
	made := b.each()
	b.openMirror()
	b.opensTab(state.KindGit)
	b.wantKind("git /there")
	a, tab := (*made)[0], b.active().ID
	a.work = WorkAtRisk
	b.server.Change(func(s *state.Session) { _ = s.CloseTab(tab) })
	b.settle()
	b.press("enter") // Open again
	b.wantKind("git /there")
	if now := b.model.activeArea(); now == nil || now.Area != Area(a) || !now.docked() {
		t.Error("not with its work")
	}
}

func TestStandOfAMirror(t *testing.T) {
	b := newBeside(t)
	b.each()
	b.server.SetFolder(b.space("here").ID, api.GitFolder{})
	b.server.SetFolder(b.space("there").ID, api.GitFolder{})
	b.server.SetGit(b.space("here").ID, api.Git{Branch: "main", Files: 1})
	b.server.SetGit(b.space("there").ID, api.Git{Branch: "far", Files: 2})
	b.openMirror()
	head := func(want string, files int) {
		t.Helper()
		if got, n := b.model.gitHead(); got != want || n != files {
			t.Errorf("stands at %s with %d, want %s with %d", got, n, want, files)
		}
	}
	head("far", 2) // until the server has told about the folder of the agent
	b.stand(api.PaneGit{Git: &api.Git{Branch: "topic", Files: 5}})
	head("topic", 5)
	if row := b.statusRow(); !strings.Contains(row, "topic") {
		t.Errorf("status %q", row)
	}
	b.on("status:repo")
	b.wantKind("git /there")
	b.stand(api.PaneGit{})
	if got := b.model.offered(); !slices.Equal(got, []state.Kind{state.KindFiles, state.KindGit}) {
		t.Errorf("offers %v", got) // git, because it is open
	}
	b.model.selectTab(b.own.ID)
	b.settle()
	head("main", 1)
}
