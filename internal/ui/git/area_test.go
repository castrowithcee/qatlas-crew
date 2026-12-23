package git

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
)

func demo() *disk {
	d := newDisk()
	r := d.byName[""]
	r.changes = []api.GitChange{
		{Path: "main.go", Index: "M", Tree: "M"},
		modified("docs/guide.md"),
		{Path: "new.txt", Untracked: true},
		{Path: "bad.go", Index: "U", Tree: "U", Unmerged: true},
		{Path: "moved.go", From: "old.go", Index: "R"},
	}
	change := hunk(1, " package main", " ", "-func main() {}", "+func main() {", "+\tprintln(\"hi \u202e\x1b[31m\")", "+}")
	change.Section = "package main"
	change.NoBreak = []int{5}
	r.diffs["main.go"] = api.GitDiff{Hunks: []api.GitHunk{change, hunk(40, " a", "-b", "+c", " d")}}
	r.diffs["+main.go"] = api.GitDiff{Hunks: []api.GitHunk{hunk(1, "-old", "+new")}}
	r.diffs["docs/guide.md"] = api.GitDiff{Hunks: []api.GitHunk{hunk(1, "-# Guide", "+# The guide")}}
	r.diffs["new.txt"] = api.GitDiff{Binary: true}
	r.diffs["bad.go"] = api.GitDiff{Cut: true, OldMode: "100644", NewMode: "100755", Hunks: []api.GitHunk{hunk(1, "+x")}}
	r.diffs["+moved.go"] = api.GitDiff{}
	return d
}

func TestListDiffAndSnapshots(t *testing.T) {
	f := opened(t, 120, 24, demo())
	f.see("Conflicts", "Staged", "Changes", "Untracked", "old.go -> moved.go", "The diff is cut", "Mode 100644 is now 100755.")
	f.press(down) // staged main.go
	f.see("- old", "main.go (staged)")
	f.click("M docs/guide.md")
	f.see("- # Guide", "+ # The guide")
	f.click("new.txt")
	f.see("Binary file.")
	f.click("moved.go")
	f.see("No lines changed.")
	f.click("main.go")
	f.press(down, down) // the open side of main.go
	f.click("main.go")
	f.snapshot("list")
}

func TestOpenDiffKeys(t *testing.T) {
	f := opened(t, 120, 24, demo())
	c := f.changes()
	c.choose(slices.IndexFunc(c.entries, func(e entry) bool { return e.path == "main.go" && !e.staged }))
	f.settle()
	f.see(`println("hi \u202e\x1b[31m")`, "(no line break)", "@@ -1,6 +1,6 @@ package main")
	f.gone("\u202e")
	f.press(enter, letter('n'))
	f.see("@@ -40,4 +40,4 @@")
	f.press(letter('p'))
	f.see("package main")
	f.press(esc)
	if c.inDiff {
		t.Error("escape did not return to the list")
	}
}

func TestNarrowShowsOneAfterTheOther(t *testing.T) {
	f := opened(t, 80, 20, demo())
	f.snapshot("narrow_list")
	f.click("docs/guide.md")
	f.see("esc Back", "+ # The guide")
	f.gone("Untracked")
	f.snapshot("narrow_diff")
	f.click("esc Back")
	f.see("Untracked")
	f.press(enter)
	f.see("esc Back")
	f.press(esc)
	f.see("Untracked")
}

func TestSideBySideAndToggle(t *testing.T) {
	f := opened(t, 120, 24, demo())
	c := f.changes()
	c.choose(1) // the staged side of main.go
	c.choose(2)
	c.choose(1)
	c.choose(slices.IndexFunc(c.entries, func(e entry) bool { return e.path == "main.go" && !e.staged }))
	f.settle()
	f.snapshotArea("side_by_side", 160, 16)
	if !c.diff.Split() {
		t.Fatal("not side by side at 160 columns")
	}
	c.diff.Toggle()
	f.snapshotArea("below", 160, 16)
	if c.diff.Split() {
		t.Fatal("still side by side")
	}
	f.press(letter('v'))
	f.area.View(160, 16, true)
	if !c.diff.Split() {
		t.Error("v did not bring the sides back")
	}
	f.area.View(90, 16, true)
	f.area.View(90, 16, true)
	if c.diff.Split() || c.diff.CanSplit() {
		t.Error("side by side without room")
	}
}

func TestRightClickAndMenuOfTheDiff(t *testing.T) {
	f := opened(t, 120, 24, demo())
	f.rightClick("docs/guide.md")
	f.see("Show diff", "Copy path", "Next change")
	if c := f.changes(); c.sel.path != "docs/guide.md" {
		t.Errorf("selected %v", c.sel)
	}
	f.press(esc)
	f.press(letter('m'))
	f.see("Copy path")
}

func TestRefreshKeepsSelectionAndScroll(t *testing.T) {
	d := demo()
	r := d.byName[""]
	var long []string
	for i := range 60 {
		long = append(long, fmt.Sprintf("+line %d", i))
	}
	r.diffs["docs/guide.md"] = api.GitDiff{Hunks: []api.GitHunk{hunk(1, long...)}}
	f := opened(t, 120, 20, d)
	f.click("docs/guide.md")
	c := f.changes()
	f.press(enter, tea.Key{Code: tea.KeyPgDown})
	f.press(esc)
	f.see("line 16")
	top := f.screen()
	f.server.Requests()
	f.refresh()
	if got := f.server.Requests(); slices.ContainsFunc(got, func(q clienttest.Request) bool { return q.Method == api.MethodGitDiff }) {
		t.Errorf("an unchanged status asked for a diff: %v", got)
	}
	// A new file above the selection and new lines above the top one.
	d.set(func() {
		r.changes = append([]api.GitChange{modified("a.go")}, r.changes...)
		r.stamp++
		r.diffs["a.go"] = api.GitDiff{}
		r.diffs["docs/guide.md"] = api.GitDiff{Hunks: []api.GitHunk{hunk(1, append([]string{"+first", "+second"}, long...)...)}}
	})
	f.refresh()
	if c.sel.path != "docs/guide.md" {
		t.Errorf("selected %v", c.sel)
	}
	f.see("a.go", "line 16")
	after := f.screen()
	for y := range top {
		if strings.Contains(top[y], "+ line 16") && !strings.Contains(after[y], "+ line 16") {
			t.Errorf("the diff jumped\n%s", strings.Join(after, "\n"))
		}
	}
	// The selected entry vanishes: a neighbour takes its place.
	at := c.selected()
	d.set(func() {
		r.changes = slices.DeleteFunc(r.changes, func(ch api.GitChange) bool { return ch.Path == "docs/guide.md" })
	})
	f.refresh()
	if c.selected() != at {
		t.Errorf("selection went to %d, was at %d", c.selected(), at)
	}
}

func TestDiffInPartsAndOneRequestAtATime(t *testing.T) {
	d := demo()
	d.part = 3
	f := start(t, 120, 24, d)
	f.click("Git")
	c := f.changes()
	c.choose(slices.IndexFunc(c.entries, func(e entry) bool { return e.path == "main.go" && !e.staged }))
	f.server.Requests()
	f.settle()
	f.see("println", "@@ -40,4 +40,4 @@", "+ c")
	if n := len(c.diff.Draw(90, 100)); n != 12 {
		t.Errorf("%d rows, want two heads and ten lines", n)
	}
	c.refresh()
	c.refresh()
	if got := f.server.Requests(); len(got) > 0 {
		f.settle()
	}
	f.settle()
	n := 0
	for _, q := range f.server.Requests() {
		if q.Method == api.MethodGitStatus {
			n++
		}
	}
	if n > 1 {
		t.Errorf("%d status requests at once", n)
	}
}

func TestLateAnswersAreDropped(t *testing.T) {
	d := demo()
	f := opened(t, 120, 24, d)
	c := f.changes()
	guide := slices.IndexFunc(c.entries, func(e entry) bool { return e.path == "docs/guide.md" })
	staged := slices.IndexFunc(c.entries, func(e entry) bool { return e.path == "main.go" && e.staged })
	// Two selections before the first answer comes.
	c.choose(guide)
	c.choose(staged)
	f.settle()
	f.see("- old")
	f.gone("The guide")

	d.set(func() {
		d.repos = []string{"", "lib"}
		d.byName["lib"] = &repo{changes: []api.GitChange{modified("lib.go")}, diffs: map[string]api.GitDiff{
			"lib.go": {Hunks: []api.GitHunk{hunk(1, "+lib")}},
		}}
	})
	f.area.loadRepos(f.area.at)
	f.settle()
	c.refresh() // still open while the repository changes
	f.area.pick(repoMsg{f.area.at, "lib"})
	f.settle()
	f.see("lib.go", "lib  Changes")
	f.gone("guide.md")
}

func TestRepoMenuNamesTheOneAround(t *testing.T) {
	d := demo()
	d.root, d.repos = "/work/outer/demo", []string{"..", "nested"}
	d.byName[".."] = d.byName[""]
	f := opened(t, 120, 24, d)
	f.see("outer  Changes")
	f.click("outer  Changes")
	f.see("outer (shown)", "nested")
}

func TestRefreshKeepsTheSelectedRowOfALongList(t *testing.T) {
	d := newDisk()
	r := d.byName[""]
	for i := range 40 {
		r.changes = append(r.changes, modified(fmt.Sprintf("file%02d", i)))
		r.diffs[fmt.Sprintf("file%02d", i)] = api.GitDiff{}
	}
	f := opened(t, 120, 20, d)
	f.screen() // the list knows its height once drawn
	f.press(tea.Key{Code: tea.KeyPgDown}, tea.Key{Code: tea.KeyPgDown}, down)
	name := f.changes().sel.path
	_, y := f.find("> M " + name)
	d.set(func() {
		r.changes = append([]api.GitChange{modified("aaa"), modified("bbb")}, r.changes...)
		r.diffs["aaa"], r.diffs["bbb"] = api.GitDiff{}, api.GitDiff{}
	})
	f.refresh()
	if _, now := f.find("> M " + name); now != y {
		t.Errorf("the selected row moved from %d to %d", y, now)
	}
}

func TestMouseScrollsAndAHiddenAreaCatchesUp(t *testing.T) {
	d := demo()
	var long []string
	for i := range 80 {
		long = append(long, fmt.Sprintf("+line %d", i))
	}
	d.byName[""].diffs["docs/guide.md"] = api.GitDiff{Hunks: []api.GitHunk{hunk(1, long...)}}
	f := opened(t, 120, 20, d)
	f.click("docs/guide.md")
	x, y := f.find("▐")
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}) // its command waits for a long press
	f.send(
		tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: 19}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: 19})
	f.see("line 79")
	f.send(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: x - 5, Y: y + 2})
	f.gone("line 79")

	// Closed while the diff is on its way: the answer is dropped, opening again asks anew.
	c := f.changes()
	c.choose(0)
	c.choose(slices.IndexFunc(c.entries, func(e entry) bool { return e.path == "docs/guide.md" }))
	x, y = f.find("Git")
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
	f.click("Git")
	f.refresh()
	f.see("+ line 0")
}
