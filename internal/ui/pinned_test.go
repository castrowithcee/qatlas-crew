package ui

import (
	"fmt"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// pinned is grouped with a space "old" after it, and "docs" and "old" pinned.
func pinned(s *state.Session) {
	grouped(s)
	old := s.NewSpace("old", "")
	for _, sp := range s.Spaces {
		if sp.Name == "docs" {
			_ = s.PinSpace(sp.ID, true)
		}
	}
	_ = s.PinSpace(old, true)
}

func TestPinSpaces(t *testing.T) {
	f := start(t, 100, 30, pinned)
	app, docs := f.space("app"), f.space("docs")
	f.agent(app.Tabs[0], "claude", api.AgentBlocked)
	f.agent(docs.Tabs[0], "codex", api.AgentIdle)
	f.stack()
	f.snapshot("side_pinned")
	f.server.Requests()

	agents := func(urgent bool, want ...string) {
		t.Helper()
		f.model.side.Urgent = urgent
		var got []string
		for _, e := range f.model.agentEntries() {
			got = append(got, e.space.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("urgent %t: %v", urgent, got)
		}
	}
	agents(false, "docs", "app")
	agents(true, "docs", "app")

	f.rightClick("space:" + string(app.ID))
	f.choose("Pin to top")
	f.want(fmt.Sprintf(`space.pin {"id":%q}`, app.ID))
	if got := f.names(); !slices.Equal(got, []string{"docs", "old", "app"}) {
		t.Errorf("order %v", got)
	}
	f.rightClick("space:" + string(app.ID))
	f.choose("Unpin")
	f.want(fmt.Sprintf(`space.unpin {"id":%q}`, app.ID))
}

// Each group is ordered on its own, also while the list is scrolled.
func TestDragPinnedSpaces(t *testing.T) {
	for _, height := range []int{30, 16} {
		f := start(t, 100, height, func(s *state.Session) {
			pinned(s)
			s.NewSpace("web", "")
		})
		move := func(name string, index int) string {
			return fmt.Sprintf(`space.move {"id":%q,"index":%d}`, f.space(name).ID, index)
		}
		row := func(name string) (int, int) { return f.find("space:" + string(f.space(name).ID)) }
		drag := func(name string, to int) {
			t.Helper()
			x, y := row(name)
			step := 1
			if to < y {
				step = -1
			}
			f.drag(x, y, [2]int{x, y + step}, [2]int{x, to})
		}
		_, top := row("docs")
		// A pinned space dragged far down goes to the end of the pinned ones.
		drag("docs", f.model.side.parts(f.model.layout().side).spaces.Y+f.model.side.parts(f.model.layout().side).spaces.Height-1)
		f.want(move("docs", 1))
		drag("docs", top-1)
		f.want(move("docs", 0))

		// One of the others dragged to the very top stays below the pinned.
		f.model.side.firstSpace = len(f.model.spaceEntries())
		f.send(wakeMsg{})
		x, y := row("web")
		f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: 1})
		if slot := f.model.side.slot; slot == nil || slot.before != f.space("app").ID {
			t.Errorf("height %d: slot %+v", height, slot)
		}
		f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: 1})
		f.want(move("web", 2))
	}
}
