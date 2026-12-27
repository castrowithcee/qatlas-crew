package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// kindAt is what the active tab shows, and the folder if it is not that of the space.
func (b *besideRig) kindAt() string {
	b.settle()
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

func TestAreasOfTheFolderOfAMirror(t *testing.T) {
	b := newBeside(t)
	b.each()
	b.openMirror()
	for _, kind := range []state.Kind{state.KindOverview, state.KindFiles, state.KindGit} {
		b.model.selectTab(b.mirrorTab)
		b.isMirror()
		b.stand(api.PaneGit{Git: &api.Git{Branch: "topic", Files: 3}})
		b.on("area:" + string(kind))
		b.wantKind(string(kind) + " /there")
		if name := TabName(b.client, b.space("here"), b.active()); name != kindTitle(kind)+" · there" {
			t.Errorf("called %q", name)
		}
		if got := b.model.terminal(); got != b.pane {
			t.Errorf("goes with %s", got)
		}
		b.model.toTerminal()
		b.isMirror()
	}
	// The space has its own beside them, and from each the others are for the same folder.
	b.model.selectTab(b.own.ID)
	b.settle()
	b.opens(state.KindFiles)
	b.wantKind("files")
	b.opens(state.KindGit)
	b.wantKind("git")
	b.model.selectTab(b.mirrorTab)
	b.settle()
	b.opens(state.KindGit)
	b.opens(state.KindFiles)
	b.wantKind("files /there")
	if n := len(b.space("here").Tabs); n != 7 {
		t.Errorf("%d tabs", n)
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
		files := b.active().ID
		areaHost{b.model, b.model.activeArea()}.OpenFile(api.FilesAt{Root: root, Path: "main.go"}, FileSpot{})
		b.wantKind("file " + root)
		b.opens(state.KindGit)
		b.wantKind("git /there")
		b.model.selectTab(b.space("here").ShowingSame(state.Content{Kind: state.KindFile, Dir: root, Path: "main.go"}, "").ID)
		b.settle()
		b.opens(state.KindFiles)
		b.isAt(files)
	}
}

func TestAreaOfAMirrorComesBackWithItsWork(t *testing.T) {
	b := newBeside(t)
	made := b.each()
	b.openMirror()
	b.opens(state.KindGit)
	a, tab := (*made)[0], b.active().ID
	a.work = WorkAtRisk
	b.server.Change(func(s *state.Session) { _ = s.CloseTab(tab) })
	b.settle()
	b.press("enter") // Open again
	b.wantKind("git /there")
	if b.model.activeArea().Area != Area(a) {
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
