package ui

import (
	"io"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// pixelMouse is mode 1016 of the user's terminal, which makes it report the
// mouse in pixels. It follows herdr (src/client/terminal_setup.rs).
type pixelMouse struct {
	probed, supported bool
	asked             bool // the mode last asked for
	on                bool // reports are in pixels
	x, y              int  // cell of the last report
}

// askPixelMouse asks whether the terminal can do it. Like the cell size, a
// Windows console is not asked.
func (m *Model) askPixelMouse() tea.Cmd {
	if !m.cell.query {
		return nil
	}
	return tea.Raw(ansi.ResetModeMouseExtSgrPixel + ansi.RequestModeMouseExtSgrPixel)
}

// pixelReport takes the terminal's answers about the mode. The unit of the
// reports changes with the answer to a switch, not with the switch: reports
// still on their way in the old unit arrive before it.
func (m *Model) pixelReport(msg tea.ModeReportMsg) {
	switch {
	case msg.Mode != ansi.ModeMouseExtSgrPixel:
	case !m.pixels.probed:
		// Still set after the reset means it cannot be switched.
		m.pixels.probed, m.pixels.supported = true, msg.Value == ansi.ModeReset
	case m.pixels.supported:
		m.pixels.on = msg.Value == ansi.ModeSet
	}
}

// switchPixels has the mode on only while a pane in view needs it.
func (m *Model) switchPixels() {
	want := m.pixels.supported && m.cell.size.Width > 0 && m.cell.size.Height > 0 && m.wantsPixels()
	if want == m.pixels.asked {
		return
	}
	m.pixels.asked = want
	seq := ansi.ResetModeMouseExtSgrPixel
	if want {
		seq = ansi.SetModeMouseExtSgrPixel
	}
	m.later = append(m.later, tea.Raw(seq+ansi.RequestModeMouseExtSgrPixel))
}

func (m *Model) wantsPixels() bool {
	wants := func(s *proto.Screen) bool { return s != nil && s.MousePixels }
	if m.float != nil && wants(m.floatTile().screen) {
		return true
	}
	if m.covered() {
		return false
	}
	for _, t := range m.tiles(m.layout().panes) {
		if wants(t.screen) {
			return true
		}
	}
	return false
}

// restoreMouse switches the mode off at the end, which Bubble Tea does not.
func (m *Model) restoreMouse(w io.Writer) {
	if m.pixels.supported {
		_, _ = io.WriteString(w, ansi.ResetModeMouseExtSgrPixel)
	}
}

// toCells turns a report in pixels into cells, before anything else sees it.
func (m *Model) toCells(ev *Event) {
	if m.pixels.on {
		cell := m.cell.size
		x, y := max(ev.X, 0), max(ev.Y, 0)
		ev.X, ev.Y = x/cell.Width, y/cell.Height
		ev.Offset = api.MouseOffset{X: x % cell.Width, Y: y % cell.Height, Cell: cell}
		// What is left over right of and below the last cell belongs to it.
		if ev.X >= m.width {
			ev.X, ev.Offset.X = m.width-1, cell.Width-1
		}
		if ev.Y >= m.height {
			ev.Y, ev.Offset.Y = m.height-1, cell.Height-1
		}
		ev.Repeat = ev.Kind == Motion && ev.X == m.pixels.x && ev.Y == m.pixels.y
	}
	m.pixels.x, m.pixels.y = ev.X, ev.Y
}

// mouseOffset is the pixel within the cell for a program that wants it, else
// nil. Outside the pane it is that of the nearest edge.
func mouseOffset(t tile, ev Event, x, y int) *api.MouseOffset {
	out := ev.Offset
	if !t.screen.MousePixels || out.Cell.Width == 0 {
		return nil
	}
	edge := func(at *int, pos, cells, size int) {
		if pos < 0 {
			*at = 0
		} else if pos >= cells {
			*at = size - 1
		}
	}
	edge(&out.X, x, int(t.screen.Cols), out.Cell.Width)
	edge(&out.Y, y, int(t.screen.Rows), out.Cell.Height)
	return &out
}
