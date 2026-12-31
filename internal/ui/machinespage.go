package ui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	sectionMachines = "Machines"

	machinesNote = "Work on another computer from this window. Its spaces stand in the sidebar next to yours.\n" +
		"Programs you start there run there and go on when you close qcrew or lose the connection."
	addNote = "Pick one from your ssh config or enter it once. qcrew asks before it installs itself there."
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
func hostState(v *machineView) string {
	switch v.State {
	case machines.Connected:
		if n := len(v.c.Spaces()); n != 1 {
			return "connected, " + strconv.Itoa(n) + " spaces"
		}
		return "connected, 1 space"
	case machines.Connecting:
		return "connecting"
	case machines.LoginNeeded:
		return "needs you to sign in"
	case machines.Outdated:
		return "qcrew there does not fit"
	}
	return "no connection, trying again"
}

// machineItems is the content of the section Machines.
func machineItems(m *Model, p *settingsPage) []settingsItem {
	if !m.canSetUp() {
		return []settingsItem{{hint: "Only the machine of this session shows here. Start qcrew without --remote for all of yours."}}
	}
	out := []settingsItem{{hint: machinesNote}}
	if err := m.machine.all.Trouble(); err != nil {
		out = append(out, settingsItem{hint: clean(err.Error(), true)})
	}
	for _, one := range m.machine.all.Saved() {
		out = append(out, m.machineItem(one))
	}
	return append(out, settingsItem{hint: addNote,
		controls: []settingsControl{{label: "Add machine", run: func(m *Model, p *settingsPage) { m.addMachine(p) }}}})
}

// machineItem is a saved machine, which has no view while it is switched off.
func (m *Model) machineItem(one remote.Machine) settingsItem {
	id := one.ID
	at := clean(one.Target, false)
	if one.SSHConfig != "" {
		at += " · " + shortPath(one.SSHConfig)
	}
	if one.Session != session.Default {
		at += " · session " + clean(one.Session, false)
	}
	it := settingsItem{label: clean(one.Name, false), hint: at, mark: span{"○", look.Current().Quiet},
		state: "switched off, not in the sidebar"}
	v, on := m.viewOf(id)
	if on {
		it.mark, _ = hostMark(v.Machine)
		it.state = hostState(v)
		it.hint = strings.TrimSpace(at + "\n" + clean(v.Reason, true))
		switch v.State {
		case machines.LoginNeeded:
			it.controls = append(it.controls, settingsControl{label: "Sign in", on: true,
				run: func(m *Model, p *settingsPage) { m.signIn(id, p, false) }})
		case machines.Outdated:
			it.controls = append(it.controls, settingsControl{label: setUpLabel, on: true,
				run: func(m *Model, p *settingsPage) { m.repairMachine(id, p) }})
		}
	}
	if one.NoAutoUpdate && m.autoUpdates() {
		it.state += ", not updated automatically"
	}
	it.controls = append(it.controls,
		switchOf(on, func(m *Model, p *settingsPage) { m.switchMachine(id, !on, p) }),
		settingsControl{label: "More", run: func(m *Model, p *settingsPage) { m.machineMenu(id, p) }})
	return it
}

// machineMenu opens what is seldom needed for a machine, below the control that
// was pressed.
func (m *Model) machineMenu(id string, p *settingsPage) {
	var entries []entry
	if _, on := m.viewOf(id); on {
		entries = append(entries, entry{label: "Reconnect", run: func(m *Model) { m.tryAgain(id) }})
	}
	entries = append(entries,
		entry{label: "Rename", run: func(m *Model) { m.renameMachine(id, p) }})
	if one, ok := m.savedMachine(id); ok && m.autoUpdates() {
		label := "Do not update automatically"
		if one.NoAutoUpdate {
			label = "Update automatically"
		}
		entries = append(entries, entry{label: label, run: func(m *Model) {
			m.changeMachines("Not changed", p, func(l store.Layout) error {
				_, err := remote.SetAutoUpdate(l, id, one.NoAutoUpdate)
				return err
			})
		}})
	}
	entries = append(entries,
		sep,
		entry{label: "Remove", run: func(m *Model) { m.askRemoveMachine(id, p) }})
	m.openMenuOver(p, p.pressed.X, p.pressed.Y+1, machineGone(id), entries)
}

// autoUpdates reports whether the settings have other machines updated by themselves.
func (m *Model) autoUpdates() bool {
	return m.canSetUp() && m.side.Setup.AutoUpdates != nil && m.side.Setup.AutoUpdates()
}

// switchMachine switches a machine on or off. Its programs go on either way.
func (m *Model) switchMachine(id string, on bool, under overlay) {
	set := func(m *Model) {
		m.changeMachines("Not changed", under, func(l store.Layout) error {
			_, err := remote.SetEnabled(l, id, on)
			return err
		})
	}
	one, ok := m.savedMachine(id)
	if !ok {
		return
	}
	lost := m.lostWith(id)
	if on || len(lost) == 0 {
		set(m)
		return
	}
	m.show(&dialog{
		title: `Switch off "` + clean(one.Name, false) + `"?`, buttons: []string{"Switch off", "Cancel"},
		lines: append([]string{"Its spaces and programs go on over there."}, lost...),
		lost:  machineGone(id), under: under, accept: set,
	})
}

// lostWith says what the user loses here without a machine.
func (m *Model) lostWith(id string) (out []string) {
	if id == m.machine.now.ID && m.unsaved("") > WorkStored || m.parkedWork(id) > WorkStored {
		out = append(out, "Unsaved changes there are lost.")
	}
	if m.filesWork(id) == WorkAtRisk {
		out = append(out, "Unsaved text of the Files window there can then only be copied.")
	}
	m.storeFilesOf(id)
	if m.transfers.uses(id) {
		out = append(out, transfersStop)
	}
	prompts := 0
	for _, w := range m.prompts {
		if w.home.id == id && w.modified() {
			prompts++
		}
	}
	return append(out, unsentNote(prompts)...)
}

// savedMachine finds a saved machine, on or off.
func (m *Model) savedMachine(id string) (remote.Machine, bool) {
	if !m.canSetUp() {
		return remote.Machine{}, false
	}
	all := m.machine.all.Saved()
	i := slices.IndexFunc(all, func(one remote.Machine) bool { return one.ID == id })
	if i < 0 {
		return remote.Machine{}, false
	}
	return all[i], true
}

func machineGone(id string) func(*Model) bool {
	return func(m *Model) bool { _, ok := m.savedMachine(id); return !ok }
}

func (m *Model) renameMachine(id string, under overlay) {
	v, ok := m.savedMachine(id)
	if !ok {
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
	v, ok := m.savedMachine(id)
	if !ok {
		return
	}
	lines := append([]string{"Its spaces and programs go on over there."}, m.lostWith(id)...)
	m.show(&dialog{
		title: `Remove "` + clean(v.Name, false) + `"?`, lines: lines, buttons: []string{"Remove", "Cancel"},
		lost: machineGone(id), under: under,
		accept: func(m *Model) {
			m.changeMachines("Not removed", under, func(l store.Layout) error {
				_, err := remote.Remove(l, id)
				return err
			})
		},
	})
}
