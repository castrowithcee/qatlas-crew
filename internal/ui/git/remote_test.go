package git

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func branched() *disk {
	d := demo()
	d.branches = []api.GitBranch{
		{Name: "main", Current: true, Upstream: "origin/main", Ahead: 1, Behind: 2},
		{Name: "side"},
		{Name: "origin/theirs", Remote: true},
	}
	d.done = api.GitDone{Status: api.ActionDone}
	d.job = api.GitJob{Lines: []string{"first line", "second line"}, Done: true}
	return d
}

func TestSwitchAndNewBranch(t *testing.T) {
	d := branched()
	f := opened(t, 120, 24, d)
	f.press(letter('3'))
	f.see("main and origin/main: 1 ahead, 2 behind.", "p Pull ↓2", "P Push ↑1")
	f.click("side")
	f.click("s Switch")
	f.sent(`git.branch.switch {"space":`)
	f.press(letter('s'))
	f.sent(`"name":"side"`)
	f.rightClick("origin/theirs")
	f.click("Switch to this branch")
	f.sent(`"remote":true`)
	d.done = api.GitDone{Status: api.ActionFailed, Output: []string{"would be overwritten", "\tmain.go"}, Hint: "Do this next."}
	f.press(letter('s'))
	f.sent(api.MethodGitBranchSwitch)
	f.see("would be overwritten", "main.go", "Do this next.")
	f.click("esc Close")
	d.done = api.GitDone{Status: api.ActionDone}
	f.press(letter('n'))
	f.send(tea.PasteMsg{Content: "topic"})
	f.press(enter)
	f.sent(`"name":"topic"`)
}

func TestFetchPullPush(t *testing.T) {
	d := branched()
	f := opened(t, 120, 24, d)
	f.press(letter('3'))
	f.click("f Fetch")
	f.sent(api.MethodGitFetch)
	f.see("Fetch: done", "first line", "second line")
	f.click("esc Close")
	f.press(letter('p'))
	f.sent(`git.pull {"space":`)
	f.press(enter)
	d.set(func() { d.job = api.GitJob{Lines: []string{"rejected"}, Done: true, Failed: true, Hint: "Pull first."} })
	f.press(letter('P'))
	f.sent(`"branch":"main"`)
	f.see("Push: failed", "rejected", "Pull first.")
}

func TestJobIsCancelled(t *testing.T) {
	d := branched()
	d.job = api.GitJob{Lines: []string{"working"}, Progress: "Writing objects: 40%", Percent: 40}
	f := opened(t, 120, 24, d)
	f.press(letter('3'))
	f.click("f Fetch")
	f.see("working", "[40%] Writing objects", "c Cancel")
	f.click("c Cancel")
	f.sent(api.MethodGitFetch, api.MethodGitJobCancel)
	f.see("Fetch: failed", "Cancelled.")
}

func TestStashes(t *testing.T) {
	d := branched()
	d.stashes = []api.GitStash{{Ref: "stash@{0}", Message: "On main: for later"}}
	f := opened(t, 120, 24, d)
	f.press(letter('4'))
	f.see("for later")
	f.click("a Apply")
	f.sent(`"ref":"stash@{0}"`)
	f.press(letter('p'))
	f.sent(api.MethodGitStashPop)
	f.press(letter('d'))
	f.see("Drop stash?", "The entry is lost.")
	f.click("Cancel")
	f.sent()
	f.rightClick("for later")
	f.click("Drop...")
	f.press(enter)
	f.sent(`"confirm":true`)
	f.click("Z With new files")
	f.send(tea.PasteMsg{Content: "wip"})
	f.press(enter)
	f.sent(`"message":"wip","untracked":true`)
	f.press(letter('z'))
	f.press(enter)
	f.sent(api.MethodGitStashPush)
}
