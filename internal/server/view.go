package server

import (
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// maxScroll is more than any scrollback holds.
const maxScroll = 1 << 30

func init() {
	methods[api.MethodPaneScroll] = handle((*client).paneScroll)
	methods[api.MethodPaneScrollTo] = handle((*client).paneScrollTo)
	methods[api.MethodPaneSelectBegin] = handle((*client).selectBegin)
	methods[api.MethodPaneSelectExtend] = handle((*client).selectExtend)
	methods[api.MethodPaneSelectWord] = handle((*client).selectWord)
	methods[api.MethodPaneSelectClear] = handle((*client).selectClear)
	methods[api.MethodPaneSelection] = handle((*client).selection)
	methods[api.MethodPaneLink] = handle((*client).linkAt)
}

// noPane says why there is no pane with the ID. The caller holds s.mu.
func (s *Server) noPane(id state.ID) error {
	if _, _, err := s.session.FindPane(id); id == "" || errors.Is(err, state.ErrInvalid) {
		return err // the tab has no terminal
	}
	return fmt.Errorf("%w: pane %q", state.ErrNotFound, truncate(string(id), 64))
}

// onEmulator runs fn on the emulator of a pane.
func (c *client) onEmulator(id state.ID, fn func(*vt.Emulator) error) error {
	p, err := c.find(id)
	if err != nil {
		return err
	}
	return p.withEmulator(fn)
}

func (c *client) onCell(p api.PaneCell, fn func(*vt.Emulator, vt.ViewPos) error) error {
	if err := checkCell(p.Col, p.Row); err != nil {
		return err
	}
	return c.onEmulator(p.Pane, func(emu *vt.Emulator) error {
		return fn(emu, vt.ViewPos{Col: p.Col, Row: p.Row})
	})
}

func (c *client) paneScroll(p api.PaneScroll) (any, error) {
	if p.Lines < -maxScroll || p.Lines > maxScroll {
		return nil, invalid("scroll by %d", p.Lines)
	}
	return nil, c.onEmulator(p.Pane, func(emu *vt.Emulator) error {
		emu.ScrollBy(-p.Lines)
		return nil
	})
}

func (c *client) paneScrollTo(p api.PaneScrollTo) (any, error) {
	if p.Offset < 0 || p.Offset > maxScroll {
		return nil, invalid("scroll offset %d", p.Offset)
	}
	return nil, c.onEmulator(p.Pane, func(emu *vt.Emulator) error {
		emu.SetScrollOffset(p.Offset)
		return nil
	})
}

func (c *client) selectBegin(p api.PaneSelectBegin) (any, error) {
	kind := vt.SelectChars
	if p.Lines {
		kind = vt.SelectLines
	}
	var out api.Selected
	if p.Drag {
		c.endDrag(p.Pane)
	}
	err := c.onCell(p.PaneCell, func(emu *vt.Emulator, at vt.ViewPos) error {
		var err error
		if p.Drag {
			err = c.drag(p.Pane, emu, at, kind, false)
		} else {
			err = emu.AnchorAt(kind, at)
		}
		if err != nil {
			return err
		}
		_, out.Active = emu.Selection()
		return nil
	})
	return out, err
}

func (c *client) selectExtend(p api.PaneCell) (any, error) {
	var out api.Selected
	err := c.onCell(p, func(emu *vt.Emulator, at vt.ViewPos) error {
		out.Active = emu.ExtendAt(at)
		return nil
	})
	return out, err
}

func (c *client) selectWord(p api.PaneSelectWord) (any, error) {
	var out api.Selected
	if p.Drag {
		c.endDrag(p.Pane)
	}
	err := c.onCell(p.PaneCell, func(emu *vt.Emulator, at vt.ViewPos) error {
		if !p.Drag {
			out.Active = emu.WordAt(at)
			return nil
		}
		err := c.drag(p.Pane, emu, at, vt.SelectChars, true)
		_, out.Active = emu.Selection()
		return err
	})
	return out, err
}

// drag starts a selection that ends with the connection at the latest. endDrag
// comes first, outside the lock of this emulator.
func (c *client) drag(id state.ID, emu *vt.Emulator, at vt.ViewPos, kind vt.SelectionKind, words bool) error {
	c.dragging = id
	return emu.DragAt(at, kind, words, string(c.id))
}

// endDrag drops what the client still drags in another pane than keep.
func (c *client) endDrag(keep state.ID) {
	if c.dragging == "" || c.dragging == keep {
		return
	}
	id := c.dragging
	c.dragging = ""
	_ = c.onEmulator(id, func(emu *vt.Emulator) error {
		emu.EndDrag(string(c.id))
		return nil
	})
}

func (c *client) selectClear(p api.Target) (any, error) {
	return nil, c.onEmulator(p.ID, func(emu *vt.Emulator) error {
		emu.ClearSelection()
		return nil
	})
}

func (c *client) selection(p api.Target) (any, error) {
	var out api.SelectionText
	err := c.onEmulator(p.ID, func(emu *vt.Emulator) error {
		out.Text, _ = emu.SelectedText()
		return nil
	})
	return out, err
}

func (c *client) linkAt(p api.PaneCell) (any, error) {
	var out api.Link
	err := c.onCell(p, func(emu *vt.Emulator, at vt.ViewPos) error {
		url, spans := emu.Link(at)
		out.URL = url
		for _, s := range spans {
			out.Spans = append(out.Spans, api.LinkSpan{Row: s.Row, Start: s.Start, End: s.End})
		}
		return nil
	})
	return out, err
}
