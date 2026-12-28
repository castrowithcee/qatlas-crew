package overview

import (
	"strconv"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// The view in the second sidebar, where it covers the terminals and where it stands beside them. In little width the
// repository, its branch and its changes stay readable.
func TestInTheSecondSidebar(t *testing.T) {
	for _, width := range []int{80, 120, 200} {
		for name, d := range map[string]*fake{"dock_": demo(), "dock_page_": single()} {
			if name == "dock_page_" {
				ops := d.byName[""]
				ops.Tree = api.OverviewTree{Branch: "task/a-rather-long-branch-name", Changes: 3}
				d.byName[""] = ops
			}
			f := start(t, width, 30, d)
			f.click("⊞")
			f.sync()
			f.wait("the repositories", func() bool { return f.shows("main") || f.shows("task/") })
			f.snapshot(name + strconv.Itoa(width))
		}
	}
}

// In full width the table has all its columns.
func TestInFullWidth(t *testing.T) {
	f := start(t, 160, 30, demo())
	f.click("⊞")
	f.sync()
	f.wait("the repositories", func() bool { return f.shows("main") })
	f.click("□")
	f.sync()
	f.snapshot("large_160")
}
