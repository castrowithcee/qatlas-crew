package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// iconCell is where an icon of qcrew was drawn. Only these are resolved, so that nothing a program writes is taken for
// an icon.
type iconCell struct {
	x, y    int
	content string
}

// iconChoices are the values of the setting icons.
var iconChoices = map[string]tui.IconChoice{
	config.IconsNerdFont: {Form: tui.IconNerdFont},
	config.IconsSymbols:  {NoPictures: true},
}

// chooseIcons puts the setting in use.
func (m *Model) chooseIcons() {
	name := config.IconsAuto
	if m.side.Icons != nil {
		name = m.side.Icons()
	}
	_ = m.icons.Choose(iconChoices[name]) // only known choices
}

func (m *Model) iconStyles() tui.Styles { return look.Current().Kit.WithIcons(m.icons) }

// noteIcons takes what the terminal tells about drawing pictures.
func (m *Model) noteIcons(msg tea.Msg) {
	if cmd := m.icons.Update(msg); cmd != nil {
		m.later = append(m.later, cmd)
	}
	switch msg.(type) {
	case tea.ImageSupportMsg, tea.ForegroundColorMsg, tea.BackgroundColorMsg:
		m.dirty = true
	}
}

// markIcons notes the icons among the cells of r, which were just drawn.
func (m *Model) markIcons(c *canvas, r Rect, names ...tui.IconName) {
	styles, known := m.iconStyles(), map[string]bool{}
	for _, name := range names {
		if s := styles.Icon(name); s != "" {
			known[s] = true
		}
	}
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			if cell := c.CellAt(x, y); cell != nil && known[cell.Content] {
				c.icons = append(c.icons, iconCell{x, y, cell.Content})
			}
		}
	}
}

// placeIcons makes every noted icon that nothing lies over its glyph, or leaves its cells free for its picture, which
// is returned. It is the last step of a frame, so that the picture takes the color the cell ended up in.
func (m *Model) placeIcons(c *canvas) []tea.Image {
	var out []tea.Image
	styles := m.iconStyles()
	for _, at := range c.icons {
		cell := c.CellAt(at.x, at.y)
		if cell == nil || cell.Content != at.content {
			continue
		}
		drawn := *cell
		text, images := m.icons.Place(styles, drawn.Style.String()+drawn.Content+ansi.ResetStyle, drawn.Width, 1)
		for _, im := range images {
			im.X, im.Y = at.x, at.y
			out = append(out, im)
		}
		glyph := strings.TrimSpace(ansi.Strip(text))
		if glyph == "" {
			glyph = " "
		}
		blank := drawn
		blank.Content, blank.Width = " ", 1
		drawn.Content, drawn.Width = glyph, 1
		c.Buffer.SetCell(at.x, at.y, &drawn)
		for x := at.x + 1; x < at.x+cell.Width; x++ {
			c.Buffer.SetCell(x, at.y, &blank)
		}
	}
	return out
}
