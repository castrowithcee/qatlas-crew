// The heading shows a machine as herdr does
// (src/client/shell/endpoint_sidebar.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"strconv"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// hostMark is how a connection stands: a sign, and a word where the sign alone
// does not say it. This machine has none while it is connected.
func hostMark(one machines.Machine) (sign span, word string) {
	warn := uv.Style{Fg: look.Current().Working, Attrs: uv.AttrBold}
	quiet := look.Current().Quiet
	switch one.State {
	case machines.Connected:
		if one.ID == machines.Own {
			return span{}, ""
		}
		return span{"●", uv.Style{Fg: look.Current().Idle}}, ""
	case machines.LoginNeeded:
		return span{"!", warn}, "sign in"
	case machines.Outdated:
		return span{"!", warn}, "outdated"
	case machines.Connecting:
		return span{"○", quiet}, "connecting"
	}
	return span{"○", quiet}, "offline"
}

// hostWords is the sign and word of hostMark in one, empty for neither.
func hostWords(one machines.Machine) (string, uv.Style) {
	sign, word := hostMark(one)
	if word != "" {
		return sign.text + " " + word, sign.style
	}
	return sign.text, sign.style
}

// drawHost draws a heading: an arrow, the name, and how a machine stands at the
// right. A collapsed one also shows the most urgent status and the number of its
// spaces.
func (m *Model) drawHost(c *canvas, r Rect, e sideEntry) {
	name, mark, style := "Pinned", "", uv.Style{}
	signIn := false
	if !e.pin {
		name = machineName(e.view.Machine)
		mark, style = hostWords(e.view.Machine)
		signIn = e.view.State == machines.LoginNeeded
	}
	room := r.Width - 4
	if mark != "" {
		width := m.method.StringWidth(mark)
		c.line(r.X+r.Width-1-width, r.Y, width, span{mark, style})
		room -= width + 1
	}
	spans := []span{{"▾ ", look.Current().Focus}}
	var count string
	if m.folded(e.foldKey()) {
		spans[0].text = "▸ "
		if e.status != "" {
			spans, room = append(spans, dot(e.status), span{text: " "}), room-2
		}
		count = " " + strconv.Itoa(e.count)
		room -= len(count)
	} else if signIn {
		spans[0].text = "  " // a click signs in
	}
	name = m.method.Truncate(name, max(room, 0), "…")
	c.line(r.X+1, r.Y, r.Width-1, append(spans, span{name, look.Current().Head}, span{count, look.Current().Quiet})...)
}

// drawHostRow draws a heading, in the hidden sidebar as its sign and first
// letter, with an arrow between them while it is collapsed.
func (m *Model) drawHostRow(c *canvas, r Rect, e sideEntry, strip bool) {
	if strip {
		sign, name := span{pinSign, look.Current().Quiet}, "P"
		if !e.pin {
			sign, _ = hostMark(e.view.Machine)
			name = m.method.Truncate(machineName(e.view.Machine), 1, "")
		}
		if sign.text == "" {
			sign.text = " "
		}
		spans := []span{sign, {text: " "}, {name, look.Current().Head}}
		if m.folded(e.foldKey()) {
			spans[1] = span{"▸", look.Current().Focus}
			if e.status != "" {
				spans = append(spans, dot(e.status))
			}
		}
		c.line(r.X, r.Y, r.Width, spans...)
	} else {
		m.drawHost(c, r, e)
	}
	if m.marks(e, m.markedEntry()) {
		c.shade(r)
	}
}

// openHost is a click on the heading of a machine: it collapses or expands it,
// or leads to the login the machine needs.
func (m *Model) openHost(id string) {
	if v, ok := m.viewOf(id); ok && v.State == machines.LoginNeeded {
		m.signIn(id, nil, false)
		return
	}
	m.fold(hostFoldKey(id))
}

// hostMenu opens the menu of a machine.
func (m *Model) hostMenu(id string, x, y int) {
	v, ok := m.viewOf(id)
	if !ok {
		return
	}
	var entries []entry
	if v.State == machines.Connected {
		entries = append(entries, entry{label: "New space here", run: func(m *Model) {
			if now, ok := m.viewOf(id); ok && now.State == machines.Connected {
				m.onMachine(id, destination{}, (*Model).newSpace)
			}
		}})
	}
	if id != machines.Own || v.State != machines.Connected {
		entries = append(entries, m.wayBack(v))
	}
	if id != machines.Own {
		entries = append(entries, sep, entry{label: "Rename", run: func(m *Model) { m.renameMachine(id, nil) }})
	}
	fold := "Collapse"
	if m.folded(hostFoldKey(id)) {
		fold = "Expand"
	}
	entries = append(entries, entry{label: fold, run: func(m *Model) { m.fold(hostFoldKey(id)) }},
		entry{label: "Machines", run: (*Model).openMachines})
	if id != machines.Own {
		entries = append(entries, sep, entry{label: "Remove", run: func(m *Model) { m.askRemoveMachine(id, nil) }})
	}
	m.openMenu(x, y, func(m *Model) bool { _, ok := m.viewOf(id); return !ok }, entries)
}

// wayBack is what connects a machine again, by what is in the way.
func (m *Model) wayBack(v *machineView) entry {
	id := v.ID
	switch {
	case id == machines.Own: // there is nothing to set up
	case v.State == machines.LoginNeeded:
		return entry{label: "Sign in", run: func(m *Model) { m.signIn(id, nil, false) }}
	case v.State == machines.Outdated:
		return entry{label: setUpLabel, run: func(m *Model) { m.repairMachine(id, nil) }, as: "Install"}
	}
	return entry{label: "Reconnect", run: func(m *Model) { m.tryAgain(id) }}
}
