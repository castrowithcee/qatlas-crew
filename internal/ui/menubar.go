package ui

import (
	"cmp"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-kit/tui/icons"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	appName       = "Qatlas Crew"
	newSpaceLabel = "New space"
	fullLabel     = "Full screen"
	newerSign     = "↑" // while there is a newer version
	menuSign      = "▾"
)

// menuBarItems lays out the row over everything, with what is about all of Crew. In little width the names at the right go
// first, then those of "New space" and "Files", then that of the menu. Without the mouse nothing in it would react, so
// only the name of the program is left.
func (m *Model) menuBarItems(width int) []barItem {
	if width <= 0 {
		return nil
	}
	title := appName
	if m.side.newVersion() != "" {
		title += " " + newerSign
	}
	if !m.mouseSettings().Capture {
		return []barItem{{text: " " + title, w: width, style: look.Current().Accent}}
	}
	styles := m.iconStyles()
	menu, plus := cmp.Or(styles.Icon(look.IconMenu), "≡"), cmp.Or(styles.Icon(icons.Plus), "+")
	files := cmp.Or(styles.Icon(look.IconFiles), "▱")
	right := []look.Action{{ID: "actions", Label: "Actions", Icon: styles.Icon(look.IconActions)},
		{ID: "full", Icon: cmp.Or(styles.Icon(look.IconZoom), "⤢")}}
	least := look.LeastWidth(right)
	short := menu
	if title != appName {
		short = newerSign
	}
	var left []barItem
	taken := 0
	long := menu + " " + title + " " + menuSign
	for _, texts := range [][3]string{{long, plus + " " + newSpaceLabel, files + " " + frameTips[onFiles].name},
		{long, plus, files}, {short, plus, files}} {
		name := frameTips[onMenu].name
		if texts[0] == long {
			name = title
		}
		left = []barItem{m.barButton("menu", texts[0], target{kind: onMenu, name: name}),
			m.barButton("newspace", texts[1], target{kind: onNewSpace}), m.barButton("files", texts[2], target{kind: onFiles})}
		left[1].x = left[0].w + 1
		left[2].x = left[1].x + left[1].w + 1
		if taken = left[2].x + left[2].w + 1; taken+least <= width {
			break
		}
	}
	left[0].style, left[1].style, left[2].style = menuStyle(look.Current().Accent), menuStyle(uv.Style{}), menuStyle(uv.Style{})
	if m.inFiles() {
		left[2].style = look.Current().ButtonAccent
	}
	return clipped(append(left, menuTools(right, taken, width)...), width)
}

// menuTools are the buttons at the right end of the row, behind the first taken columns.
func menuTools(actions []look.Action, taken, width int) []barItem {
	lines, at := look.Toolbar(max(width-taken, look.LeastWidth(actions)), actions)
	x := max(width-lipgloss.Width(lines[0]), taken)
	// A click on "Actions" is taken as one on a part of the status line.
	targets := []target{{kind: onStatus, action: statusKeys}, {kind: onFull}}
	out := make([]barItem, len(actions))
	for i, a := range actions {
		out[i] = barItem{id: a.ID, target: targets[i], x: x + at[i].Rect.X, w: at[i].Rect.Width}
	}
	out[0].tools = lines[0]
	return out
}

// menuStyle is that of a button without a fill. A theme without colors reverses it like every other button.
func menuStyle(s uv.Style) uv.Style {
	if b := look.Current().Button; b.Attrs&uv.AttrReverse != 0 {
		b.Attrs |= s.Attrs
		return b
	}
	return s
}

func (m *Model) drawMenuBar(c *canvas, r Rect) {
	if r.Height == 0 {
		return
	}
	t := look.Current()
	for _, it := range m.menuBarItems(r.Width) {
		if it.tools != "" {
			drawStyled(c, Rect{r.X + it.x, r.Y, r.Width - it.x, 1}, it.tools)
			continue
		}
		c.text(r.X+it.x, r.Y, it.w, it.text, it.style)
		for x := r.X + it.x; x < r.X+it.x+it.w; x++ {
			switch cell := c.CellAt(x, r.Y); {
			case cell == nil:
			case cell.Content == newerSign:
				c.tint(x, r.Y, 1, t.Idle)
			case cell.Content == menuSign:
				c.tint(x, r.Y, 1, t.Quiet.Fg)
			}
		}
	}
	m.markIcons(c, r, look.IconNames()...)
}

func (m *Model) placeMenuBar(r Rect, add func(Surface, target)) {
	if r.Height == 0 {
		return
	}
	for _, it := range m.menuBarItems(r.Width) {
		if it.id != "" {
			add(Surface{ID: it.id, Rect: Rect{r.X + it.x, r.Y, it.w, 1}}, it.target)
		}
	}
}
