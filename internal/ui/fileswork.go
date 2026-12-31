package ui

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// Files of the Files window are open for this client alone, so nothing else keeps their unsaved text.

// TextKeeper is a Keeper that gives out the text it has not saved, for when no machine can take it any more.
type TextKeeper interface{ UnsavedText() string }

// filesWork is the worst work in the tabs of the window, of one machine unless id is "".
func (m *Model) filesWork(id string) (worst Work) {
	for _, a := range slices.Concat(m.files.all(), m.files.left) {
		if id == "" || a.files.home.id == id {
			worst = max(worst, a.unsaved())
		}
	}
	return worst
}

// storeFilesOf asks the files of a machine to keep their work.
func (m *Model) storeFilesOf(id string) {
	for _, a := range m.files.all() {
		if a.files.home.id == id {
			m.storeArea(a)
		}
	}
}

// settledWork is unsaved, which no longer waits for a connection that has ended.
func (m *Model) settledWork(a *areaTab) Work {
	if a.unsaved() == WorkPending {
		a.files.client.GiveUp()
		m.storeArea(a)
	}
	return a.unsaved()
}

func (m *Model) settleFiles() {
	for _, a := range slices.Concat(m.files.all(), m.files.left) {
		m.settledWork(a)
	}
}

// closeFilesTab closes a tab of the pane with the keyboard, with its last one the pane and with the last pane the window.
// It asks about unsaved work as closeArea does.
func (m *Model) closeFilesTab(i int) {
	p := m.files.pane()
	if p == nil || i >= len(p.tabs) {
		return
	}
	a := p.tabs[i]
	work := m.settledWork(a)
	if work == WorkNone || work != WorkAtRisk && m.tabSettings().ConfirmClose == config.ConfirmNever {
		m.leaveFilesTab(a)
		return
	}
	line := "Unsaved changes are kept as a draft."
	if work == WorkAtRisk {
		line = "Unsaved changes will be lost."
	}
	m.show(&dialog{
		title: "Close tab?", lines: []string{line}, buttons: []string{"Close", "Cancel"},
		lost: func(m *Model) bool { return !slices.Contains(m.files.all(), a) },
		accept: func(m *Model) {
			a.forgone = work == WorkAtRisk
			m.leaveFilesTab(a)
		},
	})
}

// leaveFilesTab is leaveArea for a tab of the window.
func (m *Model) leaveFilesTab(a *areaTab) {
	w := &m.files
	pane, i := w.find(a)
	if pane < 0 {
		return
	}
	m.hideArea(a)
	folder := m.filesFolderTab(a)
	p := w.panes[pane]
	p.tabs = slices.Delete(p.tabs, i, i+1)
	switch {
	case p.at == i && folder >= 0 && folder != i:
		p.at = folder
		if folder > i {
			p.at--
		}
	case p.at > i || p.at == len(p.tabs):
		p.at = max(p.at-1, 0)
	}
	if len(p.tabs) == 0 {
		w.drop(pane)
	}
	w.open = w.open && len(w.panes) > 0
	if a.unsaved() != WorkNone && !a.forgone {
		w.left = append(w.left, a)
		m.storeArea(a)
	} else {
		m.endArea(a)
	}
	m.relayout()
}

// followLeftFiles has files that are left go on with a new connection, or none if their machine is gone.
func (m *Model) followLeftFiles() {
	for _, a := range slices.Clone(m.files.left) {
		switch v, ok := m.viewAt(a.files.home); {
		case !ok:
			m.settledWork(a)
		case v.State == machines.Connected && v.c != a.files.client:
			m.rebindFiles(a, v.c)
		}
	}
}

// askLeftFile asks about text that no draft holds. If its machine cannot come back, all that is left is to copy it.
func (m *Model) askLeftFile(a *areaTab) {
	label, tip, keep := "Open again", "", func(m *Model) { m.reopenFilesTab(a) }
	if _, ok := m.viewAt(a.files.home); !ok || m.files.ending != nil {
		label, tip, keep = "Copy text", "Put the text on the clipboard", func(m *Model) {
			if k, ok := a.Area.(TextKeeper); ok {
				m.clip = k.UnsavedText()
			}
			a.asked = false // the clipboard may not have got it
		}
	}
	m.show(&dialog{
		title:   a.name() + " was closed",
		lines:   []string{"Its unsaved changes for " + clean(cmp.Or(a.File(), a.where()), false) + " are kept nowhere else."},
		buttons: []string{label, "Discard"}, tips: []string{tip, ""},
		lost:  func(m *Model) bool { return !slices.Contains(m.files.left, a) },
		picks: []func(*Model){keep, func(m *Model) { m.dropLeft(a) }},
	})
}

func (m *Model) reopenFilesTab(a *areaTab) {
	m.dropLeft(a)
	a.told, a.asked, a.forgone = false, false, false
	if p := m.files.pane(); p != nil {
		p.at = len(p.tabs) - 1
	}
	m.files.insert(a)
	m.openFiles()
}

// leaveStopped leaves a session that has stopped. The work in it was kept before that, but files of the window may have
// changed since.
func (m *Model) leaveStopped(leave func(*Model)) {
	if m.filesWork("") > WorkStored {
		m.depart(departure{verb: "Leave Crew", ends: true, run: leave})
		return
	}
	leave(m)
}

// endFor ends the user interface because its session has. Text of the window that no draft holds is asked about first.
func (m *Model) endFor(err error) {
	for _, a := range m.files.all() {
		if m.settledWork(a) > WorkStored {
			m.files.ending = err // before the tab goes, for noteFiles
			m.leaveFilesTab(a)
		}
	}
	if len(m.files.left) == 0 || m.signaled {
		m.quit(err)
		return
	}
	m.files.ending = err
}
