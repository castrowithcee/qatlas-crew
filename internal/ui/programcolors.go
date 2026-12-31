package ui

import (
	"image/color"
	"maps"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// programColors are what programs in panes are shown in instead of the colors of
// the terminal, already reduced to its profile.
type programColors struct {
	fg, bg color.Color
	ansi   [16]color.Color
}

// themedPrograms returns the colors of t for programs, nil where they keep those
// of the terminal.
func (m *Model) themedPrograms(t look.Theme) *programColors {
	if t.ANSI == nil || m.side.TerminalColors != nil && m.side.TerminalColors() == config.ColorsTerminal {
		return nil
	}
	p := &programColors{fg: reduce(m.colors.profile, t.Ground.Fg), bg: reduce(m.colors.profile, t.Ground.Bg)}
	for i, c := range t.ANSI {
		p.ansi[i] = reduce(m.colors.profile, c)
	}
	return p
}

// tell puts what programs are shown in into the report to the server, so that
// their questions about colors are answered with it.
func (p *programColors) tell(to *api.ClientTheme) {
	to.Foreground, to.Background = hexColor(p.fg), hexColor(p.bg)
	to.Palette = maps.Clone(to.Palette)
	if to.Palette == nil {
		to.Palette = map[uint8]string{}
	}
	for i, c := range p.ansi {
		to.Palette[uint8(i)] = hexColor(c)
	}
	to.Scheme = api.SchemeLight
	if (tea.BackgroundColorMsg{Color: p.bg}).IsDark() {
		to.Scheme = api.SchemeDark
	}
}

// usePrograms sets the colors the cells of programs are drawn in.
func (c *canvas) usePrograms(p *programColors) {
	if p == nil {
		return
	}
	c.fg = paint{to: p.fg, unset: p.fg, ansi: &p.ansi}
	c.bg = paint{to: p.bg, unset: p.bg, ansi: &p.ansi}
}
