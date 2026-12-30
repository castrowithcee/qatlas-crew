package files

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	newHash = "aaaaaaa1111111111111111111111111111111aa"
	oldHash = "bbbbbbb2222222222222222222222222222222bb"
)

// blameDisk answers for main.go: two lines of a commit, one of an older one and two that are not committed.
func blameDisk(f *fixture) {
	found := api.GitBlame{Name: mainGo, Lines: []int{0, 0, 1, 2, 2}, Commits: []api.GitBlameCommit{
		{ID: newHash, Author: "Bea\x1b[31m", When: 1_700_000_000_000, Subject: "Print\x07", Previous: oldHash, PreviousName: "old.go"},
		{ID: oldHash, Author: "Christopher Longname", When: 1_600_000_000_000, Subject: "Start"},
		{ID: strings.Repeat("0", 40)},
	}}
	f.server.Answer(api.MethodGitBlame, func(raw json.RawMessage) (any, string) {
		if p := decode[api.GitBlameRead](raw); p.Commit != "" {
			return api.GitBlame{Name: p.Name, Lines: []int{0}, Commits: found.Commits[1:2]}, ""
		}
		return found, ""
	})
	f.server.Answer(api.MethodGitBlameText, func(json.RawMessage) (any, string) {
		return api.GitBlameText{Text: "package older\n"}, ""
	})
}

func (f *fixture) blamed() *fixture {
	f.t.Helper()
	blameDisk(f)
	f.rightClick("main.go")
	f.click("Blame")
	return f
}

func TestBlameShowsTheCommitsOfTheLines(t *testing.T) {
	for name, size := range map[string]int{"blame": 100, "blame_narrow": 50} {
		t.Run(name, func(t *testing.T) {
			f := opened(t, size, 24, demo()).blamed()
			f.see("aaaaaaa", "bbbbbbb", "not yet", "Hide blame", "println")
			f.gone("\x1b[31m")
			f.snapshot(name)
			f.press(esc)
			f.gone("aaaaaaa")
			f.see("println", "Blame")
		})
	}
}

func TestBlameLeadsToTheCommitAndTheVersionBefore(t *testing.T) {
	f := opened(t, 100, 24, demo()).blamed()
	f.rightClick("package main")
	f.see("Show commit", "Before this commit", "Copy hash")
	f.server.Requests()
	f.click("Before this commit")
	f.see("package older", "old.go", "before aaaaaaa", "Newer version")
	f.gone("Edit")
	var asked []api.GitBlameRead
	for _, r := range f.server.Requests() {
		if r.Method == api.MethodGitBlameText {
			asked = append(asked, decode[api.GitBlameRead](json.RawMessage(r.Params)))
		}
	}
	if len(asked) != 1 || asked[0].Commit != oldHash || asked[0].Name != "old.go" {
		t.Errorf("asked %+v", asked)
	}
	f.press(esc)
	f.see("println", "Hide blame")
	f.gone("Newer version")

	f.click("aaaaaaa")
	sp, _ := f.client.Tab()
	if !slices.ContainsFunc(sp.Tabs, func(tab *state.Tab) bool { return tab.Kind == state.KindDiff }) {
		t.Error("no tab for diffs")
	}
}

func TestLoadingTheCommitsCanBeStopped(t *testing.T) {
	f := opened(t, 100, 24, demo())
	blameDisk(f)
	f.open("main.go")
	file := f.file()
	file.blame = &blaming{versions: []*blameVersion{{phase: blameLoading, of: file.doc.revision}}}
	f.send(ui.Wake())
	f.see("println", "Loading commits…", "Stop")
	f.requests()
	f.press(esc)
	f.see("println", "Stopped loading the commits.", "Hide blame")
	if got := f.requests(); !slices.Contains(got, api.MethodGitBlame) {
		t.Errorf("sent %q", got)
	}
}

// Lines that are not committed are asked about again now and then, and what shows stays meanwhile.
func TestBlameKeepsTheCommitsWhileItAsksAgain(t *testing.T) {
	f := opened(t, 100, 24, demo()).blamed()
	f.see("aaaaaaa", "not yet")
	if !slices.ContainsFunc(f.file().targets, func(t tui.Target) bool { return t.Item != "" && strings.HasPrefix(t.Tip, "Print") }) {
		t.Error("a commit has no tooltip")
	}
	f.requests()
	for range blameRefresh {
		f.refresh()
		f.see("aaaaaaa")
		f.gone("Loading commits")
	}
	got := f.requests()
	if asked := len(slices.DeleteFunc(got, func(m string) bool { return m != api.MethodGitBlame })); asked != 1 {
		t.Errorf("asked %d times", asked)
	}
}

func TestAnOlderServerHasNoBlame(t *testing.T) {
	d := demo()
	f := start(t, 100, 24, d, proto.CapGitBlame)
	f.listed()
	f.rightClick("main.go")
	f.gone("Blame")
	f.press(esc)
	f.open("main.go")
	f.gone("Blame")
	var labels []string
	for _, a := range f.file().Actions() {
		labels = append(labels, a.Label)
	}
	if !slices.Contains(labels, "Blame") {
		t.Fatalf("the list of actions has %q", labels)
	}
	f.send(ui.ActionMsg{ID: doBlame})
	f.settle()
	f.see("Update needed")
}
