package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const statusMouse = "mouse"

// statusMousePart says where right-clicks in the terminal of the active tab go, and switches that. It is empty for a tab
// or a view that shows no terminal. The color of the icon says it, reversed where there are no colors.
func (m *Model) statusMousePart() statusPart {
	id := m.statusTerminal()
	if id == "" {
		return statusPart{}
	}
	style := uv.Style{}
	if m.client.Pane(id).PassRight {
		style = look.Current().Element(tui.ElementViolet)
		style.Attrs |= uv.AttrBold
		if style.Fg == nil {
			style.Attrs |= uv.AttrReverse
		}
	}
	out := statusPart{action: statusMouse, spans: []span{{" " + m.iconStyles().Icon(look.IconMouse) + " ", style}}}
	out.at.Width, out.at.Height = m.spansWidth(out.spans), 1
	return out
}

// mouseTip says where right-clicks go now, that this holds for one terminal, and which key opens the menu all the same.
func (m *Model) mouseTip() string {
	key := "ctrl"
	if slices.Equal(m.mouseSettings().Passthrough(), []string{key}) {
		key = "alt" // ctrl hands the click to the program
	}
	if !m.client.Pane(m.statusTerminal()).PassRight {
		return "Right-clicks open the menu. Click to send them to the program, in this terminal only. With " + key +
			" held they still open the menu"
	}
	return "Right-clicks go to the program, in this terminal only. With " + key +
		" held, or while the program does not use the mouse, they still open the menu. Click to switch back"
}

// statusTerminal is the terminal the active tab shows, empty while a view covers it.
func (m *Model) statusTerminal() state.ID {
	if _, tab := m.client.Tab(); tab != nil && !m.inFiles() && (m.viewWithKeys() == "" || m.dockSize() > 0) {
		return tab.Terminal()
	}
	return ""
}
