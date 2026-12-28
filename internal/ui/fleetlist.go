package ui

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// The lists show the spaces and agents of all machines. An id means something
// only on its machine, so a list tells entries apart by a key of both.

// machineView is a machine as the lists show it, with what it knows.
type machineView struct {
	machines.Machine
	c *client.Client
}

// views lists the machines, this one first. The one that shows is as the model
// knows it.
func (m *Model) views() []*machineView {
	var out []*machineView
	for _, one := range m.machines() {
		c := orNone(one.Client)
		if one.ID == m.machine.now.ID {
			one, c = m.machine.now, m.client.Client
		}
		out = append(out, &machineView{one, c})
	}
	return out
}

func (m *Model) viewOf(id string) (*machineView, bool) {
	views := m.views()
	i := slices.IndexFunc(views, func(v *machineView) bool { return v.ID == id })
	if i < 0 {
		return nil, false
	}
	return views[i], true
}

// grouped reports that there are other machines, which the lists then name.
func (m *Model) grouped() bool { return len(m.machines()) > 1 }

// scopedID names a space, group or pane among those of all machines. On this
// machine it is the id itself.
func scopedID(machine string, id state.ID) state.ID {
	if machine == machines.Own {
		return id
	}
	return state.ID(machine) + "/" + id
}

func splitKey(key state.ID) (machine string, id state.ID) {
	if i := strings.LastIndexByte(string(key), '/'); i >= 0 {
		return string(key[:i]), key[i+1:]
	}
	return machines.Own, key
}

// foldID is scopedID for the machine that shows.
func (m *Model) foldID(id state.ID) state.ID { return scopedID(m.machine.now.ID, id) }

// openSpace shows a space or group, on whichever machine it is.
func (m *Model) openSpace(machine string, id state.ID) {
	v, ok := m.viewOf(machine)
	unreached := ok && m.unreached(v)
	switch {
	case unreached && v.State == machines.LoginNeeded:
		m.signIn(machine, nil, false)
		return
	case machine == m.machine.now.ID && !unreached:
		m.openEntry(id)
		return
	}
	m.showMachine(machine, destination{space: id})
}

// openAgent shows the pane of an agent, on whichever machine it is.
func (m *Model) openAgent(machine string, pane state.ID) {
	if machine == m.machine.now.ID {
		m.goToPane(pane)
		return
	}
	m.showMachine(machine, destination{pane: pane})
}

// onMachine runs fn with the machine showing, which it switches to before. All
// that fn does is then about that machine. It does nothing for one that is not
// connected.
func (m *Model) onMachine(id string, to destination, fn func(*Model)) {
	v, ok := m.viewOf(id)
	switch {
	case !ok:
	case id == m.machine.now.ID:
		fn(m)
	case v.State == machines.Connected:
		to.then = fn
		m.showMachine(id, to)
	}
}

// spaceRef is a space of one of the machines.
type spaceRef struct {
	view *machineView
	id   state.ID
}

// allSpaces lists the spaces in the order the lists show them.
func (m *Model) allSpaces() []spaceRef {
	var out []spaceRef
	for _, p := range m.listed() {
		out = append(out, spaceRef{p.view, p.space.ID})
	}
	return out
}
