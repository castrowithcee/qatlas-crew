package git

import "testing"

// Every target holds the cell it was found at, and the lists and the diff of the changes have their own.
func TestHoverAt(t *testing.T) {
	f := opened(t, 120, 30, demo())
	f.settle()
	f.screen()
	c, ok := f.area.current().(*changes)
	if !ok {
		t.Fatal("no changes")
	}
	var entries, lines, nothing int
	for y := range 30 {
		for x := range 120 {
			r, ok := f.area.HoverAt(x, y)
			if !ok {
				nothing++
				continue
			}
			if x < r.X || x >= r.X+r.Width || y < r.Y || y >= r.Y+r.Height {
				t.Fatalf("%d,%d is not in %v", x, y, r)
			}
			if _, on := c.entryAt(x, y); on {
				entries++
			}
			if c.onDiff(x, y) {
				lines++
			}
		}
	}
	if entries == 0 || lines == 0 || nothing == 0 {
		t.Errorf("entries %d, diff lines %d, nothing %d", entries, lines, nothing)
	}
}
