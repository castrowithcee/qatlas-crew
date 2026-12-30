package git

import (
	"encoding/json"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// compares imitates the server's comparison and keeps what was asked for.
func (f *fixture) compares(missing string) (asked *[]api.GitCompareRead) {
	asked = &[]api.GitCompareRead{}
	f.server.Answer(api.MethodGitCompare, func(raw json.RawMessage) (any, string) {
		p := decode[api.GitCompareRead](raw)
		*asked = append(*asked, p)
		id := func(name string) string {
			switch name {
			case "HEAD":
				return commitID(9)
			case localRef + "main":
				return commitID(8)
			case localRef + "feat":
				return commitID(7)
			}
			return name
		}
		out := api.GitCompare{Old: id(p.Old), New: id(p.New), From: id(p.Old), Missing: missing, Added: 61, Removed: 3}
		if p.SinceBase && missing == "" {
			out.From, out.SinceBase = commitID(1), true
		}
		out.Files = []api.GitCompareFile{
			{GitChange: api.GitChange{Path: "internal/stock/export.go", Index: "A"}, Added: 58},
			{GitChange: api.GitChange{Path: "docs/new.md", From: "docs/old.md", Index: "R"}, Added: 3, Removed: 3},
			{GitChange: api.GitChange{Path: "logo\u202e.png", Index: "M"}, Binary: true},
		}
		out.Total = len(out.Files)
		return out, ""
	})
	f.server.Answer(api.MethodGitCompareDiff, func(raw json.RawMessage) (any, string) {
		p := decode[api.GitCompareDiffRead](raw)
		return api.GitDiff{Revision: p.From + p.New + p.Path, Hunks: []api.GitHunk{hunk(1, "+in "+p.Path)}}, ""
	})
	return asked
}

func branchDisk() *disk {
	d := demo()
	d.commits = 5
	d.branches = []api.GitBranch{{Name: "main", Current: true, Subject: "Here"}, {Name: "feat", Subject: "There"}}
	return d
}

func TestCompareTwoCommitsInEitherOrder(t *testing.T) {
	for _, down := range []bool{true, false} {
		f := opened(t, 120, 30, branchDisk())
		asked := f.compares("")
		f.press(letter('2'))
		f.click("Compare")
		f.see("Choose the first commit.")
		first, second := "Commit number 4", "Commit number 2"
		if !down {
			first, second = second, first
		}
		f.click(first)
		f.see("Choose the commit to compare with")
		f.click(second)
		f.see("Everything that differs between the two.", "+61", "−3", "export.go", "binary", "old.md -> new.md")
		if got := (*asked)[0]; got.Old != commitID(2) || got.New != commitID(4) || got.SinceBase {
			t.Fatalf("asked %+v", got)
		}
		f.click("Swap sides")
		if got := (*asked)[1]; got.Old != commitID(4) || got.New != commitID(2) {
			t.Fatalf("asked %+v", got)
		}
		f.gone("Full difference")
		f.click("‹ History")
		f.see("Commit number 4")
	}
}

func TestCompareBranches(t *testing.T) {
	for _, width := range []int{120, 70} {
		f := opened(t, width, 30, branchDisk())
		asked := f.compares("")
		f.press(letter('3'))
		f.press(down)
		f.rightClick("feat")
		f.click("Compare with main")
		f.see("What feat changed since both split at", "main → feat")
		name := "compare_wide"
		if width < 100 {
			name = "compare_narrow"
		}
		f.snapshot(name)
		f.click("Full difference")
		f.see("Everything that differs between both", "Since common base")
		if a, b := (*asked)[0], (*asked)[1]; !a.SinceBase || a.Old != localRef+"main" || a.New != localRef+"feat" ||
			b.SinceBase || b.Old != commitID(8) || b.New != commitID(7) {
			t.Fatalf("asked %+v", *asked)
		}
		if width < 100 {
			f.click("export.go")
			f.see("‹ Files", "+ in internal/stock/export.go")
			f.click("‹ Files")
		}
		// A branch that goes away leaves the view at its commits.
		d := f.disk
		d.set(func() { d.branches = d.branches[:1] })
		f.refresh()
		f.see("main → feat", "export.go")
	}
}

func TestCompareWithoutACommonBase(t *testing.T) {
	for missing, says := range map[string]string{api.CompareNoBase: "No common base:", api.CompareShallow: "Shallow clone,"} {
		f := opened(t, 120, 30, branchDisk())
		f.compares(missing)
		f.press(letter('3'))
		f.press(down)
		f.click("Compare")
		f.see(says)
		f.gone("Full difference")
	}
}

func TestCompareWithNowShowsInTheDiffTab(t *testing.T) {
	f := besideTabs(t, 160, 30, branchDisk())
	asked := f.compares("")
	f.press(letter('2'))
	f.rightClick("Commit number 3")
	f.click("Compare with now")
	f.see("→ now", "export.go", "+ in internal/stock/export.go")
	if got := (*asked)[0]; got.Old != commitID(3) || got.New != "HEAD" {
		t.Fatalf("asked %+v", got)
	}
}

func TestAnOlderServerOffersNoCompare(t *testing.T) {
	f := start(t, 120, 30, branchDisk(), proto.CapGitCompare)
	f.tabbed()
	f.press(letter('2'))
	f.gone("Compare")
	f.press(letter('3'))
	f.press(down)
	f.gone("Compare")
	f.rightClick("feat")
	f.gone("Compare")
}
