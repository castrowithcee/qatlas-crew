package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// repoFixture has a space "app" in a repository, and a worktree group of it.
func repoFixture(t *testing.T) (f *fixture, app, group state.ID) {
	t.Helper()
	f = start(t, wide, 30, grouped)
	sp := f.space("app")
	app, group = sp.ID, sp.Groups[0].ID
	f.server.SetGit(app, api.Git{Branch: "main"})
	f.server.Answer(api.MethodGitRepos, answer(api.GitRepos{Root: "/r", Repos: []string{""}}))
	f.server.Answer(api.MethodGitWorktrees, answer(api.GitWorktrees{Root: "/r", Worktrees: []api.GitWorktree{
		{Path: "/r", Branch: "main", Main: true},
		{Path: "/w/open", Branch: "topic", Group: group, Space: app},
		{Path: "/w/other", Branch: "other"},
		{Path: "/w/gone", Branch: "gone", Prunable: true},
	}}))
	f.server.Answer(api.MethodGitWorktreeSuggest, func(raw json.RawMessage) (any, string) {
		var p api.WorktreeSuggest
		_ = json.Unmarshal(raw, &p)
		if p.Branch == "" {
			p.Branch = "worktree/calm"
		}
		return api.WorktreeSuggestion{Branch: p.Branch, Path: "/w/" + strings.ReplaceAll(p.Branch, "/", "-")}, ""
	})
	f.server.Answer(api.MethodGitBranches, answer(api.GitBranches{Branches: []api.GitBranch{
		{Name: "main", Current: true}, {Name: "topic"}, {Name: "free1"}, {Name: "free2"}, {Name: "origin/x", Remote: true},
	}}))
	f.settle()
	f.server.Requests()
	return f, app, group
}

func answer(v any) func(json.RawMessage) (any, string) {
	return func(json.RawMessage) (any, string) { return v, "" }
}

// pick chooses a line of the menu and takes in what follows.
func (f *fixture) pick(label string) {
	f.t.Helper()
	f.choose(label)
	f.settle()
}

func (f *fixture) tapped(id string) {
	f.t.Helper()
	f.on(id)
	f.settle()
}

// sent returns the parameters of the requests of a method since the last call.
func (f *fixture) sent(method string) (out []string) {
	for _, r := range f.requests() {
		if rest, ok := strings.CutPrefix(r, method+" "); ok {
			out = append(out, rest)
		}
	}
	return out
}

func (f *fixture) lines() string {
	if d, ok := f.model.pop.(*dialog); ok {
		return strings.Join(d.lines, "\n")
	}
	return ""
}

func TestWorktreeMenus(t *testing.T) {
	f, app, group := repoFixture(t)
	f.rightClick("space:" + string(app))
	f.wantEntries("Copy path", "Insert path into shell", "Pin to top", "Rename", "New agent", "New worktree...", "Open worktree...", "Collapse", "Close group")
	f.press("esc")
	f.rightClick("space:" + string(group))
	f.wantEntries("Open", "New agent", "Copy path", "Insert path into shell", "Close", "Delete worktree checkout...")
	f.pick("Close")
	if f.title() != "Close worktree group?" {
		t.Fatalf("dialog %q", f.title())
	}
	f.requests()
	f.press("enter")
	f.want(fmt.Sprintf(`group.close {"id":%q}`, group))

	plain := start(t, wide, 24, spacesNamed("api"))
	plain.rightClick("space:" + string(plain.space("api").ID))
	plain.wantEntries("Copy path", "Insert path into shell", "Pin to top", "Rename", "New agent", "Close")
}

func TestWorktreeCreateWithKeys(t *testing.T) {
	f, app, _ := repoFixture(t)
	f.press("ctrl+b", "shift+g")
	form, ok := f.model.pop.(*createForm)
	if !ok {
		t.Fatalf("overlay %T", f.model.pop)
	}
	if form.name.String() != "worktree/calm" || form.path.String() != "/w/worktree-calm" {
		t.Fatalf("suggested %q %q", form.name.String(), form.path.String())
	}
	for range len("worktree/calm") {
		f.press("backspace")
	}
	f.typeText("fix")
	f.settle()
	if got := form.path.String(); got != "/w/fix" {
		t.Errorf("folder %q does not follow", got)
	}
	f.press("tab") // to the folder
	f.typeText("-mine")
	f.settle()
	f.press("shift+tab")
	f.typeText("2")
	f.settle()
	if got := form.path.String(); got != "/w/fix-mine" {
		t.Errorf("folder %q follows after a change", got)
	}

	f.server.Answer(api.MethodGitWorktreeCreate, answer(api.WorktreeOpened{
		Status: api.ActionFailed, Output: []string{"fatal: already exists"}, Hint: "Try again.",
	}))
	f.requests()
	f.press("enter")
	if got := f.sent(api.MethodGitWorktreeCreate); len(got) != 1 ||
		got[0] != fmt.Sprintf(`{"space":%q,"branch":"fix2","new":true,"path":"/w/fix-mine","focus":true}`, app) {
		t.Errorf("sent %q", got)
	}
	if f.model.pop != overlay(form) || !strings.Contains(strings.Join(form.note, " "), "already exists") ||
		form.name.String() != "fix2" {
		t.Errorf("refusal: %T %q", f.model.pop, form.note)
	}
	f.server.Answer(api.MethodGitWorktreeCreate, answer(api.WorktreeOpened{Status: api.ActionDone}))
	f.press("enter")
	if f.model.pop != nil {
		t.Errorf("still open: %T", f.model.pop)
	}
}

func TestWorktreeCreateExistingBranchWithMouse(t *testing.T) {
	f, app, _ := repoFixture(t)
	f.rightClick("space:" + string(app))
	f.pick("New worktree...")
	form := f.model.pop.(*createForm)
	f.tapped("form:1") // existing
	if got := form.branches; len(got) != 2 || got[0] != "free1" {
		t.Fatalf("free branches %q", got)
	}
	f.tapped("form:101")
	if got := form.path.String(); got != "/w/free2" {
		t.Errorf("folder %q", got)
	}
	f.server.Answer(api.MethodGitWorktreeCreate, answer(api.WorktreeOpened{Status: api.ActionDone}))
	f.requests()
	f.tapped("form:4")
	if got := f.sent(api.MethodGitWorktreeCreate); len(got) != 1 || strings.Contains(got[0], `"new"`) ||
		!strings.Contains(got[0], `"branch":"free2"`) {
		t.Errorf("sent %q", got)
	}
	f.rightClick("space:" + string(app))
	f.pick("New worktree...")
	f.tapped("form:5")
	if f.model.pop != nil {
		t.Errorf("cancel leaves %T", f.model.pop)
	}
}

func TestWorktreeRepoChoice(t *testing.T) {
	f, app, _ := repoFixture(t)
	f.server.Answer(api.MethodGitRepos, answer(api.GitRepos{Root: "/r", Repos: []string{"a", "b"}}))
	f.rightClick("space:" + string(app))
	f.pick("Open worktree...")
	f.wantEntries("a", "b")
	f.requests()
	f.pick("b")
	if got := f.sent(api.MethodGitWorktrees); len(got) != 1 || !strings.Contains(got[0], `"repo":"b"`) {
		t.Errorf("sent %q", got)
	}
}

func TestWorktreeOpen(t *testing.T) {
	f, app, _ := repoFixture(t)
	f.server.Answer(api.MethodGitWorktreeOpen, answer(api.WorktreeOpened{Status: api.ActionDone}))
	f.rightClick("space:" + string(app))
	f.pick("Open worktree...")
	list := f.model.pop.(*treeList)
	if len(list.trees) != 3 {
		t.Fatalf("trees %+v", list.trees)
	}
	f.press("down", "down")
	f.requests()
	f.press("enter") // the folder is gone
	if got := f.sent(api.MethodGitWorktreeOpen); len(got) != 0 || f.model.pop == nil {
		t.Errorf("opened a gone folder: %q", got)
	}
	f.tapped("tree:1")
	if got := f.sent(api.MethodGitWorktreeOpen); len(got) != 1 || !strings.Contains(got[0], `"path":"/w/other"`) {
		t.Errorf("sent %q", got)
	}
	if f.model.pop != nil {
		t.Errorf("still open: %T", f.model.pop)
	}
}

func TestWorktreeListKeepsTheSelectionInSight(t *testing.T) {
	f := start(t, 60, 10, onePane)
	trees := make([]api.GitWorktree, 40)
	for i := range trees {
		trees[i] = api.GitWorktree{Path: fmt.Sprintf("/work/tree%02d", i), Branch: "b", Prunable: true}
	}
	list := &treeList{at: api.GitAt{Space: f.client.Spaces()[0].ID}, trees: trees}
	f.model.show(list)
	inSight := func(what string, want int) {
		t.Helper()
		if list.pick != want || !f.has(fmt.Sprintf("tree:%d", want)) {
			t.Errorf("%s: %d is selected, want %d in sight\n%s", what, list.pick, want, f.screen())
		}
	}
	for i := 1; i < len(trees); i++ {
		f.press("down")
		inSight("down", i)
	}
	for i := len(trees) - 2; i >= 0; i-- {
		f.press("up")
		inSight("up", i)
	}
	f.send(tea.KeyPressMsg{Code: tea.KeyPgDown})
	inSight("page down", 6)
	f.send(tea.KeyPressMsg{Code: tea.KeyPgUp})
	inSight("page up", 0)

	f.send(tea.WindowSizeMsg{Width: 60, Height: 30})
	for range 11 {
		f.press("down")
	}
	f.send(tea.WindowSizeMsg{Width: 60, Height: 6})
	inSight("a lower screen", 11)
	f.press("enter") // the note takes a row
	inSight("a note", 11)
}

func check(risk bool) api.WorktreeCheck {
	c := api.WorktreeCheck{Path: "/w/open", Branch: "topic", Revision: "r1"}
	if risk {
		c.NeedsConfirm, c.Modified, c.Added, c.Files = true, 1, 1, []string{"a.go", "b.go"}
		c.Agents = []api.WorktreeProgram{{Name: "claude", Status: api.AgentWorking, Group: true}}
		c.Programs = []api.WorktreeProgram{{Name: "vim"}}
		c.Ignored, c.IgnoredNames = 12, []string{"build"}
	}
	return c
}

// askToRemove opens the question about the group.
func askToRemove(f *fixture, group state.ID) {
	f.rightClick("space:" + string(group))
	f.pick("Delete worktree checkout...")
}

func TestWorktreeRemoveClean(t *testing.T) {
	f, _, group := repoFixture(t)
	f.server.Answer(api.MethodGitWorktreeCheck, answer(check(false)))
	f.server.Answer(api.MethodGitWorktreeRemove, answer(api.WorktreeRemoved{Status: api.ActionDone}))
	askToRemove(f, group)
	if f.title() != "Delete worktree checkout?" || !strings.Contains(f.lines(), "The branch topic is kept.") {
		t.Fatalf("%q: %s", f.title(), f.lines())
	}
	f.requests()
	f.press("enter") // nothing is lost, so enter deletes
	got := f.sent(api.MethodGitWorktreeRemove)
	if len(got) != 1 || got[0] != fmt.Sprintf(`{"space":%q,"path":"/w/open","revision":"r1"}`, group) {
		t.Errorf("sent %q", got)
	}
}

func TestWorktreeRemoveAtRisk(t *testing.T) {
	f, _, group := repoFixture(t)
	f.server.Answer(api.MethodGitWorktreeCheck, answer(check(true)))
	askToRemove(f, group)
	for _, want := range []string{"lost: 1 changed, 1 new", "  a.go", "claude (working)", "vim, outside this group",
		"Ignored files", "and 11 more"} {
		if !strings.Contains(f.lines(), want) {
			t.Errorf("no %q in\n%s", want, f.lines())
		}
	}
	f.requests()
	f.press("enter") // Cancel is preselected
	f.want()
	if f.model.pop != nil {
		t.Fatalf("still open: %T", f.model.pop)
	}

	// A stale state asks again and removes nothing on its own.
	fresh := check(true)
	fresh.Revision = "r2"
	f.server.Answer(api.MethodGitWorktreeRemove, answer(api.WorktreeRemoved{
		Status: api.ActionFailed, Hint: "The worktree has changed.", Check: &fresh,
	}))
	askToRemove(f, group)
	f.requests()
	f.press("tab", "enter")
	if got := f.sent(api.MethodGitWorktreeRemove); len(got) != 1 || !strings.Contains(got[0], `"confirm":true`) {
		t.Errorf("sent %q", got)
	}
	if f.title() != "Delete worktree checkout?" || !strings.Contains(f.lines(), "has changed") {
		t.Fatalf("%q: %s", f.title(), f.lines())
	}
	f.tapped("choice:1") // Delete, with the mouse
	if got := f.sent(api.MethodGitWorktreeRemove); len(got) != 1 || !strings.Contains(got[0], `"revision":"r2"`) {
		t.Errorf("sent %q", got)
	}
}

func TestWorktreeRemoveKeyAndNewTabs(t *testing.T) {
	f, app, group := repoFixture(t)
	f.model.do("remove_worktree")
	f.settle()
	if f.title() != "Worktrees" {
		t.Fatalf("dialog %q outside a worktree", f.title())
	}
	f.press("esc")
	f.tapped("space:" + string(group))
	_, tab := f.client.Tab()
	if tab.Group != group {
		t.Fatalf("tab of group %q", tab.Group)
	}
	f.requests()
	want := fmt.Sprintf(`tab.create {"space":%q,"focus":true,"group":%q}`, app, group)
	f.press("ctrl+b", "c")
	f.press("enter")
	f.want(want)
	f.tapped("new")
	f.press("enter")
	f.want(want)
	_, tab = f.client.Tab()
	f.rightClick("tab:" + string(tab.ID))
	f.pick("New tab")
	f.press("enter")
	if got := f.sent(api.MethodTabCreate); len(got) != 1 || "tab.create "+got[0] != want {
		t.Errorf("sent %q", got)
	}
	if got := f.model.areaSpace(); got.ID != group {
		t.Errorf("areas show %q", got.ID)
	}
}
