package ui

import (
	"crypto/rand"
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// A server sends an agent nothing by itself while a window holds text for it. It knows that only from here.

// draftReports is what the servers were told about the text in the windows.
type draftReports struct {
	self   string              // names this client, also after a new connection
	before map[string][]string // by machine, the clients before an update, whose text is here now
	told   map[*client.Client]string
}

// owner names this client at a machine. A server that is there twice, as this machine and as another one, has two.
func (d *draftReports) owner(machine string) string {
	if d.self == "" {
		d.self = rand.Text()
	}
	return d.self + " " + machine
}

// holdsText reports whether the agent of the window must be left alone. While the window asks for the field nobody knows
// what it will hold.
func (w *promptWindow) holdsText() bool {
	return !w.gone && (w.editor == nil || w.writing || w.placed || !w.blank())
}

// tellDrafts says at every machine for which panes there is text, at first also that there is none.
func (m *Model) tellDrafts() {
	m.reportDrafts(func(one machines.Machine) (panes []state.ID) {
		for _, w := range m.prompts {
			if w.home == homeOf(one) && w.holdsText() {
				panes = append(panes, w.pane)
			}
		}
		return panes
	})
}

func (m *Model) reportDrafts(panes func(machines.Machine) []state.ID) {
	told := map[*client.Client]string{}
	for _, one := range m.machines() {
		c := one.Client
		if c == nil || !c.Can(proto.CapLargeTell) {
			continue
		}
		p := api.PromptDrafts{Client: m.drafts.owner(one.ID), Before: m.drafts.before[one.ID], Panes: panes(one)}
		say, _ := json.Marshal(p)
		if told[c] = string(say); m.drafts.told[c] != told[c] {
			c.SendLatest("drafts", api.MethodPromptDrafts, p)
		}
	}
	m.drafts.told = told
}

// endDrafts says that no window holds text any more, as the last thing before this client leaves.
func (m *Model) endDrafts() {
	m.reportDrafts(func(machines.Machine) []state.ID { return nil })
	for c := range m.drafts.told {
		c.Flush("drafts")
	}
}

// adoptDrafts takes over the text of a client before an update.
func (m *Model) adoptDrafts(machine, owner string) {
	if owner == "" || slices.Contains(m.drafts.before[machine], owner) {
		return
	}
	if m.drafts.before == nil {
		m.drafts.before = map[string][]string{}
	}
	m.drafts.before[machine] = append(m.drafts.before[machine], owner)
}
