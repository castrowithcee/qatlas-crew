package ui

import (
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
)

// offline are the actions that need no connection.
var offline = map[string]bool{actDetach: true, "settings": true, "help": true, "toggle_sidebar": true,
	"fullscreen": true, actAllFiles: true, "update": true, "open_notification_target": true, "transfers": true, "doctor": true, actSession: true, actTour: true}

// awayKey takes every key while the machine is away: what needs no
// connection works, and nothing is kept for later.
func (m *Model) awayKey(k hostKey, name string) bool {
	if !m.away() || m.pop != nil || m.inFiles() {
		return false
	}
	m.swallowed[k.Code] = true
	t, direct := m.keymap().Direct(name)
	switch {
	case k.IsRepeat:
	case direct:
		m.perform(t)
	}
	return true
}

// placeAway leaves out the surfaces that need the machine while it is away.
func (m *Model) placeAway(add func(Surface, target)) func(Surface, target) {
	if !m.away() || !m.cutOff() { // or another machine shows in the Files window
		return add
	}
	return func(s Surface, t target) {
		// Rows of another machine switch to it, those of one not reached yet wait for it.
		other := t.machine != m.machine.now.ID || m.grouped() && m.machine.now.Client == nil
		switch t.kind {
		case onSpace, onGroups, onAgent:
			if other {
				add(s, t)
			}
		case onPinned, onHost, onFull, onUnfull, onPrompt, onNotice, onToast, onUndo, onMenu, onSwitch, onEdge, onSplit, onSideToggle, onSort,
			onSpacesTab, onAgentsTab, onListHead, onSpaces, onSpaceBar, onAgents, onAgentBar,
			onFiles, onFilesTab, onFilesClose, onFilesNew, onFilesPlaces, onFilesStep, onFilesPanes, onFilesPane, onFilesLine, onPlace, onPlaces, onPlacesBar:
			add(s, t)
		case onAreaBody:
			if t.area != nil {
				add(s, t)
			}
		case onStatus:
			if t.action == statusKeys || t.action == statusPreview { // as its key does, and the end of a preview
				add(s, t)
			}
		}
	}
}

// awayText says why the machine that shows does nothing, empty while it is
// connected.
func (m *Model) awayText() string {
	one := m.facing()
	out := awayWhy(one)
	if out == "" {
		return ""
	}
	if m.started {
		out += " This is its last picture."
	}
	why, _, _ := strings.Cut(one.Reason, "\n")
	return strings.TrimSpace(out + "\n" + clean(why, false))
}

// awayWhy is the first sentence of that about a machine, "" while it is connected.
func awayWhy(one machines.Machine) string {
	name := machineName(one)
	switch one.State {
	case machines.Connected:
		return ""
	case machines.Connecting:
		return "Connecting to " + name + "."
	case machines.LoginNeeded:
		return "A login is needed for " + name + "."
	case machines.Outdated:
		return "qcrew on " + name + " does not fit this one."
	}
	return "No connection to " + name + ", trying again."
}
