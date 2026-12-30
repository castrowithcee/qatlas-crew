package ui

import "github.com/castrowithcee/qatlas-crew/internal/ui/look"

// foldLabels name the button that collapses the second sidebar, with the arrow to the side it leaves by.
var foldLabels = map[DockSide]string{
	DockRight: "Collapse »", DockLeft: collapseLabel, DockTop: "Collapse ⌃", DockBottom: "Collapse ⌄",
}

// toggleDock collapses the second sidebar with all its views, or brings it back with the keyboard in the view in front.
func (m *Model) toggleDock() {
	d := &m.side.Dock
	switch {
	case m.narrow():
		m.hintRefused("This window shows one thing at a time")
	case len(d.Columns) == 0:
		m.hintRefused("Open Overview, Files or Git first")
	case d.Folded:
		m.openArea(d.lead())
	default: // the keyboard goes back to the active tab, and what the views hold stays
		d.Folded, m.dock = true, dockState{}
		m.side.save()
		m.relayout()
	}
}

func (m *Model) drawFold(c *canvas, r Rect) {
	if r.Height > 0 {
		c.line(r.X, r.Y, r.Width, span{m.centered(foldLabels[m.side.Dock.Side], r.Width), look.Current().Button})
	}
}
