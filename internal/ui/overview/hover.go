package overview

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// HoverAt implements ui.Hoverer, in the order click reads them.
func (a *Area) HoverAt(x, y int) (ui.Rect, bool) {
	if a.at == nil {
		return ui.Rect{}, false
	}
	if r, ok := ui.HoverTarget(a.keys, nil, x, y); ok {
		return r, true
	}
	for _, s := range a.spots {
		if y == s.rect.Y && x >= s.rect.X && x < s.rect.X+s.rect.Width {
			return ui.Rect(s.rect), true
		}
	}
	if a.onBar(x, y) {
		return ui.Rect{X: x, Y: a.bodyY, Width: 1, Height: a.bar.Height}, true
	}
	return a.itemRect(x, y)
}

// itemRect is all lines of the item at x, y, such as those of a card.
func (a *Area) itemRect(x, y int) (ui.Rect, bool) {
	row := y - a.bodyY
	if row < 0 || row >= len(a.hits) {
		return ui.Rect{}, false
	}
	i := slices.IndexFunc(a.hits[row], func(h hit) bool { return x >= h.from && x < h.to })
	if i < 0 {
		return ui.Rect{}, false
	}
	found := a.hits[row][i]
	has := func(row int) bool { return slices.Contains(a.hits[row], found) }
	first, last := row, row
	for first > 0 && has(first-1) {
		first--
	}
	for last+1 < len(a.hits) && has(last+1) {
		last++
	}
	to := found.to
	if a.bar.Shown() {
		to = min(to, a.width-1)
	}
	return ui.Rect{X: found.from, Y: a.bodyY + first, Width: to - found.from, Height: last - first + 1}, x < to
}
