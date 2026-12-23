package ui

import (
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// cellSize is what is known of the cell size of the user's terminal. The server
// hands it to the programs.
type cellSize struct {
	size     state.Cell
	reported bool              // the terminal named its cell size itself
	query    bool              // the terminal can be asked
	window   func() (w, h int) // the pixels the system knows of the window, may be nil
}

// readCell learns the cell size after a change of the window, which may be one
// of the font. What the system knows comes with the new grid, so both reach the
// server together. Else the terminal is asked, and answers later.
func (m *Model) readCell(cols, rows int) {
	if m.cell.window != nil {
		if w, h := m.cell.window(); cols > 0 && rows > 0 && w >= cols && h >= rows {
			m.cell.size = state.Cell{Width: w / cols, Height: h / rows}
			return
		}
	}
	if m.cell.query {
		m.later = append(m.later, tea.Raw(ansi.WindowOp(16)+ansi.WindowOp(14)))
	}
}

// cellMessage takes an answer of the terminal and reports whether msg was one.
func (m *Model) cellMessage(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case uv.CellSizeEvent:
		m.cellReported(msg.Width, msg.Height)
	case uv.PixelSizeEvent:
		m.pixelsReported(msg.Width, msg.Height)
	default:
		return false
	}
	return true
}

func (m *Model) cellReported(w, h int) {
	if w > 0 && h > 0 {
		m.cell.size, m.cell.reported = state.Cell{Width: w, Height: h}, true
		m.relayout()
	}
}

// pixelsReported serves a terminal that only names the pixels of its window.
func (m *Model) pixelsReported(w, h int) {
	if !m.cell.reported && m.width > 0 && m.height > 0 && w >= m.width && h >= m.height {
		m.cell.size = state.Cell{Width: w / m.width, Height: h / m.height}
		m.relayout()
	}
}
