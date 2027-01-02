package ui

import (
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The list of the sections of the settings: at the left, in the narrow view below the field that opens it.

func (p *settingsPage) layoutWide(in Rect, l *settingsLayout) {
	nav := min(settingsNav, in.Width)
	p.placeSections(Rect{in.X, in.Y, nav, in.Height}, l)
	l.divider = Rect{in.X + nav, in.Y, min(1, in.Width-nav), in.Height + l.note.Height} // down to the frame
	// The scrollbar is beside the content.
	l.body = Rect{in.X + nav + 2, in.Y, max(in.Width-nav-1, 0), in.Height}
}

func (p *settingsPage) layoutNarrow(in Rect, l *settingsLayout) {
	l.selector = Rect{in.X, in.Y, in.Width, min(1, in.Height)}
	y := 1
	p.nav = Rect{}
	if p.picking {
		p.placeSections(Rect{in.X, in.Y + y, in.Width, min(len(settingsSections), max(in.Height-1, 0))}, l)
		y += p.nav.Height
	}
	l.divider = Rect{in.X, in.Y + y, in.Width, min(1, max(in.Height-y, 0))}
	l.body = Rect{in.X, in.Y + y + 1, in.Width + 1, max(in.Height-y-1, 0)}
}

// placeSections puts the sections that fit into room, the others have no place.
func (p *settingsPage) placeSections(room Rect, l *settingsLayout) {
	n := len(settingsSections)
	rows := max(min(n, room.Height), 0)
	p.nav = Rect{room.X, room.Y, room.Width, rows}
	if p.navReveal && rows > 0 {
		p.navFirst, p.navReveal = max(min(p.navFirst, p.section), p.section-rows+1), false
	}
	p.navFirst = max(min(p.navFirst, n-rows), 0)
	l.sections = make([]Rect, n)
	for i := p.navFirst; i < p.navFirst+rows; i++ {
		l.sections[i] = Rect{room.X, room.Y + i - p.navFirst, room.Width, 1}
	}
}

func (p *settingsPage) scrollNav(m *Model, first int) {
	p.navFirst = max(first, 0) // layout holds it back at the end
	m.relayout()
}

// wheel scrolls the sections under the pointer, else the settings.
func (p *settingsPage) wheel(m *Model, t target, steps int) {
	if t.action == "section" {
		p.scrollNav(m, p.navFirst+steps*wheelRows)
		return
	}
	p.scroll(m, steps*wheelRows)
}

func (p *settingsPage) navBar(m *Model) []Bar {
	if p.nav.Height == 0 {
		return nil
	}
	return rowBar(p.nav, len(settingsSections), p.navFirst, func(top int) { p.scrollNav(m, top) })
}

func (p *settingsPage) drawSelector(m *Model, c *canvas, l settingsLayout) {
	arrow := " ▾"
	if p.picking {
		arrow = " ▴"
	}
	if l.selector.Height > 0 {
		c.line(l.selector.X, l.selector.Y, l.selector.Width,
			span{m.pad(" "+settingsSections[p.section].name+arrow, l.selector.Width), look.Current().Button})
	}
	c.rule(l.divider, look.Current().Quiet)
}
