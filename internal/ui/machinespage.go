package ui

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	sectionMachines = "Machines"

	sshNote = "Uses the ssh of this machine with your keys and settings."
)

var machinesSection int

// Set up here because the section leads back to what opens it.
func init() {
	machinesSection = slices.IndexFunc(settingsSections, func(s settingsSection) bool { return s.name == sectionMachines })
}

// openMachines opens the settings at the saved machines.
func (m *Model) openMachines() {
	m.show(&settingsPage{path: m.side.ConfigFile, file: config.ReadFile(m.side.ConfigFile), section: machinesSection})
}

// hostState says in words how a connection stands.
func hostState(one machines.Machine) string {
	sign, _ := hostMark(one)
	words := "no connection, trying again"
	switch one.State {
	case machines.Connected:
		words = "connected"
	case machines.Connecting:
		words = "connecting"
	case machines.LoginNeeded:
		words = "needs you to sign in"
	case machines.Outdated:
		words = "qcrew there does not fit"
	}
	return sign.text + " " + words
}

// machineItems is the content of the section Machines.
func machineItems(m *Model, p *settingsPage) []settingsItem {
	if !m.canSetUp() {
		return []settingsItem{{hint: "Only the machine of this session shows here. Start qcrew without --remote for all of yours."}}
	}
	var out []settingsItem
	if err := m.machine.all.Trouble(); err != nil {
		out = append(out, settingsItem{hint: clean(err.Error(), true)})
	}
	for _, v := range m.views()[1:] {
		out = append(out, m.machineItem(v))
	}
	return append(out, settingsItem{hint: sshNote,
		controls: []settingsControl{{label: "+ Add machine", run: func(m *Model, p *settingsPage) { m.addMachine(p, "", "") }}}})
}

func (m *Model) machineItem(v *machineView) settingsItem {
	id := v.ID
	at := clean(v.Target, false)
	if v.Session != session.Default {
		at += " · session " + clean(v.Session, false)
	}
	it := settingsItem{label: machineName(v.Machine), state: hostState(v.Machine),
		hint: strings.TrimSpace(at + "\n" + clean(v.Reason, true))}
	button := func(label string, main bool, run func(m *Model, p *settingsPage)) {
		it.controls = append(it.controls, settingsControl{label: label, on: main, run: run})
	}
	switch v.State {
	case machines.LoginNeeded:
		button("Sign in", true, func(m *Model, p *settingsPage) { m.signIn(id, p, false) })
	case machines.Outdated:
		button(setUpLabel, true, func(m *Model, p *settingsPage) { m.repairMachine(id, p) })
	default:
		button("Reconnect", false, func(m *Model, _ *settingsPage) { m.tryAgain(id) })
	}
	button("Rename", false, func(m *Model, p *settingsPage) { m.renameMachine(id, p) })
	button("Remove", false, func(m *Model, p *settingsPage) { m.askRemoveMachine(id, p) })
	return it
}

func machineGone(id string) func(*Model) bool {
	return func(m *Model) bool { _, ok := m.viewOf(id); return !ok }
}

func (m *Model) renameMachine(id string, under overlay) {
	v, ok := m.viewOf(id)
	if !ok || !m.canSetUp() {
		return
	}
	field := newRenaming(clean(v.Name, false))
	m.show(&dialog{
		title: "Rename machine", input: &field, buttons: []string{"Save", "Cancel"}, lost: machineGone(id), under: under,
		accept: func(m *Model) {
			if name := strings.TrimSpace(field.String()); name != "" && name != v.Name {
				m.changeMachines("Not renamed", under, func(l store.Layout) error {
					_, err := remote.Rename(l, id, name)
					return err
				})
			}
		},
	})
}

func (m *Model) askRemoveMachine(id string, under overlay) {
	v, ok := m.viewOf(id)
	if !ok || !m.canSetUp() {
		return
	}
	lines := []string{"Its spaces and programs go on over there."}
	if id == m.machine.now.ID && m.unsaved("") > WorkStored {
		lines = append(lines, "Unsaved changes there are lost.")
	}
	m.show(&dialog{
		title: `Remove "` + machineName(v.Machine) + `"?`, lines: lines, buttons: []string{"Remove", "Cancel"},
		lost: machineGone(id), under: under,
		accept: func(m *Model) {
			m.changeMachines("Not removed", under, func(l store.Layout) error {
				_, err := remote.Remove(l, id)
				return err
			})
		},
	})
}
