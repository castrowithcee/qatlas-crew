package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The wheel over the sources scrolls them, and at their end the rows of the page below.
func TestWheelAtTheEndOfTheSourcesScrollsThePage(t *testing.T) {
	f, _ := sourcesDevice(t, 60, 16)
	f.openSources()
	r := f.page().layout(f.model).panel
	wheel := func() {
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: r.X + 2, Y: r.Y + 1})
		f.settle()
	}
	before, _ := f.model.sourcesView(r.Width, r.Height)
	wheel()
	if after, _ := f.model.sourcesView(r.Width, r.Height); after == before || f.page().first != 0 {
		t.Fatalf("the wheel did not scroll the sources alone, rows at %d", f.page().first)
	}
	for range 40 {
		wheel()
	}
	if f.page().first == 0 {
		t.Error("the page stays at the end of the sources")
	}
}
