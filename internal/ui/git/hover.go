package git

import "github.com/castrowithcee/qatlas-crew/internal/ui"

// HoverAt implements ui.Hoverer.
func (a *Area) HoverAt(x, y int) (ui.Rect, bool) {
	if r, ok := ui.HoverTarget(a.targets, a.bars, x, y); ok {
		return r, true
	}
	v := a.current()
	if v == nil || a.at.job != nil {
		return ui.Rect{}, false
	}
	if c, ok := v.(*changes); ok && c.writing != nil {
		return ui.Rect{}, false
	}
	return v.hoverAt(x, y)
}

// entry is the lines of the entry at line y of the area, width cells wide.
func (s *scroll) entry(y, width int) (ui.Rect, bool) {
	i, ok := s.at(y)
	if !ok {
		return ui.Rect{}, false
	}
	if s.bar().Shown() {
		width-- // the bar is a target of its own
	}
	return ui.Rect{X: 0, Y: s.y + (i-s.top)*s.height, Width: width, Height: s.height}, true
}

// diffBarAt is the scroll bar of the diff at x, y.
func (p *pane) diffBarAt(x, y int) (ui.Rect, bool) {
	if !p.onDiff(x, y) || !p.diff.OnBar(x-p.diffX) {
		return ui.Rect{}, false
	}
	return ui.Rect{X: x, Y: p.diffTop, Width: 1, Height: p.diffRows}, true
}

func (c *changes) hoverAt(x, y int) (ui.Rect, bool) {
	if _, ok := c.entryAt(x, y); ok {
		width := c.layout.listWidth
		if len(c.rows) > c.layout.listRows {
			width--
		}
		return ui.Rect{X: 0, Y: y, Width: width, Height: 1}, x < width
	}
	if r, ok := c.diffBarAt(x, y); ok {
		return r, true
	}
	if !c.onDiff(x, y) || !c.canPick() {
		return ui.Rect{}, false
	}
	from, width, ok := c.diff.PickAt(x-c.diffX, y-c.diffTop)
	return ui.Rect{X: c.diffX + from, Y: y, Width: width, Height: 1}, ok
}

func (b *branches) hoverAt(_, y int) (ui.Rect, bool) { return b.list.entry(y, b.a.drawn) }

func (s *stashes) hoverAt(_, y int) (ui.Rect, bool) { return s.list.entry(y, s.a.drawn) }

func (h *history) hoverAt(x, y int) (ui.Rect, bool) {
	if h.commit != nil {
		return h.commit.hoverAt(x, y)
	}
	return h.log.list.entry(y, h.a.drawn)
}

func (c *commit) hoverAt(x, y int) (ui.Rect, bool) {
	if _, ok := c.fileAt(x, y); ok {
		return c.list.entry(y, c.width)
	}
	return c.diffBarAt(x, y)
}
