package ui

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestCollapseAMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one", "two")
		file := filepath.Join(t.TempDir(), "sidebar.json")
		f.model.side.file = file
		one := f.id("one")
		f.servers["one"].SetAgents(spaceID, api.AgentBlocked)
		f.agent("one", api.AgentBlocked)
		f.on("host:" + one)
		f.settle()
		if f.surface("space:"+f.key("one", spaceID)) || !f.surface("space:"+f.key("two", spaceID)) || !f.surface("space:"+spaceID) {
			t.Error("the wrong spaces show")
		}
		f.sees("▸ ● one", true) // the waiting agent stays in sight
		saved, err := LoadSidebar(file)
		if err != nil || len(saved.Collapsed) != 1 {
			t.Fatalf("saved %v, %v", saved.Collapsed, err)
		}
		f.snapshot("machines_folded")

		f.goTo("one") // its heading stands for the space
		f.quiet()
		f.rightClick("host:" + one)
		f.choose("Expand")
		if !f.surface("space:" + f.key("one", spaceID)) {
			t.Error("it did not expand")
		}
		f.wants("one")
	})
}

func TestCollapseByKeyboard(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one", "two")
		here, there := "space:"+spaceID, "space:"+f.key("one", spaceID)
		f.send(keys("ctrl+b", "w", "space")...)
		if f.surface(here) {
			t.Error("this machine did not collapse")
		}
		f.send(keys("down", "space")...)
		if f.surface(there) || f.surface(here) {
			t.Error("the next one did not")
		}
		f.send(keys("up")...) // the preview opens what it goes to, as in herdr
		if !f.surface(here) || f.surface(there) {
			t.Error("the preview is out of sight")
		}
		f.send(keys("down", "enter")...)
		f.settle()
		if f.model.machine.now.Target != "one" {
			t.Errorf("%q shows", f.model.machine.now.Target)
		}
	})
}

func TestCollapseInTheNarrowView(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := among(t, "one")
		one := f.id("one")
		f.send(tea.WindowSizeMsg{Width: 40, Height: 40})
		f.on("switch")
		f.on("sw:host:" + one)
		f.settle()
		if f.surface("sw:space:"+f.key("one", spaceID)) || !f.surface("sw:space:"+spaceID) {
			t.Error("the wrong spaces show")
		}
		f.snapshot("machines_folded_narrow")
		f.rightClick("sw:host:" + one)
		f.choose("Expand")
		f.on("switch")
		if !f.surface("sw:space:" + f.key("one", spaceID)) {
			t.Error("it did not expand")
		}
		f.rightClick("sw:host:" + one)
		f.choose("Machines")
		if f.page().section != machinesSection {
			t.Error("the heading does not lead to the machines")
		}
		f.snapshot("settings_machines_narrow")
	})
}

// With this machine alone nothing hides its spaces.
func TestCollapsedMachineAlone(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t)
		f.send(does(func(m *Model) { m.fold(hostFoldKey("")) }))
		if !f.surface("space:" + spaceID) {
			t.Error("the spaces are gone")
		}
	})
}
