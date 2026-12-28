package ui

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// asksDetached reports that detached processes are a reason to ask before closing. With the setting
// that ends them they are none.
func asksDetached(found api.CloseCheck) bool {
	return len(found.Detached) > 0 && found.EndsDetached != api.EndsOthers
}

// detachedLines names what left the terminal, and what closing does with it.
func detachedLines(found api.CloseCheck, now time.Time) []string {
	if !asksDetached(found) {
		return nil
	}
	all := found.EndsDetached == api.EndsAll
	head := "Detached from the terminal, these go on after closing:"
	if all {
		head = "Detached from the terminal, these end with it, known services included:"
	}
	out := []string{head}
	for _, one := range found.Detached {
		line := "  " + clean(one.Name, false) + " · " + processAge(one.StartedMS, now)
		switch {
		case one.Service != "" && all:
			line += " · known service"
		case one.Service != "":
			line += " · known service, stays"
		}
		out = append(out, line)
	}
	return out
}

// endablePanes are the panes of the processes that "End all" would take, nil if there is none.
func endablePanes(found api.CloseCheck) (panes []state.ID) {
	if found.EndsDetached != "" {
		return nil
	}
	for _, one := range found.Detached {
		if one.Service == "" && !slices.Contains(panes, one.Pane) {
			panes = append(panes, one.Pane)
		}
	}
	return panes
}

// offerEnding turns the question to close into the one that can also end what detached.
func offerEnding(d *dialog, found api.CloseCheck) {
	panes := endablePanes(found)
	if panes == nil {
		return
	}
	closes := d.accept
	d.buttons = []string{"End all and close", "Close, keep running", "Cancel"}
	d.tips = []string{"End the listed processes, then close (known services stay)", "Close and leave them running",
		"Keep it open"}
	ends := func(m *Model) { m.endThenClose(panes, closes) }
	if tooOldToEnd(found.Detached) {
		ends = (*Model).tellCannotEnd
	}
	d.picks = []func(*Model){ends, closes, nil}
}

// tooOldToEnd reports that the server that found the processes has no way to end them.
func tooOldToEnd(found []api.Leftover) bool {
	return slices.ContainsFunc(found, func(one api.Leftover) bool { return one.ID == "" })
}

func (m *Model) tellCannotEnd() { m.tellOutdated(m.machine.now.ID, "Ending leftover processes") }

// endThenClose ends what detached from the panes and then closes. If the server refuses, nothing closes.
func (m *Model) endThenClose(panes []state.ID, closes func(*Model)) {
	m.client.Call(api.MethodLeftoverEnd, api.LeftoverEnd{All: true, Panes: panes}, func(res json.RawMessage, err error) {
		var done api.LeftoverEnded
		if err == nil {
			err = json.Unmarshal(res, &done)
		}
		if err != nil {
			m.hintRefused("Not closed: " + client.Complaint(err))
			return
		}
		if len(done.Left) > 0 {
			m.hintRefused(stillRunning(done.Left))
		}
		closes(m)
	})
}

// takeLeftBehind tells of processes that a pane left behind without anyone being asked, with a note
// that leads to their list.
func (m *Model) takeLeftBehind() {
	told := false
	for _, one := range m.machines() {
		if one.Client == nil || !one.Client.LeftBehind() {
			continue
		}
		title := "Processes left behind"
		if one.ID != machines.Own {
			title += " on " + clean(one.Name, false)
		}
		m.alerts.toasts.Add(m.now(), notify.Toast{Title: title, Body: "Click to see them.", Leftovers: true, Machine: one.ID})
		told = true
	}
	if told {
		m.tellDue()
		m.relayout()
	}
}
