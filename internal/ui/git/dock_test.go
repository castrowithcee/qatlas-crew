package git

import (
	"strconv"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// The view in the second sidebar, where it covers the terminals and where it stands beside them.
func TestInTheSecondSidebar(t *testing.T) {
	for _, width := range []int{80, 120, 200} {
		f := start(t, width, 20, ahead())
		f.click("⎇")
		f.see("Changes", "main.go")
		f.snapshot("dock_" + strconv.Itoa(width))
	}
}

// In full width the list and the diff stand beside each other, and the frame keeps the size of the terminals.
func TestInFullWidth(t *testing.T) {
	f := start(t, 120, 20, ahead())
	f.click("⎇")
	f.see("Changes", "main.go")
	f.server.Requests()
	f.click("□")
	f.see("With terminal", "main.go", "@@")
	f.snapshot("large_120")
	for _, r := range f.server.Requests() {
		if r.Method == api.MethodClientResize {
			t.Errorf("asked for %s", r.Params)
		}
	}
	f.click("With terminal")
	f.snapshot("dock_120")
}
