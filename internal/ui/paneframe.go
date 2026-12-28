package ui

import (
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// button is an action on the frame of the focused pane.
type button struct {
	symbol string
	action string
}

const (
	buttonWidth = 3
	// minButtonFrame is the width from which a frame has buttons.
	minButtonFrame = 24
)

// frameButtons are those of the focused pane with a frame.
func (t tile) frameButtons() []button {
	if !t.framed || !t.focused || t.outer.Width < minButtonFrame {
		return nil
	}
	out := []button{{"×", actClosePane}}
	if t.zooms {
		out = append([]button{{"□", actZoom}}, out...)
	}
	return out
}

// buttons returns the areas of frameButtons.
func (t tile) buttons() []Surface {
	list := t.frameButtons()
	var out []Surface
	x := t.outer.X + t.outer.Width - 1 - len(list)*buttonWidth
	for i, b := range list {
		out = append(out, Surface{ID: "button:" + b.action, Rect: Rect{x + i*buttonWidth, t.outer.Y, buttonWidth, 1}})
	}
	return out
}

func drawBox(c *canvas, r Rect, style uv.Style) {
	set := func(x, y int, s string) { c.SetCell(x, y, &uv.Cell{Content: s, Width: 1, Style: style}) }
	chars := look.FrameChars(look.Styles())
	right, bottom := r.X+r.Width-1, r.Y+r.Height-1
	for x := r.X + 1; x < right; x++ {
		set(x, r.Y, chars[4])
		set(x, bottom, chars[4])
	}
	for y := r.Y + 1; y < bottom; y++ {
		set(r.X, y, chars[5])
		set(right, y, chars[5])
	}
	set(r.X, r.Y, chars[0])
	set(right, r.Y, chars[1])
	set(r.X, bottom, chars[2])
	set(right, bottom, chars[3])
}

// drawFrame draws the border of a pane with its title and buttons in the upper line.
func (m *Model) drawFrame(c *canvas, t tile) {
	r, style := t.outer, look.Current().Frame
	if r.Width <= 0 || r.Height <= 0 {
		return
	}
	if t.focused && m.prompt() == nil { // else the window of the prompt stands out
		style = look.Current().Focus
	}
	drawBox(c, r, style)
	if t.focused {
		style.Attrs = uv.AttrBold
	}
	room := r.Width - 4
	if buttons := t.buttons(); len(buttons) > 0 {
		room = buttons[0].Rect.X - r.X - 4
		c.SetCell(buttons[0].Rect.X-1, r.Y, &uv.EmptyCell)
		for i, b := range t.frameButtons() {
			c.text(buttons[i].Rect.X, r.Y, buttonWidth, " "+b.symbol+" ", look.Current().Button)
		}
	}
	if title := strings.TrimSpace(m.paneTitle(t.tab)); title != "" && room > 0 {
		c.SetCell(r.X+1, r.Y, &uv.EmptyCell)
		used := c.text(r.X+2, r.Y, room, title, style)
		c.SetCell(r.X+2+used, r.Y, &uv.EmptyCell)
	}
}

// paneSettings are the settings of the panes in effect.
func (m *Model) paneSettings() config.PaneSettings {
	if m.side.Panes == nil {
		return config.DefaultPanes()
	}
	return m.side.Panes()
}

// paneTitle names the pane of a tab: the title a script reported, else the name a person gave it, else its agent with
// the folder unless that is turned off, else the title of its program.
func (m *Model) paneTitle(tab *state.Tab) string {
	info := m.client.Pane(tab.Terminal())
	title := info.Title
	if info.Agent != "" && m.paneSettings().AgentLabels {
		title = info.Agent
		if r := info.Reported; r != nil && r.DisplayAgent != "" {
			title = r.DisplayAgent
		}
		if info.Dir != "" {
			title += " · " + m.tilde(info.Dir)
		}
	}
	if name := m.paneOf(tab).Name; name != "" {
		title = name
	}
	if r := info.Reported; r != nil && r.Title != "" {
		title = r.Title
	}
	return clean(title, false)
}
