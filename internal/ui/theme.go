package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// colorState is what the theme depends on beside its setting.
type colorState struct {
	profile  tui.ColorProfile
	terminal appearance.State
	report   colorReport
}

// restyle puts the theme of the settings in use.
func (m *Model) restyle() {
	name := config.ThemeAuto
	if m.side.Theme != nil {
		name = m.side.Theme()
	}
	look.Use(look.Resolve(name, m.colors.profile, m.colors.terminal))
	m.dirty = true
}

// noteTerminal takes in what a message tells about the colors of the terminal.
func (m *Model) noteTerminal(msg tea.Msg) {
	m.noteReply(msg)
	if i, c, ok := appearance.PaletteColor(msg); ok {
		m.notePalette(i, c)
		return
	}
	changed, ask := m.colors.terminal.Update(msg)
	if ask != nil {
		m.later = append(m.later, ask)
	}
	if changed {
		m.restyle()
		m.followScheme()
		m.reportColors()
	}
}
