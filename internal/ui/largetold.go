package ui

import (
	"cmp"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
)

// takeTold says in a toast what a server of any machine has sent an agent by itself, also about a pane in sight.
func (m *Model) takeTold() {
	said := false
	for _, one := range m.machines() {
		if one.Client == nil {
			continue
		}
		for _, e := range one.Client.LargeTold() {
			m.alerts.toasts.Add(m.now(), toldToast(one, e))
			said = true
		}
	}
	if said {
		m.tellDue()
	}
}

func toldToast(one machines.Machine, e api.Event) notify.Toast {
	agent := cmp.Or(notify.Clean(e.Told.Agent, 24), "agent")
	where, key := "", string(e.Pane)
	if sp, tab := findPane(one.Client, e.Pane); sp != nil {
		where = place(one.Client, sp, tab)
	} else {
		for _, sp := range one.Client.Spaces() {
			if sp.ID == e.Space {
				where = sp.Name
			}
		}
		key = ""
	}
	if one.ID != machines.Own {
		where = one.Name + " · " + where
		if key != "" {
			key = one.ID + keySign + key
		}
	}
	what := ""
	if n := e.Told.Files; n > 0 {
		what = counted(n, "file", "files")
	}
	if n := e.Told.Functions; n > 0 {
		if what != "" {
			what += ", "
		}
		what += counted(n, "function", "functions")
	}
	t := notify.Toast{Pane: key, Stays: true, Title: "Large files sent to " + agent,
		Body: notify.Clean(where, 64) + " · " + what}
	if e.Told.Unsent {
		t.Level, t.Title = notify.Warning, "Large files not sent to "+agent
		t.Body = "In its input field · " + t.Body
	}
	return t
}
