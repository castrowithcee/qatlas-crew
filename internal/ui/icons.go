package ui

import (
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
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
	_ = m.icons.Choose(m.iconChoice()) // only known choices
}

func (m *Model) iconChoice() tui.IconChoice {
	name := config.IconsAuto
	if m.side.Icons != nil {
		name = m.side.Icons()
	}
	return iconChoices[name]
}

func (m *Model) iconStyles() tui.Styles { return look.Current().Kit.WithIcons(m.icons) }

// glyphStyles are iconStyles for a place where no picture shows.
func (m *Model) glyphStyles() tui.Styles {
	choice := m.iconChoice()
	choice.NoPictures = true
	_ = m.icons.Choose(choice)
	defer m.chooseIcons()
	return m.iconStyles()
}

// noteIcons takes what the terminal tells about drawing pictures.
func (m *Model) noteIcons(msg tea.Msg) {
	if cmd := m.pictures.note(msg); cmd != nil {
		m.later = append(m.later, cmd)
	}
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
	icons := map[tui.IconName]uv.Style{}
	for _, name := range names {
		icons[name] = uv.Style{}
	}
	m.styleIcons(c, r, icons)
}

// styleIcons is markIcons for icons with a style of their own, which a fill of their row goes before.
func (m *Model) styleIcons(c *canvas, r Rect, icons map[tui.IconName]uv.Style) {
	styles, known := m.iconStyles(), map[string]uv.Style{}
	for name, style := range icons {
		if s := styles.Icon(name); s != "" {
			known[s] = style
		}
	}
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			cell := c.CellAt(x, y)
			if cell == nil {
				continue
			}
			name, tinted := untinted(cell.Content)
			style, ok := known[name]
			if !ok {
				continue
			}
			c.icons = append(c.icons, iconCell{x, y, cell.Content})
			if cell.Style.Bg == nil && cell.Style.Attrs&uv.AttrReverse == 0 && !tinted && !style.IsZero() {
				styled := *cell
				styled.Style = style
				c.SetCell(x, y, &styled)
			}
		}
	}
}

// untinted is the placeholder of an icon without the mark of the kit for one that keeps the color of its cell, such as
// a file icon in the color of its type, and whether it had that mark.
func untinted(placeholder string) (string, bool) {
	// The bit of the kit among the private runes of its placeholders, which it does not export.
	const mark = 0x1000
	r, n := utf8.DecodeRuneInString(placeholder)
	if n != len(placeholder) || r < 0x3C000 || r&mark == 0 {
		return placeholder, false
	}
	return string(r &^ mark), true
}

// placeIcons makes every noted icon that nothing lies over its glyph, or leaves its cells free for its picture, which
// is returned. It is the last step of a frame, so that the picture takes the color the cell ended up in.
func (m *Model) placeIcons(c *canvas) []tea.Image {
	var out []tea.Image
	styles, glyphs := m.iconStyles(), m.glyphStyles()
	// Bubble Tea leaves out a Sixel picture on the last row of the screen, as it would scroll the screen.
	noPictureRow := -1
	if m.images.protocol == tea.ImageProtocolSixel {
		noPictureRow = c.Height() - 1
	}
	for _, at := range c.icons {
		cell := c.CellAt(at.x, at.y)
		if cell == nil || cell.Content != at.content {
			continue
		}
		drawn, use := *cell, styles
		if at.y == noPictureRow {
			use = glyphs
		}
		text, images := m.icons.Place(use, drawn.Style.String()+drawn.Content+ansi.ResetStyle, drawn.Width, 1)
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
