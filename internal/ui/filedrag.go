package ui

import (
	"path"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Entries of a folder are dragged onto a folder that shows, in the same area or another one. What lies next to the
// pointer says what letting go does, and that is all it does.

const (
	// dragName is the most columns that a name takes next to the pointer.
	dragName = 24
	noTarget = "Let go to cancel"
)

// DragHost is the part of Host for entries that are dragged with the mouse.
type DragHost interface {
	// DragFiles takes entries of one root along from the DragStart g until the button is let go, which the area gets
	// nothing more of. stays says why they cannot be moved, "" if they can. The narrow view has no dragging.
	DragFiles(at []api.FilesAt, stays string, g Gesture)
}

// FilesDropper is an area that takes dragged entries.
type FilesDropper interface {
	// FilesDropAt is the folder that takes what is let go at x, y of the area as it was drawn last.
	FilesDropAt(x, y int) FilesDrop
}

// FilesDrop is a folder of the machine of an area with the part of the area that shows it.
type FilesDrop struct {
	In      api.FilesAt
	At      Rect
	Refused string // why it takes nothing, "" if it does
}

// filesDrag are entries that the pointer takes along.
type filesDrag struct {
	files        *copiedFiles
	stays        string
	fromX, fromY int
	x, y         int
	left         bool // it was clearly taken away, not just nudged by a click
}

// filesPut is what letting go of the entries does now.
type filesPut struct {
	machine string
	in      api.FilesAt
	at      Rect   // of the folder on the screen
	says    string // what happens, or why nothing does
	does    bool
}

func (h areaHost) DragFiles(at []api.FilesAt, stays string, g Gesture) {
	if h.gone() || len(at) == 0 || h.m.narrow() {
		return
	}
	h.m.filesDrag = &filesDrag{files: filesOf(h.view().ID, at), stays: stays, fromX: g.StartX, fromY: g.StartY}
	h.m.draggedFiles(g)
}

// draggedFiles takes the gestures of the button while it holds entries, wherever they were taken from by now, and
// reports whether it did.
func (m *Model) draggedFiles(g Gesture) bool {
	d := m.filesDrag
	if d == nil || !slices.Contains([]GestureKind{DragStart, DragMove, DragEnd, DragCancel}, g.Kind) {
		return false
	}
	d.x, d.y, m.dirty = g.X, g.Y, true
	d.left = d.left || abs(d.x-d.fromX) > 1 || abs(d.y-d.fromY) > 1
	if g.Kind == DragEnd || g.Kind == DragCancel {
		m.filesDrag = nil
	}
	if put := m.filesPut(d); g.Kind == DragEnd && put.does {
		m.carryFiles(d.files, put.machine, put.in, true)
	}
	return true
}

func (m *Model) filesPut(d *filesDrag) filesPut {
	put, s := filesPut{says: noTarget}, Surface{}
	if d.left {
		s, _ = m.router.at(d.x, d.y)
	}
	t, ok := m.targets[s.ID]
	if !ok {
		return put
	}
	if v := m.awayAt(t, d.x, d.y); v != nil {
		put.says = "There is no connection to " + m.placeName(v)
		return put
	}
	a := m.areaAt(t)
	if t.kind != onAreaBody || a == nil {
		return put
	}
	takes, ok := a.Area.(FilesDropper)
	v := areaHost{m, a}.view()
	if !ok || v == nil {
		put.says = "No folder shows here"
		return put
	}
	drop := takes.FilesDropAt(d.x-s.Rect.X, d.y-s.Rect.Y)
	put.machine, put.in, put.at = v.ID, drop.In, drop.At
	put.at.X, put.at.Y = put.at.X+s.Rect.X, put.at.Y+s.Rect.Y
	if put.says = drop.Refused; put.says == "" {
		put.says, put.does = m.dropSays(d, v, drop.In)
	}
	return put
}

// awayAt is the machine of the pane at x, y of the Files window if that is not connected, nil else.
func (m *Model) awayAt(t target, x, y int) *machineView {
	if t.kind != onFilesPane {
		return nil
	}
	for _, b := range m.layout().files {
		if v, ok := m.filesView(m.files.panes[b.pane].front()); ok && b.at.contains(x, y) && v.State != machines.Connected {
			return v
		}
	}
	return nil
}

// dropSays says what becomes of the entries in the folder in of the machine v, or why nothing does.
func (m *Model) dropSays(d *filesDrag, v *machineView, in api.FilesAt) (says string, does bool) {
	folder := wholePath(folderOf(in))
	if len(folder) == 0 { // not known yet
		return "No folder shows here", false
	}
	if d.files.swallows(v.ID, in) {
		return "A folder cannot go into itself", false
	}
	o := d.files.order(v.ID, in, true)
	switch {
	case o.Move && d.stays != "":
		return d.stays, false
	case len(o.Paths) == 0:
		return "Already in this folder", false
	}
	if _, why := m.unreachable(&o); why != "" {
		return why, false
	}
	says, what := "Copy ", strconv.Itoa(len(o.Paths))+" entries"
	if o.Move {
		says = "Move "
	}
	if len(o.Paths) == 1 {
		what = m.dragName(path.Base(o.Paths[0]))
	}
	to := folder[len(folder)-1]
	if to == "/" {
		to = wholeDisk
	}
	says += what + " to " + m.dragName(to)
	if v.ID != d.files.machine {
		says += " on " + m.placeName(v)
	}
	return says, true
}

func (m *Model) dragName(name string) string {
	return m.method.Truncate(clean(name, false), dragName, "…")
}

// drawFilesDrag marks the folder that would take the dragged entries, and says next to the pointer what would happen.
func (m *Model) drawFilesDrag(c *canvas, cursor *tea.Cursor) *tea.Cursor {
	d := m.filesDrag
	if d == nil || !d.left {
		return cursor
	}
	put, style := m.filesPut(d), look.Current().Notice
	switch {
	case put.does:
		c.restyle(put.at, look.Current().Selected)
		style = look.Current().ButtonAccent
	case put.says == noTarget:
		style = look.Current().Button
	}
	w := min(m.method.StringWidth(put.says)+2, m.width)
	at := Rect{max(min(d.x+2, m.width-w), 0), d.y + 1, w, 1}
	if at.Y >= m.height {
		at.Y = d.y - 1 // the row of the pointer stays in view
	}
	c.text(at.X, at.Y, w, m.pad(" "+m.method.Truncate(put.says, w-2, "…"), w), style)
	return uncovered(cursor, at)
}
