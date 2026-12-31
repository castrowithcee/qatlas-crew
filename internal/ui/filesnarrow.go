package ui

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui/icons"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The narrow view has no sidebar: a row above the tabs of the Files window holds the way back and a menu with the places.

const (
	allFilesTitle = "All files"
	placesLabel   = " Places ▾ "
	toSpaceLabel  = " Back to the space "
	toSpaceShort  = " Back "
)

// filesWays lays out that row.
func (m *Model) filesWays(r Rect) []barItem {
	if r.Width <= 0 || r.Height <= 0 {
		return nil
	}
	places, back := m.method.StringWidth(placesLabel), toSpaceLabel
	if places+1+m.method.StringWidth(back) > r.Width {
		back = toSpaceShort
	}
	w := min(m.method.StringWidth(back), r.Width)
	out := []barItem{{id: "filesback", text: back, x: r.Width - w, w: w, target: target{kind: onFiles,
		name: strings.TrimSpace(back), tip: "Back to the space"}, style: look.Current().Button}}
	if room := r.Width - w - 1; room > 0 && m.files.front() != nil {
		out = append(out, barItem{id: "filesplaces", text: placesLabel, w: min(places, room), target: target{kind: onFilesPlaces}, style: look.Current().Button})
	}
	return out
}

func (m *Model) drawFilesWays(c *canvas, r Rect) {
	for _, it := range m.filesWays(r) {
		c.text(r.X+it.x, r.Y, it.w, it.text, it.style)
	}
}

// openPlaces lists what the sidebar has in the wide view.
func (m *Model) openPlaces() {
	var entries []entry
	for _, row := range m.filesRows(false) {
		if row.open == nil { // a heading
			entries = append(entries, sep)
			continue
		}
		if len(entries) == 0 { // the ways back, which the row and the button have
			continue
		}
		e := entry{label: row.label, icon: row.icon, run: row.open}
		if row.machine {
			e.icon = icons.CircleDot
		}
		if row.tail.text != "" {
			e.label += " · " + row.tail.text
		}
		entries = append(entries, e)
	}
	ways := m.layout().ways
	m.openMenu(ways.X, ways.Y+ways.Height, nil, entries)
}
