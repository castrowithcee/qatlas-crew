package git

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

func TestEnterBringsBackTheCommitTheWheelLeft(t *testing.T) {
	f, _ := withHistory(t, 120, 24, 100)
	f.click("History")
	for range 5 {
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 60, Y: 10})
	}
	f.settle()
	f.screen()
	log := f.history().log
	if log.sel != 0 || log.list.top < 5*tui.WheelTextLines/max(log.list.height, 1) {
		t.Fatalf("selected %d, first %d", log.sel, log.list.top)
	}
	f.press(enter)
	if f.history().commit != nil || log.list.top != 0 {
		t.Fatalf("enter acted on a commit out of view, first %d", log.list.top)
	}
	f.press(enter)
	if f.history().commit == nil {
		t.Fatal("enter does not show the commit in view")
	}
}
