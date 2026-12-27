package server

import (
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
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
	if d := p.direct; d != nil {
		if d.CellWidth == 0 {
			w, h := p.want.Cell()
			return d.WithCell(int(w), int(h))
		}
		return *d
	}
	size := p.want
	if !p.alt && !p.noBar.Load() && size.Cols > vt.MinCols {
		size.Cols--
	}
	return size
}

// setDirect gives the pane the size of a terminal that shows it alone, zero
// cols hand the size back to the other clients.
func (p *pane) setDirect(cols, rows int, cell state.Cell) {
	var direct *pty.Size
	if cols > 0 {
		size := pty.Size{Cols: uint16(max(cols, vt.MinCols)), Rows: uint16(max(rows, vt.MinRows))}
		if cell.Width > 0 && cell.Height > 0 {
			size = size.WithCell(cell.Width, cell.Height)
		}
		direct = &size
	}
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	p.direct = direct
	poke(p.resized)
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

func init() { methods[api.MethodPaneInset] = handle((*client).paneInset) }

// maxInset is wider than any terminal.
const maxInset = 1 << 16

func (c *client) paneInset(p api.PaneInset) (any, error) {
	if min(p.Cols, p.Rows) < 0 || max(p.Cols, p.Rows) > maxInset {
		return nil, invalid("inset of %d columns and %d rows", p.Cols, p.Rows)
	}
	if _, err := c.find(p.Pane); err != nil {
		return nil, err
	}
	return nil, c.s.update(launch{}, func() error {
		if !c.attached {
			return errNotAttached
		}
		if c.insets == nil {
			c.insets = map[state.ID]paneInset{}
		}
		c.insets[p.Pane] = paneInset{PaneInset: p}
		c.s.sync(launch{}) // no event says so
		return nil
	})
}

// paneInset is what a client keeps free, and the tab where it has the pane.
type paneInset struct {
	api.PaneInset
	tab state.ID
}

// inset is how many columns and rows of a pane are kept free in the tab that decides
// its size. What a client covers in another one does not count. The caller holds s.mu.
func (s *Server) inset(id, tab state.ID) (cols, rows int) {
	for c := range s.clients {
		in, ok := c.insets[id]
		if !ok || !c.inFront() {
			continue
		}
		// Out of sight it stays where the client had the pane last.
		if sp, t, err := s.session.TabFor(c.id, id); err == nil && (in.tab == "" || c.at(sp.ID)) {
			in.tab = t.ID
			c.insets[id] = in
		}
		if in.tab == tab {
			cols, rows = max(cols, in.Cols), max(rows, in.Rows)
		}
	}
	return cols, rows
}

// at reports whether c looks at the space. The caller holds s.mu.
func (c *client) at(space state.ID) bool {
	v, err := c.s.session.View(c.id)
	return err == nil && v.Space == space
}
