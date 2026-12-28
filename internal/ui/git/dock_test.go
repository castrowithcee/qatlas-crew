package git

import (
	"strconv"
	"testing"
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
