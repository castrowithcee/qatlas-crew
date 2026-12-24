package ui

import (
	"strconv"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// barred is what lies over everything and has scroll bars, in cells of the
// screen.
type barred interface{ bars(m *Model) []Bar }

// overBars are the bars of the open window.
func (m *Model) overBars() []Bar {
	var over any = m.pop
	switch {
	case m.pop != nil:
	case m.prompt == nil && m.float == nil && m.picker != nil:
		over = m.picker
	}
	if b, ok := over.(barred); ok {
		return b.bars(m)
	}
	return nil
}

// placeBars gives the bars a surface of their own, which stays while the rows
// beside them change, so that a drag goes on.
func (m *Model) placeBars(add func(Surface, target)) {
	for i, b := range m.overBars() {
		if b.Shown() {
			add(Surface{ID: "scroll:" + strconv.Itoa(i), Rect: Rect{b.X, b.Y, 1, b.Height}}, target{kind: onPopup})
		}
	}
}

func (m *Model) drawScrollbars(c *canvas) {
	styles := look.Styles()
	for _, b := range m.overBars() {
		if !b.Shown() {
			continue
		}
		for y := range b.Height {
			drawStyled(c, Rect{b.X, b.Y + y, 1, 1}, b.Cell(styles, y))
		}
	}
}

// within keeps a selection among the rows that show from top on.
func kept(at, top, rows int) int { return max(min(at, top+rows-1), top) }

func (d *dialog) bars(m *Model) []Bar {
	l := d.layout(m)
	if l.text.Width <= 0 || l.text.X+l.text.Width >= l.box.X+l.box.Width {
		return nil
	}
	bar := look.Scrollbar{Total: len(l.lines), Height: l.text.Height, Top: d.first}
	return []Bar{{X: l.text.X + l.text.Width, Y: l.text.Y, Scrollbar: bar, Move: func(top int) {
		d.first = top
		m.relayout()
	}}}
}

// rowBar is the bar in the last column of rows, of total entries from first on.
func rowBar(rows Rect, total, first int, move func(top int)) []Bar {
	if rows.Width < 2 {
		return nil
	}
	bar := look.Scrollbar{Total: total, Height: rows.Height, Top: first}
	return []Bar{{X: rows.X + rows.Width - 1, Y: rows.Y, Scrollbar: bar, Move: move}}
}

// beside is the room for rows beside the bar of total entries, if they have one.
func beside(rows Rect, total int) Rect {
	if rows.Width >= 2 && (look.Scrollbar{Total: total, Height: rows.Height}).Shown() {
		rows.Width--
	}
	return rows
}

func (l *treeList) bars(m *Model) []Bar {
	_, rows, _ := l.layout(m)
	return rowBar(rows, len(l.trees), l.first, func(top int) {
		l.first, l.pick = top, kept(l.pick, top, rows.Height)
		m.relayout()
	})
}

func (f *createForm) bars(m *Model) []Bar {
	if !f.existing || f.busy {
		return nil
	}
	rows := f.layout(m).list
	return rowBar(rows, len(f.branches), f.first, func(top int) {
		f.first = top
		f.choose(m, kept(f.pick, top, rows.Height))
	})
}

func (p *picker) bars(m *Model) []Bar {
	rows := pickerRows(m.pickerRect())
	return rowBar(rows, len(p.rows()), p.first, func(top int) {
		p.first, p.at = top, kept(p.at, top, rows.Height)
		m.relayout()
	})
}

func (s *switcher) bars(m *Model) []Bar {
	items, l := s.list(m)
	return rowBar(l.body, len(items), l.first, func(top int) {
		s.first = top
		m.relayout()
	})
}

// The bar of a menu stands on its frame.
func (c *contextMenu) bars(m *Model) []Bar {
	box := c.menu.Box(m.width, m.height)
	if box.Width < 3 || box.Height < 3 {
		return nil
	}
	rows := box.Height - 2
	bar := look.Scrollbar{Total: len(c.menu.Labels), Height: rows, Top: c.menu.First()}
	return []Bar{{X: box.X + box.Width - 1, Y: box.Y + 1, Scrollbar: bar, Move: func(top int) {
		c.menu.Scroll(top, rows)
		m.relayout()
	}}}
}
