package ui

import (
	"encoding/json"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// closing is a tab or pane the user wants to close.
type closing struct {
	what   string // "tab" or "pane"
	method string
	id     state.ID
	space  state.ID // the space that closes with it, "" if none does
	last   string   // says so
	area   bool     // the tab has no program, and only unsaved work is asked about
	lost   func(*Model) bool
	found  api.CloseCheck // what the server has said, empty without asking
}

// closeTabID closes a tab, asking first as the settings say.
func (m *Model) closeTabID(id state.ID) {
	sp, tab := m.tab(id)
	if tab == nil {
		return
	}
	c := closing{what: "tab", method: api.MethodTabClose, id: id, area: tab.Kind != state.KindTerminal,
		lost: func(m *Model) bool { _, t := m.tab(id); return t == nil }}
	if len(sp.Tabs) == 1 {
		c.space, c.last = sp.ID, lastDetail(sp, c.what)
	}
	m.closeAsking(c)
}

// closePaneID closes a pane, asking first as the settings say.
func (m *Model) closePaneID(id state.ID) {
	sp, tab := m.paneByID(id)
	if tab == nil {
		return
	}
	c := closing{what: "pane", method: api.MethodPaneClose, id: id,
		lost: func(m *Model) bool { _, t := m.paneByID(id); return t == nil }}
	if len(sp.Tabs) == 1 {
		c.space, c.last = sp.ID, lastDetail(sp, c.what)
	}
	m.closeAsking(c)
}

// closeAsking has the server look at what runs, then asks or closes. The last
// tab or pane of a space always asks, unless confirm_close is never.
func (m *Model) closeAsking(c closing) {
	when, method, target := m.tabSettings().ConfirmClose, c.method, api.Target{ID: c.id}
	if c.area && c.space == "" {
		m.closeArea(c, when)
		return
	}
	if when == config.ConfirmNever {
		if m.closesUnasked(c.space) && m.promptNote(c.id) == nil {
			m.client.Act(method, target)
		} else {
			m.askClosing(c, nil)
		}
		return
	}
	m.client.Ask(api.MethodCloseCheck, target, func(res json.RawMessage, err error) {
		var found api.CloseCheck
		if err == nil {
			err = json.Unmarshal(res, &found)
		}
		c.found = found
		lines := runningLines(found, err)
		switch {
		case c.lost(m):
		case c.space == "" && when == config.ConfirmRunning && len(lines) == 0 && !asksDetached(found) &&
			m.promptNote(c.id) == nil:
			m.client.Act(method, target)
		case m.free(): // a late answer never takes the place of what was opened since
			m.askClosing(c, lines)
		}
	})
}

// closeArea closes a tab without a terminal, which ends nothing: it asks only about unsaved work.
func (m *Model) closeArea(c closing, when string) {
	if work := m.unsaved(c.id); work == WorkNone || when == config.ConfirmNever && work != WorkAtRisk {
		m.client.Act(api.MethodTabClose, api.Target{ID: c.id})
		return
	}
	m.askClosing(c, nil)
}

// runningLines says what closing would end, nothing if nothing runs. A server
// that does not answer leaves it open.
func runningLines(found api.CloseCheck, err error) []string {
	var out []string
	if len(found.Programs) > 0 {
		names := make([]string, len(found.Programs))
		for i, name := range found.Programs {
			names[i] = clean(name, false)
		}
		out = append(out, "Still running: "+strings.Join(names, ", "))
	}
	if found.Unknown || err != nil {
		out = append(out, "It cannot be told whether a program still runs.")
	}
	return out
}

func (m *Model) askClosing(c closing, running []string) {
	running = append(running, detachedLines(c.found, m.now())...)
	lines := running
	if c.last != "" {
		lines = append([]string{c.last}, running...)
	}
	forgo := func() {}
	switch {
	case c.space != "":
		lines, forgo = append(lines, m.keepNote(c.space)...), m.forgoes(c.space)
	case c.area:
		lines, forgo = m.workNote(c.id), m.forgoes(c.id)
	case len(lines) == 0:
		lines = []string{"This " + c.what + " and its programs will end."}
	}
	lines = append(lines, m.promptNote(c.id)...)
	method, target := c.method, api.Target{ID: c.id}
	d := &dialog{
		title: "Close " + c.what + "?", lines: lines, buttons: []string{"Close", "Cancel"}, lost: c.lost,
		accept: func(m *Model) {
			forgo()
			m.client.Act(method, target)
		},
	}
	offerEnding(d, c.found)
	m.show(d)
}
