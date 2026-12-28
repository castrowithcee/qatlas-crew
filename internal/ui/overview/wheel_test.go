package overview

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestEnterBringsBackTheRepositoryTheWheelLeft(t *testing.T) {
	f := start(t, 100, 20, many(15))
	f.open()
	for range 4 {
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 30, Y: 12})
	}
	f.sync()
	f.screen()
	if f.area.at.sel != 0 || f.area.at.top == 0 {
		t.Fatalf("selected %d, first line %d", f.area.at.sel, f.area.at.top)
	}
	f.press("enter")
	f.screen()
	if f.area.at.detail {
		t.Fatal("enter opened a repository out of view")
	}
	f.press("enter")
	if !f.area.at.detail {
		t.Fatal("enter does not open the repository in view")
	}
}
