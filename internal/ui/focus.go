package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// focusGained follows the terminal getting the focus. It may have lost what it showed, so all is drawn again
// unless redraw_on_focus_gained is off.
func (m *Model) focusGained() {
	m.alerts.unfocused = false
	if m.side.redrawOnFocus() {
		m.later = append(m.later, tea.ClearScreen)
	}
	m.client.Send(api.MethodClientFocus, api.ClientFocus{Focused: true})
}

// focusLost follows the terminal losing the focus, after which no release or motion may arrive.
func (m *Model) focusLost() {
	m.dropTip()
	m.alerts.unfocused = true
	m.leaveTerminal()
	m.endHover()
	m.pointer, m.dirty = pointer{}, m.dirty || m.hot != hot{}
	m.cancelDrag()
	m.client.Send(api.MethodClientFocus, api.ClientFocus{Focused: false})
}
