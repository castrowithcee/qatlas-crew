package overview

import "testing"

// A card of the list is one target over all its lines, and a click on it does something.
func TestHoverAt(t *testing.T) {
	for _, cards := range []bool{false, true} {
		f := start(t, 100, 34, many(15))
		f.open()
		if cards {
			f.click("v Cards")
		}
		var rows, nothing, tallest int
		for y := range 34 {
			for x := range 100 {
				r, ok := f.area.HoverAt(x, y)
				if !ok {
					nothing++
					continue
				}
				if x < r.X || x >= r.X+r.Width || y < r.Y || y >= r.Y+r.Height {
					t.Fatalf("%d,%d is not in %v", x, y, r)
				}
				if f.area.itemAt(x, y) >= 0 {
					rows++
					tallest = max(tallest, r.Height)
				}
			}
		}
		if rows == 0 || nothing == 0 || cards && tallest < 2 {
			t.Errorf("cards %t: %d cells of items, %d of nothing, %d lines high", cards, rows, nothing, tallest)
		}
	}
}
