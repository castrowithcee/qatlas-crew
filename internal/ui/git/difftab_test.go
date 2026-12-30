package git

import (
	"slices"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var up = tea.Key{Code: tea.KeyUp}

// besideTabs starts with the view in the second sidebar, beside a terminal.
func besideTabs(t *testing.T, width, height int, d *disk, lacks ...string) *fixture {
	t.Helper()
	f := start(t, width, height, d, lacks...)
	f.click("⎇")
	f.see("main.go")
	return f
}

// kinds are what the tabs of the space show.
func (f *fixture) kinds() (out []state.Kind) {
	sp, _ := f.client.Tab()
	for _, t := range sp.Tabs {
		out = append(out, t.Kind)
	}
	return out
}

func (f *fixture) hasTabs(want ...state.Kind) {
	f.t.Helper()
	if got := f.kinds(); !slices.Equal(got, want) {
		f.t.Fatalf("tabs of kinds %q, want %q", got, want)
	}
}

// diffShows checks what the tab for diffs is about.
func (f *fixture) diffShows(want key) {
	f.t.Helper()
	if f.diff == nil {
		f.t.Fatal("no tab for diffs")
	}
	got := f.diff.one.key
	if c, ok := f.diff.current().(*changes); ok {
		if got = c.sel; got != f.diff.one.key || c.doc.key != got || !c.doc.whole {
			f.t.Fatalf("shows %+v with the diff of %+v, was given %+v", got, c.doc.key, f.diff.one.key)
		}
	}
	if got != want {
		f.t.Fatalf("the tab shows %+v, want %+v", got, want)
	}
}

func TestClicksInGitUseOneTab(t *testing.T) {
	f := besideTabs(t, 160, 24, demo())
	f.hasTabs("")
	f.click("M docs/guide.md")
	f.hasTabs("", state.KindDiff)
	f.see("± guide.md ×", "+ # The guide", "Untracked") // the list stays
	f.snapshot("diff_tab")
	f.click("? new.txt")
	f.see("± new.txt ×", "Binary file.")
	f.gone("The guide")
	f.click("M main.go")
	f.see("main.go (staged)", "- old")
	f.hasTabs("", state.KindDiff)

	// It is the same one after it went to another group, out of sight there, and with the keyboard at a terminal.
	sp, tab := f.client.Tab()
	f.client.Act(api.MethodStackSplitTab, api.StackSplitTab{Tab: tab.ID, Stack: tab.Stack, Direction: api.Right})
	f.settle()
	home := sp.Tabs[0].ID
	f.client.Act(api.MethodTabSelect, api.Target{ID: home})
	f.settle()
	f.click("M docs/guide.md")
	f.diffShows(key{path: "docs/guide.md"})
	if _, at := f.client.Tab(); at.ID != home {
		t.Error("a tab in sight took the place of the active one")
	}
	f.client.Act(api.MethodStackMoveTab, api.StackMoveTab{Tab: tab.ID, Stack: f.client.Stack(), Index: 1})
	f.settle()
	f.client.Act(api.MethodTabSelect, api.Target{ID: home})
	f.settle()
	f.click("? new.txt")
	f.see("Binary file.")
	f.hasTabs("", state.KindDiff)

	// Closed, the next click brings a new one.
	f.client.Act(api.MethodTabClose, api.Target{ID: tab.ID})
	f.settle()
	f.hasTabs("")
	f.click("M docs/guide.md")
	f.hasTabs("", state.KindDiff)
	f.see("+ # The guide")
}

func TestArrowsInTheListGoThroughTheDiffs(t *testing.T) {
	f := besideTabs(t, 160, 24, demo())
	f.press(down) // changes no tab before there is one
	f.hasTabs("")
	f.click("! bad.go")
	f.diffShows(key{path: "bad.go"}) // which is a new tab, and yet the list has the keyboard
	for _, want := range []key{{path: "main.go", staged: true}, {path: "moved.go", staged: true}, {path: "main.go"}} {
		f.press(down)
		f.diffShows(want)
	}
	f.press(up, up)
	f.diffShows(key{path: "main.go", staged: true})

	// Faster than the answers, also while the tab is still on its way.
	_, tab := f.client.Tab()
	f.client.Act(api.MethodTabClose, api.Target{ID: tab.ID})
	f.settle()
	f.click("demo  main") // the terminal has the keyboard now
	for _, k := range []tea.Key{enter, down, enter, down, down, enter, up, down} {
		f.send(tea.KeyPressMsg(k))
	}
	f.settle()
	f.hasTabs("", state.KindDiff)
	f.diffShows(f.changes().sel)
	if f.changes().sel != (key{path: "docs/guide.md"}) {
		t.Errorf("selected %+v", f.changes().sel)
	}
	f.see("guide.md ×", "+ # The guide")

	f.press(esc) // the list gives the keyboard to the tab beside it
	f.press(space)
	f.sent()
	if len(f.diff.current().(*changes).diff.Marks()) == 0 {
		t.Error("the tab did not get the key")
	}
}

func TestStageFromTheTab(t *testing.T) {
	d := staged()
	d.byName[""].changes[1].Revision = "r-guide"
	f := besideTabs(t, 160, 24, d)
	f.click("M docs/guide.md")
	f.click("+ # The guide")
	f.click("Stage lines")
	f.sent(`"path":"docs/guide.md","revision":`)
	f.press(letter('S'))
	f.sent(`"lines":[{"hunk":0,"line":0},{"hunk":0,"line":1}]`)
	f.rightClick("+ # The guide")
	f.see("Stage line", "Stage hunk", "Stage file", "Discard changes")
	f.gone("Commit...", "Stage all", "History of this file")
	f.press(esc)

	// All of the file goes to the other side, in the tab and without a refresh in the list too.
	d.set(func() {
		d.byName[""].changes[1] = api.GitChange{Path: "docs/guide.md", Index: "M", Revision: "r-staged"}
	})
	d.set(func() {
		d.byName[""].diffs["+docs/guide.md"] = api.GitDiff{Hunks: []api.GitHunk{hunk(1, "+all of it")}}
	})
	f.click("+ Stage")
	f.sent(`git.stage {"space":"` + string(f.diff.at.tab) + `","path":"docs/guide.md","revision":"r-guide"}`)
	want := key{path: "docs/guide.md", staged: true}
	f.diffShows(want)
	if got := f.changes().sel; got != want {
		t.Errorf("the list is at %+v", got)
	}
	f.see("guide.md (staged)", "+ all of it", "Unstage")
	f.press(esc) // to the terminal, and the tab stays
	f.hasTabs("", state.KindDiff)
}

// closeView clicks the sign at the end of the tab of a view.
func (f *fixture) closeView(tab string) {
	f.t.Helper()
	x, y := f.find(tab)
	x += utf8.RuneCountInString(tab) - 1
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
}

// What the list does to the shown file shows in the tab.
func TestTheTabFollowsWhatTheListDoes(t *testing.T) {
	d := staged()
	f := besideTabs(t, 160, 24, d)
	f.click("M docs/guide.md")
	d.set(func() { d.byName[""].changes = slices.Delete(d.byName[""].changes, 1, 2) })
	f.press(space)
	f.sent(api.MethodGitStage)
	f.diffShows(f.changes().sel) // a neighbour takes its place
	f.gone("The guide")

	// Without the list the tab stays with its file.
	f.click("M main.go")
	f.closeView("⎇ Git  ×")
	d.set(func() { d.byName[""].changes = d.byName[""].changes[1:] })
	f.send(tickMsg{0})
	f.diff.reread(f.diff.at)
	f.settle()
	f.see("No changes are left in this file", "± main.go")
	f.gone("Stage", "- old")
	f.press(letter('m'), letter('s'), space)
	f.sent()
}

func TestACommitInTheTab(t *testing.T) {
	d := demo()
	d.commits = 30
	f := besideTabs(t, 160, 24, d)
	f.press(letter('2'))
	f.see("Commit number 30")
	f.click("Commit number 29")
	f.hasTabs("", state.KindDiff)
	f.see("± 0000029 ×", "Why it was done,", "R docs/old.md -> docs/new.md", "+ in main.go", "Commit number 30")
	f.snapshot("commit_tab_160")
	f.press(down)
	f.diffShows(key{commit: commitID(28)})
	f.see("0000028 ×", "+ in main.go")

	// One commit is asked for at a time, and the last one shows.
	f.server.Requests()
	for range 9 {
		f.send(tea.KeyPressMsg(down))
	}
	f.settle()
	f.diffShows(key{commit: commitID(19)})
	f.see("0000019 ×", "Commit number 19")
	asked := slices.DeleteFunc(f.methods(), func(m string) bool { return m != api.MethodGitCommit })
	if len(asked) == 0 || len(asked) == 9 {
		t.Errorf("asked for %d commits", len(asked))
	}

	f.click("docs/new.md")
	f.see("+ in docs/new.md")
	f.press(enter, esc)
	f.hasTabs("", state.KindDiff)
	f.rightClick("docs/new.md")
	f.see("Copy hash", "Copy path")
	f.gone("History of this file", "Back")
	f.press(esc)
	f.click("‹ Changes")
	f.diffShows(key{commit: commitID(19)})
	f.click("M docs/guide.md")
	f.diffShows(key{path: "docs/guide.md"})
	f.hasTabs("", state.KindDiff)
}

// In little width the files stand above the diff.
func TestACommitInANarrowTab(t *testing.T) {
	d := demo()
	d.commits = 3
	f := besideTabs(t, 120, 24, d)
	f.press(letter('2'))
	f.press(enter)
	f.see("0000003", "Commit number 3", "+ in main.go")
	f.snapshot("commit_tab_120")
	f.click("docs/new.md")
	f.see("+ in docs/new.md", "M main.go")
	f.press(up)
	f.see("+ in main.go")
	f.press(esc)
	f.press(enter) // of the terminal
	f.hasTabs("", state.KindDiff)
	h := f.diff.current().(*history)
	if h.commit == nil || h.commit.inDiff {
		t.Error("escape did not give the keyboard back")
	}
}

// After a restart, or in a client that has chosen nothing, there is nothing to show.
func TestTheTabWithoutAChoice(t *testing.T) {
	f := start(t, 160, 24, demo())
	sp, _ := f.client.Tab()
	f.client.OpenTab(api.TabOpen{Kind: state.KindDiff, Space: sp.ID}, func(_ api.TabOpened, err error) {
		if err != nil {
			t.Error(err)
		}
	})
	f.settle()
	f.see("± Diff ×", "Choose a change or a commit in Git to see it here.")
	f.press(letter('s'), letter('v'), letter('m'), letter('2'), enter, space)
	f.rightClick("Choose a change")
	f.send(tickMsg{f.diff.beat})
	f.settle()
	f.sent()
	f.click("⎇") // which selects the first change, but that is no choice
	f.see("Choose a change")
	f.click("M docs/guide.md")
	f.see("± guide.md ×", "+ # The guide")
	f.hasTabs("", state.KindDiff)
}

func TestAnOlderServerKeepsDiffsInTheView(t *testing.T) {
	d := demo()
	d.commits = 3
	f := besideTabs(t, 160, 24, d, proto.CapTabDiffs)
	f.click("M docs/guide.md")
	f.hasTabs("")
	f.see("‹ Changes", "+ # The guide")
	f.gone("Untracked")
	f.press(esc)
	f.see("Untracked")
	f.press(letter('2'))
	f.press(enter)
	f.see("‹ History", "Why it was done,")
	f.hasTabs("")
}

func TestInFullWidthDiffsNeedNoTab(t *testing.T) {
	d := demo()
	d.commits = 3
	f := besideTabs(t, 160, 24, d)
	f.click("□")
	f.click("M docs/guide.md")
	f.see("+ # The guide", "Untracked")
	f.click("new.txt")
	f.press(letter('2'))
	f.press(enter)
	f.see("‹ History", "+ in main.go")
	f.hasTabs("")

	// Beside the terminals again it is a list only, and a tab from before goes on with what was chosen.
	f.press(esc, esc, letter('1'))
	f.click("With terminal")
	f.gone("Binary file.")
	f.press(enter)
	f.see("± new.txt", "Binary file.")
	f.click("□")
	f.click("M docs/guide.md")
	f.click("With terminal")
	f.see("± guide.md", "+ # The guide")
	f.hasTabs("", state.KindDiff)
}

func TestDiffsOfAnotherRepository(t *testing.T) {
	d := demo()
	d.repos = []string{"", "lib"}
	d.byName["lib"] = &repo{changes: []api.GitChange{modified("main.go")},
		diffs: map[string]api.GitDiff{"main.go": {Hunks: []api.GitHunk{hunk(1, "+of the lib")}}}}
	f := besideTabs(t, 160, 24, d)
	f.click("M main.go")
	f.see("- old")
	f.press(letter('r'), down, enter)
	f.diffShows(key{path: "main.go", staged: true}) // until something is chosen there
	f.click("M main.go")
	f.diffShows(key{path: "main.go"})
	f.see("+ of the lib", "lib  main.go")
	f.hasTabs("", state.KindDiff)
}
