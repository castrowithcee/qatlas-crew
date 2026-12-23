package server

import (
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

func notFound(id state.ID) error {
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
	err := c.onCell(p.PaneCell, func(emu *vt.Emulator, at vt.ViewPos) error {
		if err := emu.AnchorAt(kind, at); err != nil {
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

func (c *client) selectWord(p api.PaneCell) (any, error) {
	var out api.Selected
	err := c.onCell(p, func(emu *vt.Emulator, at vt.ViewPos) error {
		out.Active = emu.WordAt(at)
		return nil
	})
	return out, err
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
