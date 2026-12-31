package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// departure is what the user does once unsaved work is kept.
type departure struct {
	verb string
	run  func(*Model)
	ends bool // the user interface, and with it what is being copied
	sure bool // unsaved work may be lost
	// keeps the views of the second sidebar with what is in them.
	keeps bool
	// quiet stays without a question if unsaved work cannot be kept.
	quiet bool
}

// detach ends the client once unsaved work is kept, and asks if it cannot be.
func (m *Model) detach() {
	if u := m.side.Updates; u != nil {
		u.Chosen = ""
	}
	m.depart(departure{verb: "Detach", ends: true, run: func(m *Model) { m.quit(nil) }})
}

func (m *Model) depart(d departure) {
	again := m.leaving != nil && m.leaving.verb == d.verb
	m.leaving = &d
	if again { // asked again while a draft does not come through
		m.askLose()
		return
	}
	m.store()
}

// tryLeave departs when nothing is left to wait for. It is not called while the
// answers of a server are taken in.
func (m *Model) tryLeave() {
	d := m.leaving
	if d == nil {
		return
	}
	if m.away() {
		m.client.GiveUp()
	}
	if !d.keeps {
		m.settleFiles()
	}
	switch work := m.workLostBy(d); {
	case work == WorkPending && !d.sure:
	case (work == WorkAtRisk || m.stopsCopying(d)) && !m.signaled && !d.sure:
		m.askLose()
	default:
		m.leaving = nil
		d.run(m)
	}
}

// workLostBy is the worst work that ends with d.
func (m *Model) workLostBy(d *departure) Work {
	if !d.keeps {
		return max(m.unsaved(""), m.parkedWork(""), m.filesWork(""))
	}
	tabs := slices.DeleteFunc(slices.Clone(m.areas.tabs), (*areaTab).docked)
	return worstWork(append(tabs, m.areas.left...))
}

// stopsCopying reports that files are being copied, which d ends.
func (m *Model) stopsCopying(d *departure) bool { return d.ends && len(m.transfers.copying()) > 0 }

func (m *Model) askLose() {
	d := m.leaving
	m.leaving = nil
	if d.quiet {
		return
	}
	var lines []string
	if m.workLostBy(d) > WorkStored {
		lines = append(lines, "Unsaved changes cannot be kept as a draft and will be lost.")
	}
	if m.stopsCopying(d) {
		lines = append(lines, transfersStop)
	}
	m.show(&dialog{
		title: d.verb + "?", lines: lines,
		buttons: []string{"Cancel", d.verb}, picks: []func(*Model){nil, func(m *Model) { d.sure, m.leaving = true, d }},
	})
}

// keepNote are the lines a closing question adds about unsaved work of a space or worktree group and what is being
// copied.
func (m *Model) keepNote(space state.ID) (out []string) {
	if m.stopsWith(space) {
		out = append(out, transfersStop)
	}
	return append(out, m.workNote(space)...)
}

// workNote is what keepNote says about unsaved work, also of a tab alone.
func (m *Model) workNote(id state.ID) []string {
	work := m.unsaved(id)
	if work == WorkNone {
		return nil
	}
	m.store()
	if work == WorkAtRisk {
		return []string{"Unsaved changes will be lost."}
	}
	return []string{"Unsaved changes are kept as a draft."}
}

// forgoes returns what the answer to a question with workNote has to do: the user agrees to lose what is at risk now.
func (m *Model) forgoes(id state.ID) func() {
	var lost []*areaTab
	for _, a := range m.areas.tabs {
		if a.within(id) && a.unsaved() == WorkAtRisk {
			lost = append(lost, a)
		}
	}
	return func() {
		for _, a := range lost {
			a.forgone = true
		}
	}
}
