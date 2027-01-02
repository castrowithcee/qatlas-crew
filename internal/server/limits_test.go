package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func readLimitsOf(c *testClient, at api.OverviewLargeRead) (out api.OverviewLimits) {
	c.t.Helper()
	c.must(api.MethodOverviewLimits, at.GitAt, &out)
	return out
}

func change(c *testClient, at api.OverviewLargeRead, p api.OverviewLimitsChange) (out api.OverviewLimits) {
	c.t.Helper()
	p.GitAt = at.GitAt
	c.must(api.MethodOverviewSetLimits, p, &out)
	return out
}

func ruleOf(d api.OverviewLimits, name string) api.OverviewLimitRule {
	return d.Rules[slices.IndexFunc(d.Rules, func(r api.OverviewLimitRule) bool { return r.Rule == name })]
}

func TestLimitsChangeShowsAtOnce(t *testing.T) {
	c, at, repo, limits, _ := largeRepo(t)
	put(t, filepath.Join(repo, "x.go"), shortFile(8))
	wantFiles := func(n int) {
		t.Helper()
		wantNews(c, func(news api.OverviewLargeNews) bool { return news.Files == n })
	}
	if got := askLarge(c, at); got.Files != 1 {
		t.Fatalf("%+v", got)
	}
	set := func(value int, project bool) api.OverviewLimits {
		return change(c, at, api.OverviewLimitsChange{Change: api.LimitsSet, Rules: []string{"lines-code"},
			Value: &value, Project: project})
	}
	got := set(100, true)
	real, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	rule := ruleOf(got, "lines-code")
	if got.Project != fsys.ParsePath(real) || *rule.All != 5 || *rule.Project != 100 || rule.Default != 500 {
		t.Fatalf("%+v %+v", got, rule)
	}
	wantFiles(0)
	got = change(c, at, api.OverviewLimitsChange{Change: api.LimitsReset, Rules: []string{"lines-code"}, Project: true})
	if ruleOf(got, "lines-code").Project != nil {
		t.Errorf("reset: %+v", got)
	}
	wantFiles(1)
	set(api.LimitOff, false)
	wantFiles(0)
	got = change(c, at, api.OverviewLimitsChange{Change: api.LimitsReset, Rules: []string{"lines-code"}})
	if ruleOf(got, "lines-code").All != nil {
		t.Errorf("reset for all: %+v", got)
	}
	data, err := os.ReadFile(limits)
	if err != nil || strings.Contains(string(data), "lines-code") {
		t.Errorf("%v\n%s", err, data)
	}
}

func TestLimitsShowAndFolders(t *testing.T) {
	c, at, _, _, _ := largeRepo(t)
	on := false
	got := change(c, at, api.OverviewLimitsChange{Change: api.LimitsShow, Project: true, Show: &on})
	if !got.Show || got.ProjectShow == nil || *got.ProjectShow {
		t.Fatalf("%+v", got)
	}
	got = change(c, at, api.OverviewLimitsChange{Change: api.LimitsShow, Project: true})
	if got.ProjectShow != nil {
		t.Errorf("as all: %+v", got)
	}
	got = change(c, at, api.OverviewLimitsChange{Change: api.LimitsSkipAdd, Folder: "web/generated"})
	if want := []string{"third_party/", "vendor/", "node_modules/", "web/generated/"}; !slices.Equal(got.Skip, want) {
		t.Errorf("for all: %q", got.Skip)
	}
	got = change(c, at, api.OverviewLimitsChange{Change: api.LimitsSkipRemove, Folder: "vendor/"})
	if slices.Contains(got.Skip, "vendor/") {
		t.Errorf("removed: %q", got.Skip)
	}
	change(c, at, api.OverviewLimitsChange{Change: api.LimitsSkipAdd, Folder: "dist/", Project: true})
	got = change(c, at, api.OverviewLimitsChange{Change: api.LimitsSkipRemove, Folder: "dist/", Project: true})
	if got.ProjectSkip != nil {
		t.Errorf("for the project: %q", got.ProjectSkip)
	}
}

func TestLimitsTellAgents(t *testing.T) {
	c, at, _, _, _ := largeRepo(t)
	on, off := true, false
	if got := readLimitsOf(c, at); got.Tell || got.ProjectTell != nil {
		t.Fatalf("as it comes: %+v", got)
	}
	got := change(c, at, api.OverviewLimitsChange{Change: api.LimitsTell, Tell: &on})
	if !got.Tell || got.ProjectTell != nil || !got.Show {
		t.Errorf("for all: %+v", got)
	}
	got = change(c, at, api.OverviewLimitsChange{Change: api.LimitsTell, Project: true, Tell: &off})
	if !got.Tell || got.ProjectTell == nil || *got.ProjectTell {
		t.Errorf("for the project: %+v", got)
	}
	change(c, at, api.OverviewLimitsChange{Change: api.LimitsTell})
	if got = change(c, at, api.OverviewLimitsChange{Change: api.LimitsTell, Project: true}); got.Tell || got.ProjectTell != nil {
		t.Errorf("as it comes again: %+v", got)
	}
}

func TestLimitsAllowASize(t *testing.T) {
	c, at, repo, _, _ := largeRepo(t)
	put(t, filepath.Join(repo, "x.go"), withFunction)
	askLarge(c, at)
	change(c, at, api.OverviewLimitsChange{Change: api.LimitsAllow, Path: "x.go", Reason: "one\x1b on purpose"})
	got := change(c, at, api.OverviewLimitsChange{Change: api.LimitsAllow, Path: "x.go", Function: "F"})
	want := []api.OverviewAllowed{
		{Path: "x.go", Reason: "one on purpose", Limits: []api.OverviewAllowedLimit{{Rule: "lines-code", Value: 6}}},
		{Path: "x.go", Function: "F", Reason: noLimitReason, Limits: []api.OverviewAllowedLimit{{Rule: "func-lines", Value: 4}}},
	}
	if len(got.Allowed) != 2 || got.Allowed[0].Reason != want[0].Reason && !strings.Contains(got.Allowed[0].Reason, "on purpose") ||
		!slices.Equal(got.Allowed[0].Limits, want[0].Limits) || !slices.Equal(got.Allowed[1].Limits, want[1].Limits) {
		t.Fatalf("%+v", got.Allowed)
	}
	wantNews(c, func(n api.OverviewLargeNews) bool { return n.Files == 0 && n.Functions == 0 })
	// It shows up again when it grows.
	put(t, filepath.Join(repo, "x.go"), withFunction+"// more\n")
	wantNews(c, func(n api.OverviewLargeNews) bool { return n.Files == 1 && n.Functions == 0 })
	got = change(c, at, api.OverviewLimitsChange{Change: api.LimitsDisallow, Path: "x.go", Function: "F"})
	if len(got.Allowed) != 1 {
		t.Errorf("%+v", got.Allowed)
	}
	wantNews(c, func(n api.OverviewLargeNews) bool { return n.Functions == 1 })
}

func TestLimitsRefuseWhatIsWrong(t *testing.T) {
	c, at, _, limits, _ := largeRepo(t)
	before, err := os.ReadFile(limits)
	if err != nil {
		t.Fatal(err)
	}
	value, low := 3, -2
	for _, p := range []api.OverviewLimitsChange{
		{Change: "other"},
		{Change: api.LimitsSet, Rules: []string{"lines-code"}},
		{Change: api.LimitsSet, Rules: []string{"nothing"}, Value: &value},
		{Change: api.LimitsSet, Rules: []string{"lines-code"}, Value: &low},
		{Change: api.LimitsSkipAdd, Folder: "../out"},
		{Change: api.LimitsSkipAdd, Folder: "a\nb"},
		{Change: api.LimitsSkipAdd},
		{Change: api.LimitsAllow, Path: "x.go"}, // within its limits
		{Change: api.LimitsDisallow, Path: "x.go"},
	} {
		p.GitAt = at.GitAt
		if err := c.call(api.MethodOverviewSetLimits, p, nil); err == nil {
			t.Errorf("%+v is accepted", p)
		}
	}
	if after, err := os.ReadFile(limits); err != nil || string(after) != string(before) {
		t.Errorf("%v\n%s", err, after)
	}
}

// TestLimitsOfAFileInAnyState covers a missing file, a change by another program and files that are never written over.
func TestLimitsOfAFileInAnyState(t *testing.T) {
	c, at, _, limits, _ := largeRepo(t)
	if err := os.Remove(limits); err != nil {
		t.Fatal(err)
	}
	if got := readLimitsOf(c, at); got.Problem != "" || ruleOf(got, "lines-code").All != nil || len(got.Skip) != 3 {
		t.Fatalf("missing: %+v", got)
	}
	put(t, limits, "limits:\n  lines-code: 7\n")
	if got := readLimitsOf(c, at); *ruleOf(got, "lines-code").All != 7 {
		t.Errorf("changed by another program: %+v", got)
	}
	value := 9
	for _, content := range []string{"limits: [", "version: 99\n"} {
		put(t, limits, content)
		if got := readLimitsOf(c, at); got.Problem == "" || got.Rules != nil {
			t.Errorf("%q: %+v", content, got)
		}
		p := api.OverviewLimitsChange{GitAt: at.GitAt, Change: api.LimitsSet, Rules: []string{"lines-code"}, Value: &value}
		if err := c.call(api.MethodOverviewSetLimits, p, nil); err == nil {
			t.Errorf("%q is written over", content)
		}
		if data, err := os.ReadFile(limits); err != nil || string(data) != content {
			t.Errorf("%v: %q", err, data)
		}
	}
}

// TestLimitsOfAWorktree writes under the repository that the worktree belongs to.
func TestLimitsOfAWorktree(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "a")
	gitAt(t, repo, "init", "-q", "-b", "main")
	put(t, filepath.Join(repo, "x.go"), shortFile(3))
	commitAll(t, repo, "code")
	gitAt(t, repo, "worktree", "add", "-q", filepath.Join(dir, "w"))
	c, at, _, _ := largeSpace(t, dir)
	at.Repo = "w"
	real, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got := readLimitsOf(c, at); got.Project != fsys.ParsePath(real) {
		t.Errorf("project %q", got.Project)
	}
}

func TestLimitsOfAnotherMachineStay(t *testing.T) {
	c, at, _, limits, _ := largeRepo(t)
	_, _, _, other, _ := largeRepo(t)
	before, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	value := 100
	change(c, at, api.OverviewLimitsChange{Change: api.LimitsSet, Rules: []string{"lines-code"}, Value: &value})
	if data, err := os.ReadFile(limits); err != nil || !strings.Contains(string(data), "lines-code: 100") {
		t.Errorf("%v\n%s", err, data)
	}
	if after, err := os.ReadFile(other); err != nil || string(after) != string(before) {
		t.Errorf("%v\n%s", err, after)
	}
}
