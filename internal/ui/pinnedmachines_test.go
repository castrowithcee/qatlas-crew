package ui

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// pin pins the space of a machine, as another client would.
func (f *fleet) pin(target string) {
	f.servers[target].Change(func(s *state.Session) { _ = s.PinSpace(spaceID, true) })
	f.settle()
}

func (f *fleet) pinnedKeys() (out []state.ID) {
	for _, p := range f.model.pinnedSpaces(f.model.views()) {
		out = append(out, p.key())
	}
	return out
}

func TestPinnedAcrossMachines(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one", "two")
		file := filepath.Join(t.TempDir(), "sidebar.json")
		f.model.side.file = file
		if f.surface("pinned") {
			t.Error("a heading without anything pinned")
		}
		f.pin("one")
		f.pin("two")
		here, one, two := state.ID(spaceID), state.ID(f.key("one", spaceID)), state.ID(f.key("two", spaceID))
		f.pin("")
		if got := f.pinnedKeys(); !slices.Equal(got, []state.ID{here, one, two}) {
			t.Fatalf("order %v", got)
		}
		f.snapshot("machines_pinned")

		// Dragged across machines, the order is the client's and saved.
		f.quiet()
		x, y := f.find("space:" + string(two))
		_, top := f.find("space:" + string(here))
		f.drag(x, y, [2]int{x, y - 1}, [2]int{x, top - 1})
		f.settle()
		if got := f.pinnedKeys(); !slices.Equal(got, []state.ID{two, here, one}) {
			t.Errorf("dragged order %v", got)
		}
		f.wants("two")
		saved, err := LoadSidebar(file)
		if err != nil || !slices.Equal(saved.PinOrder, []state.ID{two, here, one}) {
			t.Errorf("saved %v, %v", saved.PinOrder, err)
		}

		// A collapsed machine hides nothing that is pinned.
		f.on("host:" + f.id("one"))
		f.settle()
		if !f.surface("space:" + string(one)) {
			t.Error("the pinned space went with its machine")
		}
		f.on("pinned")
		f.settle()
		if f.surface("space:"+string(one)) || f.surface("space:"+string(here)) {
			t.Error("Pinned did not collapse")
		}
		f.snapshot("machines_pinned_folded")
		f.on("pinned")

	})
}

// A machine that is not reached keeps its pinned spaces, and the narrow view and
// the hidden sidebar have the same sections.
func TestPinnedOfAnUnreachableMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one", "two")
		for _, target := range []string{"one", "two", ""} {
			f.pin(target)
		}
		one := state.ID(f.key("one", spaceID))
		f.lose("one", errors.New("no route to host"))
		if !f.surface("space:" + string(one)) {
			t.Error("the pinned space of an unreachable machine is gone")
		}
		f.sees("one ○", true)

		f.send(tea.WindowSizeMsg{Width: 40, Height: 40})
		f.on("switch")
		f.snapshot("machines_pinned_narrow")
		f.on("sw:pinned")
		if f.surface("sw:space:"+string(one)) || !f.surface("sw:pinned") {
			t.Error("Pinned did not collapse in the narrow view")
		}
		f.on("sw:pinned")
		f.on("switch")
		f.send(tea.WindowSizeMsg{Width: wide, Height: 24})
		f.on("sidetoggle")
		f.snapshot("machines_pinned_strip")
	})
}

func TestKeepUnlisted(t *testing.T) {
	got := keepUnlisted([]state.ID{"a", "away", "b"}, []state.ID{"b", "a", "c"})
	if want := []state.ID{"b", "away", "a", "c"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
