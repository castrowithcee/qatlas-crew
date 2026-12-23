package git

import (
	"encoding/json"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
)

var (
	pgdown = tea.Key{Code: tea.KeyPgDown}
	end    = tea.Key{Code: tea.KeyEnd}
)

func (f *fixture) history() *history { return f.area.current().(*history) }

// logs are the pages of the history asked for since the last call.
func (f *fixture) logs() (all []api.GitLogRead) {
	for _, q := range f.server.Requests() {
		if q.Method == api.MethodGitLog {
			all = append(all, decode[api.GitLogRead](json.RawMessage(q.Params)))
		}
	}
	return all
}

func (f *fixture) selectedCommit() string {
	l := f.history().log
	return l.all[l.sel].ID
}

func withHistory(t *testing.T, width, height, commits int) (*fixture, *disk) {
	t.Helper()
	d := demo()
	d.commits = commits
	d.branches = []api.GitBranch{
		{Name: "origin/main", Remote: true, When: d.now.Add(-48 * 3600e9).UnixMilli(), Subject: "Published"},
		{Name: "main", Current: true, Upstream: "origin/main", Ahead: 2, Behind: 1,
			When: d.now.Add(-5 * 60e9).UnixMilli(), Subject: "Newest work"},
		{Name: "old/\u202eidea", Upstream: "origin/old", Gone: true, When: d.now.AddDate(-1, 0, 0).UnixMilli(), Subject: "Left"},
	}
	f := opened(t, width, height, d)
	return f, d
}

func TestHistoryLoadsPageByPage(t *testing.T) {
	f, _ := withHistory(t, 120, 24, 100000)
	f.click("History")
	f.see("Commit number 100000", "(HEAD -> main)")
	if got := f.logs(); len(got) != 1 || got[0].Limit != commitsPage || got[0].Skip != 0 {
		t.Fatalf("asked for %v", got)
	}
	f.press(pgdown, pgdown, pgdown, pgdown, pgdown)
	if got := f.logs(); len(got) != 1 || got[0].Skip != commitsPage-1 {
		t.Fatalf("asked for %v", got)
	}
	f.press(end)
	if got, n := f.logs(), len(f.history().log.all); len(got) != 1 || n != 3*commitsPage {
		t.Fatalf("%d commits after %v", n, got)
	}
	for range 10 {
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 60, Y: 10})
	}
	f.settle()
	if n := len(f.history().log.all); n > 4*commitsPage {
		t.Errorf("%d commits loaded", n)
	}
}

func TestNewCommitsDoNotMoveTheSelection(t *testing.T) {
	f, d := withHistory(t, 120, 24, 5000)
	f.press(letter('2'))
	for range 5 {
		f.press(end)
	}
	f.press(tea.Key{Code: tea.KeyUp}, tea.Key{Code: tea.KeyUp})
	id := f.selectedCommit()
	_, y := f.find("> " + id[:7])
	loaded := len(f.history().log.all)
	f.logs()
	d.set(func() { d.commits += 3 })
	f.refresh()
	if got := f.logs(); len(got) > loaded/commitsPage+1 {
		t.Errorf("%d pages for three commits", len(got))
	}
	if f.selectedCommit() != id || len(f.history().log.all) != loaded+3 {
		t.Errorf("selected %s of %d commits", f.selectedCommit()[:7], len(f.history().log.all))
	}
	if _, now := f.find("> " + id[:7]); now != y {
		t.Errorf("the row moved from %d to %d", y, now)
	}
	// Near the top only the first page is read again.
	f.press(tea.Key{Code: tea.KeyHome})
	id = f.selectedCommit()
	d.set(func() { d.commits++ })
	f.logs()
	f.refresh()
	if got := f.logs(); len(got) != 1 || f.selectedCommit() != id || f.history().log.all[0].ID != commitID(d.commits) {
		t.Errorf("after %v selected %s", got, f.selectedCommit()[:7])
	}
	// An unchanged history is not read again.
	f.refresh()
	if got := f.logs(); len(got) != 0 {
		t.Errorf("asked for %v", got)
	}
}

func TestCommitContentAndFileFilter(t *testing.T) {
	f, d := withHistory(t, 120, 24, 40)
	d.set(func() { d.part = 2 })
	f.click("History")
	f.click("Commit number 39")
	f.see("Why it was done,", `in two lines \u202e.`, "Only 2 of 3 files.", "R docs/old.md", "+ in main.go", "+ lines")
	f.snapshot("commit")
	f.press(down)
	f.see("+ in docs/new.md")
	f.rightClick("R docs/old.md")
	f.see("History of this file", "Copy hash")
	f.click("History of this file")
	f.see("File: docs/new.md", "esc All files", "Commit number 40")
	f.gone("Commit number 39")
	f.snapshot("history_of_file")
	f.click("esc All files")
	f.see("Commit number 39")
	f.gone("File:")
	f.press(enter)
	f.see("esc Back")
	f.press(esc)
	f.see("Commit number 39")

	// From the list of changes, then the keyboard alone.
	f.press(letter('1'))
	f.rightClick("docs/guide.md")
	f.click("History of this file")
	f.see("File: docs/guide.md")
	f.press(esc)
	f.gone("File:")
}

func TestNarrowHistory(t *testing.T) {
	f, _ := withHistory(t, 70, 20, 40)
	f.press(letter('2'))
	f.snapshot("narrow_history")
	f.press(enter)
	f.snapshot("narrow_commit")
	f.click("M main.go")
	f.see("+ in main.go")
	f.gone("Why it was done")
	f.click("esc Back")
	f.see("Why it was done")
}

func TestBranches(t *testing.T) {
	f, d := withHistory(t, 120, 20, 40)
	f.click("Branches")
	f.see("* main", "↑2 ↓1", "gone", `old/\u202eidea`, "remote origin/main", "Only 3 of 4 branches.", "12mo")
	f.snapshot("branches")
	f.press(down)
	id := f.area.current().(*branches)
	d.set(func() {
		d.branches = append([]api.GitBranch{{Name: "new", When: d.now.UnixMilli(), Subject: "Fresh"}}, d.branches...)
	})
	f.refresh()
	if got := id.all.Branches[id.sel].Name; got != "old/\u202eidea" {
		t.Errorf("selected %q", got)
	}
	f.server.Requests()
	f.refresh()
	if got := f.server.Requests(); slices.ContainsFunc(got, func(q clienttest.Request) bool { return q.Method != api.MethodGitBranches }) {
		t.Errorf("the hidden views asked: %v", got)
	}
	f.press(enter)
	f.see("Branch: old/", "esc Current branch", "Commit number 20")
	f.gone("Commit number 40")
	f.click("esc Current branch")
	f.see("Commit number 40")
	f.press(letter('3'))
	f.rightClick("* main")
	f.click("History of this branch")
	f.see("Commit number 40")
	f.gone("Branch:")
}

func TestFolderWithOnlyRepositoriesInside(t *testing.T) {
	d := demo()
	d.repos, d.byName["a"], d.byName["b"] = []string{"a", "b"}, d.byName[""], d.byName[""]
	d.fail = true
	f := start(t, 120, 24, d)
	sp, _ := f.client.Tab()
	f.server.SetGit(sp.ID, api.Git{})
	f.settle()
	f.gone("Git")
	asked := func() (n int) {
		for _, q := range f.server.Requests() {
			if q.Method == api.MethodGitRepos {
				n++
			}
		}
		return n
	}
	asked()
	d.set(func() { d.fail = false })
	f.send(tea.WindowSizeMsg{Width: 120, Height: 24})
	f.settle()
	if n := asked(); n != 0 {
		t.Errorf("asked %d times within the wait", n)
	}
	f.clock = f.clock.Add(probeEvery)
	f.send(tea.WindowSizeMsg{Width: 121, Height: 24})
	f.settle()
	f.screen()
	f.settle()
	f.click("Git")
	f.see("a  Changes")
	// A question that fails leaves the area where it is.
	d.set(func() { d.fail = true })
	f.clock = f.clock.Add(probeEvery)
	f.send(tea.WindowSizeMsg{Width: 120, Height: 24})
	f.settle()
	f.see("a  Changes")
}

func TestLateHistoryAnswers(t *testing.T) {
	f, d := withHistory(t, 120, 24, 40)
	f.press(letter('2'))
	h := f.history()
	// Opened and left again before the commit comes.
	h.enter()
	h.commit.back()
	f.settle()
	if h.commit != nil {
		t.Error("a late answer opened the commit again")
	}
	// A filter set while the history is checked: the answer belongs to the other list.
	d.set(func() { d.commits++ })
	h.refresh()
	h.open("", "", "main.go")
	h.refresh()
	f.settle()
	f.see("File: main.go", "Commit number 40")
	h.press(buttonAllFiles)
	f.settle()
	f.press(tea.Key{Code: tea.KeyHome})
	f.see("Commit number 41")

	// Closed while the answers are on their way, opened again.
	d.set(func() { d.commits++ })
	h.refresh()
	x, y := f.find("Git")
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
	f.click("Git")
	f.refresh()
	f.press(tea.Key{Code: tea.KeyHome})
	f.see("Commit number 42")
}
