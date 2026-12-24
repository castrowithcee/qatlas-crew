package ui

import (
	"time"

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
	indicators = m.side.settings().Indicators
	look.Use(look.Resolve(name, m.colors.profile, m.colors.terminal))
	m.dirty = true
}

// noteTerminal takes in what a message tells about the colors of the terminal.
// It reports whether the message is done with: the many answers about the
// palette concern nobody else, and drawing after each would hold up the keys.
func (m *Model) noteTerminal(msg tea.Msg) (done bool) {
	m.noteReply(msg)
	if gathered, ok := msg.(paletteMsg); ok {
		for _, answer := range gathered.from.take() {
			if i, c, ok := appearance.PaletteColor(answer); ok {
				m.notePalette(i, c)
			}
		}
		return true
	}
	if i, c, ok := appearance.PaletteColor(msg); ok {
		m.colors.report.cut = time.Time{}
		if !m.colors.report.apart {
			m.notePalette(i, c)
		}
		return true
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
	return false
}
