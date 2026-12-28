package files

import (
	"strconv"
	"testing"
)

// The view in the second sidebar, where it covers the terminals and where it stands beside them. A long name keeps its
// room before size and date.
func TestInTheSecondSidebar(t *testing.T) {
	const long = "a_long_file_name_of_a_document.md"
	for width, sizes := range map[int]bool{80: true, 120: false, 200: true} {
		d := demo()
		d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], file(long))
		f := start(t, width, 20, d)
		f.click("▱")
		f.see("main.go")
		if width == 120 {
			f.see("a_long_file_name")
		} else {
			f.see(long)
		}
		if f.shows("SIZE") != sizes {
			t.Errorf("width %d: sizes shown is %v", width, !sizes)
		}
		f.snapshot("dock_" + strconv.Itoa(width))
	}
}
