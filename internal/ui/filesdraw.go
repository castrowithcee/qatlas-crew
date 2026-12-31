package ui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	wholeDisk  = "Whole disk"
	drivesName = "Drives"
)

// giveFiles gives the Files window the room of the workspace, in full screen and the narrow view all above the lines at
// the bottom. The room of the groups stays as it is for the server.
func (l *layout) giveFiles(narrow bool) {
	at := l.main
	if at.Width <= 0 {
		at = l.panes
	}
	var ways Rect
	if narrow {
		if l.foot.Height > 0 {
			at.Height = l.foot.Y - at.Y // it may have a row that leads back
		}
		ways = Rect{at.X, at.Y, at.Width, min(at.Height, 1)}
		at.Y, at.Height = at.Y+ways.Height, at.Height-ways.Height
	}
	row := min(at.Height, 1)
	*l = layout{menu: l.menu, main: l.main, foot: l.foot, side: l.side, status: l.status, room: l.room, covered: true, ways: ways,
		files: Rect{at.X, at.Y, at.Width, row}, panes: Rect{at.X, at.Y + row, at.Width, at.Height - row}}
}

// filesWhere is the whole path of what a tab shows, "" while it is not known, and what the row calls it, both cleaned.
func (m *Model) filesWhere(a *areaTab) (path, name string) {
	switch a.Kind {
	case state.KindFile:
		return clean(a.File(), false), m.filesFileName(a)
	case state.KindDiff:
		name = kindTitle(a.Kind)
		if n, ok := a.Area.(Titled); ok && n.Title() != "" {
			name = clean(n.Title(), false)
		}
		return name, name
	}
	switch path = clean(a.shownFolder(), false); {
	case path == "":
		return "", kindTitle(state.KindFiles)
	case path == api.DirDrives && a.files.client.ServerOS() == "windows":
		return drivesName, drivesName
	case path == "/":
		return path, wholeDisk
	}
	return path, look.BaseName(path)
}

// filesName is the name of a tab, after that of its machine if that is not this one.
func (m *Model) filesName(a *areaTab) string {
	_, name := m.filesWhere(a)
	if v, ok := m.filesView(a); ok && v.ID != machines.Own {
		name = m.placeName(v) + ": " + name
	}
	return m.method.Truncate(name, maxTabName, "…")
}

// filesItems lays out the row of the tabs in width cells, with a button for a new tab behind them.
func (m *Model) filesItems(width int) []barItem {
	w, gap, controls := &m.files, barGap(width), m.mouseSettings().Capture
	row := &rowItems{gap: gap}
	if m.sideGone() && controls {
		show := m.barButton("sidetoggle", showLabel, target{kind: onSideToggle})
		row.list, row.x = []barItem{show}, show.w+gap
	}
	room, total := width-row.x, 0
	if controls {
		room -= newWidth + gap
	}
	each := make([]int, len(w.tabs))
	for i, a := range w.tabs {
		each[i] = m.filesTabWidth(a, m.filesCloses(i)) + gap
		total += each[i]
	}
	lo, hi, arrow := 0, len(w.tabs)-1, arrowWidth(gap)
	arrows := total > room && controls && room-2*(arrow+gap) > tabExtra
	if arrows {
		room -= 2 * (arrow + gap)
	}
	if total > room {
		lo, hi = window(each, w.first, w.at, room, true)
	}
	w.first = lo
	step := func(id, text string, by int) {
		row.add(id, m.pad(text, arrow), arrow, target{kind: onFilesStep, row: by, name: stepName(by)}, look.Current().Button)
		row.x += gap
	}
	if arrows {
		step("filesprev", strings.Repeat(" ", gap)+"‹", -1)
	}
	for i := lo; i <= hi; i++ {
		m.addFilesTab(row, i, min(each[i]-gap, max(room-gap, tabExtra+1)))
	}
	if arrows {
		step("filesnext", " ›", 1)
	}
	if controls {
		row.add("filesnew", " + ", newWidth, target{kind: onFilesNew}, look.Current().Button)
	}
	return clipped(row.list, width)
}

func (m *Model) filesCloses(i int) bool {
	sign := m.tabSettings().CloseSign
	return sign == config.CloseSignEvery || i == m.files.at && sign == config.CloseSignActive
}

// filesIcon is tabIcon for a tab of the window.
func (m *Model) filesIcon(a *areaTab) (out string) {
	name := look.ActionIcon(kindTitle(a.Kind))
	if a.Kind == state.KindFile {
		name = look.FileIcon(baseOf(a.Path))
	}
	if icon := m.iconStyles().Icon(name); icon != "" {
		out = icon + " "
	}
	if a.Kind == state.KindFile && a.unsaved() != WorkNone {
		out += unsavedSign
	}
	return out
}

func (m *Model) filesTabWidth(a *areaTab, closes bool) int {
	w := m.method.StringWidth(m.filesIcon(a)+m.filesName(a)) + tabExtra
	if closes {
		w += closeWidth
	}
	return max(w, m.tabSettings().MinWidth)
}

func (m *Model) addFilesTab(row *rowItems, i, w int) {
	a, style := m.files.tabs[i], look.Current().Button
	if i == m.files.at {
		style = look.Current().ButtonAccent
	}
	closes := m.filesCloses(i) && w > tabExtra+closeWidth
	if closes {
		w -= closeWidth
	}
	at := target{kind: onFilesTab, row: i, tip: m.filesTip(a)}
	name := m.method.Truncate(m.filesIcon(a)+m.filesName(a), w-tabExtra, "…")
	before := (w - m.method.StringWidth(name)) / 2
	id := strconv.Itoa(i)
	row.add("filestab:"+id, m.pad(strings.Repeat(" ", before)+name, w), w, at, style)
	row.list[len(row.list)-1].icon = true
	if closes {
		row.add("filesclose:"+id, "× ", closeWidth, target{kind: onFilesClose, row: i}, style)
	}
	row.x += row.gap
}

// stepName is what the arrow to the tab by places beside the shown one stands for.
func stepName(by int) string {
	if by < 0 {
		return "Previous tab"
	}
	return "Next tab"
}

// filesTip says what of which machine a tab shows.
func (m *Model) filesTip(a *areaTab) string {
	where, _ := m.filesWhere(a)
	if v, ok := m.filesView(a); ok {
		where = strings.TrimSpace(where + " on " + m.placeName(v))
	}
	return where
}

// drawFiles draws the window and returns the cursor of its tab.
func (m *Model) drawFiles(c *canvas, l layout) *tea.Cursor {
	m.drawFilesWays(c, l.ways)
	a := m.files.front()
	if l.files.Height <= 0 || a == nil {
		return nil
	}
	for _, it := range m.filesItems(l.files.Width) {
		at := Rect{l.files.X + it.x, l.files.Y, it.w, 1}
		c.text(at.X, at.Y, at.Width, it.text, it.style)
		if it.icon {
			m.markIcons(c, at, look.IconNames()...)
		}
	}
	if l.panes.Width <= 0 || l.panes.Height <= 0 {
		return nil
	}
	return m.drawArea(c, a, state.KindFiles, l.panes, true)
}

// placeFiles makes the window react to the mouse. Without its machine only the tabs do.
func (m *Model) placeFiles(l layout, add func(Surface, target)) {
	for _, it := range m.filesWays(l.ways) {
		add(Surface{ID: it.id, Rect: Rect{l.ways.X + it.x, l.ways.Y, it.w, 1}}, it.target)
	}
	if l.files.Height <= 0 {
		return
	}
	for _, it := range m.filesItems(l.files.Width) {
		add(Surface{ID: it.id, Rect: Rect{l.files.X + it.x, l.files.Y, it.w, 1}}, it.target)
	}
	if a := m.files.front(); a != nil && !m.cutOff() {
		add(Surface{ID: "filesbody", Rect: l.panes}, target{kind: onAreaBody, area: a})
	}
}

// filesGesture handles everything of the window but its areas, and reports whether t belongs to that.
func (m *Model) filesGesture(t target, g Gesture) bool {
	switch {
	case t.kind < onFiles || t.kind > onPlacesBar:
		return false
	case t.kind >= onPlace:
		m.placesGesture(t, g)
	case !clicked(g):
	case t.kind == onFiles:
		m.do(actAllFiles)
	case t.kind == onFilesTab:
		m.selectFilesTab(t.row)
	case t.kind == onFilesClose:
		m.closeFilesTab(t.row)
	case t.kind == onFilesNew:
		m.anotherFilesTab()
	case t.kind == onFilesPlaces:
		m.openPlaces()
	case t.kind == onFilesStep:
		m.selectFilesTab(m.files.at + t.row)
	}
	return true
}

// filesStatus is what the status line says about the tab in front: its machine and its folder or file.
func (m *Model) filesStatus() statusText {
	out := statusText{branch: -1}
	if a := m.files.front(); a != nil {
		out.dir, _ = m.filesWhere(a)
		out.spans = []span{{m.placeName(m.facingView()), uv.Style{Attrs: uv.AttrBold}}}
	}
	return out
}
