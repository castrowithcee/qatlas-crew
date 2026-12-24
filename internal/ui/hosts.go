// The heading shows a machine as herdr does
// (src/client/shell/endpoint_sidebar.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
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

// drawHost draws the heading of a machine: its name, and how it stands at the
// right.
func (m *Model) drawHost(c *canvas, r Rect, v *machineView) {
	mark, style := hostWords(v.Machine)
	room := r.Width - 2
	if mark != "" {
		width := m.method.StringWidth(mark)
		c.line(r.X+r.Width-1-width, r.Y, width, span{mark, style})
		room -= width + 1
	}
	c.line(r.X+1, r.Y, room, span{m.method.Truncate(machineName(v.Machine), max(room, 0), "…"), look.Current().Head})
}

// drawHostRow draws a heading, in the hidden sidebar as its sign and first
// letter.
func (m *Model) drawHostRow(c *canvas, r Rect, v *machineView, strip bool) {
	if !strip {
		m.drawHost(c, r, v)
		return
	}
	sign, _ := hostMark(v.Machine)
	if sign.text == "" {
		sign.text = " "
	}
	first := m.method.Truncate(machineName(v.Machine), 1, "")
	c.line(r.X, r.Y, r.Width, sign, span{" " + first, look.Current().Head})
}

// hostMenu opens the menu of a machine.
func (m *Model) hostMenu(id string, x, y int) {
	v, ok := m.viewOf(id)
	if !ok {
		return
	}
	var entries []entry
	if v.State == machines.Connected {
		entries = append(entries, entry{"New space here", func(m *Model) {
			if now, ok := m.viewOf(id); ok && now.State == machines.Connected {
				m.onMachine(id, destination{}, (*Model).newSpace)
			}
		}})
	}
	if id != machines.Own || v.State != machines.Connected {
		entries = append(entries, entry{"Reconnect", func(m *Model) { m.reconnectMachine(id) }})
	}
	entries = append(entries, entry{"Machines", (*Model).openSettings})
	m.openMenu(x, y, func(m *Model) bool { _, ok := m.viewOf(id); return !ok }, entries)
}
