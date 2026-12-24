package server

import (
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// setSize asks for a size. The pane applies the latest one on its own.
func (p *pane) setSize(cols, rows int, cell state.Cell) {
	want := pty.Size{Cols: uint16(max(cols, vt.MinCols)), Rows: uint16(max(rows, vt.MinRows))}
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	p.ask(want.WithCell(cell.Width, cell.Height))
	poke(p.resized) // the gutter may have changed with the same room
}

// setCell asks for another cell size with the same grid.
func (p *pane) setCell(cell state.Cell) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	p.ask(p.want.WithCell(cell.Width, cell.Height))
}

// ask is called with p.infoMu held.
func (p *pane) ask(want pty.Size) {
	if p.want != want {
		p.want = want
		poke(p.resized)
	}
}

// wanted is the size the program should have. As in herdr, the last column is
// left to the scrollbar, except on the alternate screen, which has none, and
// with pane_scrollbars off.
func (p *pane) wanted() pty.Size {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	size := p.want
	if !p.alt && !p.noBar.Load() && size.Cols > vt.MinCols {
		size.Cols--
	}
	return size
}

// fit gives the emulator a size and returns its replies. The caller holds p.mu.
func (p *pane) fit(size pty.Size) ([]byte, error) {
	p.fitted = size
	p.printed++
	w, h := size.Cell()
	return p.emu.Resize(size.Cols, size.Rows, uint32(w), uint32(h))
}

func (p *pane) resize(term pty.Terminal, size pty.Size) {
	var replies []byte
	p.mu.Lock()
	if p.emu != nil {
		var err error
		if replies, err = p.fit(size); err != nil {
			p.s.log.Warn("resizing the emulator failed", "pane", p.id, "err", err)
		}
		p.dirty = true
	}
	p.mu.Unlock()
	p.outputs.Add(1)
	if term != nil {
		_, _ = term.Write(replies)
		if err := term.Resize(size); err != nil && !errors.Is(err, pty.ErrClosed) {
			p.s.log.Warn("resizing the terminal failed", "pane", p.id, "err", cause(err))
		}
	}
	p.show()
}
