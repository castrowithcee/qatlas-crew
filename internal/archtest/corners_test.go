package archtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// squareCorner is a corner of a window: every upper and the lower right one, and the lower left one where a frame
// goes on from it. A branch of a tree, such as "└─ name", is none.
var squareCorner = regexp.MustCompile(`[┌┐┘]|└──|└─┘`)

// The screens that the tests of the interface compare are every screen there is, and none has a window with square
// corners.
func TestNoScreenHasSquareCorners(t *testing.T) {
	screens := 0
	err := filepath.WalkDir("../ui", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(filepath.ToSlash(path), "/testdata/") || filepath.Ext(path) != ".txt" {
			return err
		}
		screens++
		data, err := os.ReadFile(path)
		for i, line := range strings.Split(string(data), "\n") {
			if squareCorner.MatchString(line) {
				t.Errorf("%s:%d has a square corner: %s", path, i+1, line)
				break
			}
		}
		return err
	})
	if err != nil || screens == 0 {
		t.Fatalf("read %d screens: %v", screens, err)
	}
}
