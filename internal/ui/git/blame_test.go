package git

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

func TestRepoFolder(t *testing.T) {
	for _, tt := range []struct{ root, repo, want string }{
		{"/work/demo", "", "/work/demo"},
		{"/work/demo", "sub/x", "/work/demo/sub/x"},
		{"/work/demo/a", "../..", "/work"},
		{"/demo", "..", "/"},
		{`C:\demo`, "sub", `C:\demo\sub`},
		{`C:\demo`, "..", `C:\`},
	} {
		if got := look.RepoFolder(tt.root, tt.repo); got != tt.want {
			t.Errorf("repoFolder(%q, %q) = %q, want %q", tt.root, tt.repo, got, tt.want)
		}
	}
}

func TestBlameFromTheMenuOfAChange(t *testing.T) {
	d := demo()
	f := besideTabs(t, 160, 24, d)
	f.rightClick("M docs/guide.md")
	f.click("Blame")
	f.hasTabs("", state.KindFile)
}
