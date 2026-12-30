package files

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func (f *fixture) marked(name string) {
	f.t.Helper()
	e, ok := f.area.at.browser.Selected()
	if !ok || e.Name != name {
		f.t.Fatalf("marked %q, want %q\n%s", e.Name, name, strings.Join(f.screen(), "\n"))
	}
}

func TestRefreshKeepsMarkAndAsksGitAfterAChange(t *testing.T) {
	d := demo()
	f := opened(t, 90, 20, d)
	f.press(tea.Key{Code: tea.KeyEnd})
	f.marked("notes.txt")
	f.requests()
	f.refresh()
	if got := f.requests(); !slices.Equal(got, []string{api.MethodFilesList}) {
		t.Errorf("unchanged folder: %v", got)
	}
	d.set(func() {
		d.folders[key(d.root, "")] = append([]api.FileEntry{file("added.go")}, d.folders[key(d.root, "")]...)
	})
	f.refresh()
	f.see("added.go")
	f.marked("notes.txt")
	if got := f.requests(); !slices.Equal(got, []string{api.MethodFilesList, api.MethodFilesMarks}) {
		t.Errorf("changed folder: %v", got)
	}
}

func TestGitIsAskedSeldomAndWhenTheRepositoryChanges(t *testing.T) {
	d := demo()
	f := opened(t, 90, 20, d)
	f.requests()
	asked := func() (n int) {
		for _, m := range f.requests() {
			if m == api.MethodFilesMarks {
				n++
			}
		}
		return n
	}
	for range marksEvery * 2 {
		f.refresh()
	}
	if n := asked(); n != 2 {
		t.Errorf("git was asked %d times in %d refreshes", n, marksEvery*2)
	}
	d.set(func() { d.marks = map[string]string{"notes.txt": api.MarkConflict} })
	sp, _ := f.client.Tab()
	f.server.SetGit(sp.ID, api.Git{Branch: "topic"})
	f.settle()
	f.seeMark("▯ notes.txt", "!", tui.StyleFail)
	if n := asked(); n != 1 {
		t.Errorf("git was asked %d times after the event", n)
	}
}

func TestNoRequestsWhileHidden(t *testing.T) {
	f := opened(t, 90, 20, demo())
	beat := f.area.beat
	f.leave()
	f.requests()
	f.send(tickMsg{beat}, tickMsg{f.area.beat})
	sp, _ := f.client.Tab()
	f.server.SetGit(sp.ID, api.Git{Branch: "topic"})
	if got := f.requests(); slices.ContainsFunc(got, func(m string) bool { return strings.HasPrefix(m, "files.") }) {
		t.Errorf("a hidden area asked %v", got)
	}
	f.listed()
	f.see("main.go")
	// What was missed is asked for once it shows again.
	if got := f.requests(); !slices.Equal(got, []string{api.MethodTabOpen, api.MethodFilesList, api.MethodFilesMarks}) {
		t.Errorf("on the screen again: %v", got)
	}
}

func TestOneRequestAtATime(t *testing.T) {
	f := opened(t, 90, 20, demo())
	f.requests()
	// Three refreshes before any answer is taken in.
	f.send(tickMsg{f.area.beat}, tickMsg{f.area.beat}, tickMsg{f.area.beat})
	if got := f.requests(); !slices.Equal(got, []string{api.MethodFilesList}) {
		t.Errorf("asked %v", got)
	}
}

func TestOpenFileStaysWhereTheUserReads(t *testing.T) {
	d := demo()
	lines := func(first string) string {
		var b strings.Builder
		b.WriteString(first + "\n")
		for i := 2; i <= 100; i++ {
			b.WriteString("line " + strings.Repeat("x", i%7) + "\n")
		}
		return b.String()
	}
	d.files[key(d.root, "main.go")] = text(lines("package a"))
	f := opened(t, 90, 16, d)
	f.open("main.go")
	f.press(tea.Key{Code: tea.KeyPgDown}, tea.Key{Code: tea.KeyDown}, tea.Key{Code: tea.KeyDown})
	top := f.file().topLine(f.file().doc.view)
	if top == 0 {
		t.Fatal("did not scroll")
	}
	// A change of directory in the pane takes nothing away, a change of the file shows.
	d.set(func() {
		d.files[key(d.root, "main.go")] = text(lines("package changed"))
		d.folders[key("/work/other", "")] = []api.FileEntry{file("elsewhere")}
		d.root = "/work/other"
		d.files[key("/work/demo", "main.go")] = text(lines("package changed"))
	})
	f.requests()
	f.refresh()
	if got := f.requests(); !slices.Equal(got, []string{api.MethodFilesRead, api.MethodDraftRead}) {
		t.Errorf("asked %v", got)
	}
	if got := f.file().topLine(f.file().doc.view); got != top {
		t.Errorf("first line %d, was %d", got+1, top+1)
	}
	f.listed()
	f.see("elsewhere", "other")
	f.gone("docs/")
}

func TestTheListFollowsTheSpace(t *testing.T) {
	d := demo()
	f := opened(t, 90, 20, d)
	f.open("docs/")
	d.set(func() {
		d.folders[key("/work/other", "")] = []api.FileEntry{file("elsewhere")}
		d.root = "/work/other"
	})
	f.refresh()
	f.see("elsewhere")
	f.gone("guide.md", "Could not read")
}

func TestWhatIsGoneHasAMessageAndAWayBack(t *testing.T) {
	d := demo()
	f := opened(t, 90, 20, d)
	f.open("docs/")
	f.open("guide.md")
	d.set(func() { delete(d.files, key(d.root, "docs/guide.md")) })
	f.refresh()
	f.see("This file is gone.")
	d.set(func() { delete(d.folders, key(d.root, "docs")) })
	f.listed()
	f.see("Could not read this folder", "main.go")
	f.refresh()
	f.see("Could not read this folder", "main.go")

	f.press(esc)
	f.area.ShowDir([]string{"docs"})
	f.listed()
	f.see("Could not read this folder")
	f.gone("main.go")
	f.more("Top folder")
	f.see("main.go")
}

func TestEveryPlaceKeepsItsFolder(t *testing.T) {
	d := demo()
	f := opened(t, 90, 20, d)
	f.click("Hidden")
	f.open("docs/")
	first, _ := f.client.Tab()
	f.client.Send(api.MethodSpaceCreate, api.SpaceCreate{Name: "second"})
	f.settle()
	f.listed()
	f.see("main.go")
	f.gone("guide.md")
	f.client.Send(api.MethodSpaceSelect, api.Target{ID: first.ID})
	f.settle()
	f.see("guide.md", "▾ ▱ docs/")
}
