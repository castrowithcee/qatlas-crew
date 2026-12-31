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

// side names the surfaces of a pane apart from those of the first one.
func (b filesBox) side() string {
	if b.pane == 0 {
		return ""
	}
	return "right:"
}

// filesItems lays out the row of the tabs of a pane, with a button for a new tab behind them and those for the panes at
// the end.
func (m *Model) filesItems(b filesBox) []barItem {
	width, controls := b.row.Width, m.mouseSettings().Capture
	p, gap, side := m.files.panes[b.pane], barGap(width), b.side()
	row := &rowItems{gap: gap}
	if b.first && m.sideGone() && controls {
		show := m.barButton("sidetoggle", showLabel, target{kind: onSideToggle})
		row.list, row.x = []barItem{show}, show.w+gap
	}
	room, total := width-row.x, 0
	if controls {
		room -= newWidth + gap
	}
	each := make([]int, len(p.tabs))
	for i, a := range p.tabs {
		each[i] = m.filesTabWidth(a, m.filesCloses(p, i)) + gap
		total += each[i]
	}
	tools, taken := m.filesTools(b, gap, room-total)
	room -= taken
	lo, hi, arrow := 0, len(p.tabs)-1, arrowWidth(gap)
	arrows := total > room && controls && room-2*(arrow+gap) > tabExtra
	if arrows {
		room -= 2 * (arrow + gap)
	}
	if total > room {
		lo, hi = window(each, p.first, p.at, room, true)
	}
	p.first = lo
	step := func(id, text string, by int) {
		row.add(id, m.pad(text, arrow), arrow, target{kind: onFilesStep, pane: b.pane, row: by, name: stepName(by)}, look.Current().Button)
		row.x += gap
	}
	if arrows {
		step("filesprev"+suffix(side), strings.Repeat(" ", gap)+"‹", -1)
	}
	for i := lo; i <= hi; i++ {
		m.addFilesTab(row, b, i, min(each[i]-gap, max(room-gap, tabExtra+1)))
	}
	if arrows {
		step("filesnext"+suffix(side), " ›", 1)
	}
	if controls {
		row.add("filesnew"+suffix(side), " + ", newWidth, target{kind: onFilesNew, pane: b.pane}, look.Current().Button)
	}
	for _, it := range tools {
		it.x += max(width-taken+gap, row.x+gap)
		row.list = append(row.list, it)
	}
	return clipped(row.list, width)
}

func (m *Model) filesCloses(p *filesPane, i int) bool {
	sign := m.tabSettings().CloseSign
	return sign == config.CloseSignEvery || i == p.at && sign == config.CloseSignActive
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

// addFilesTab adds the tab i of a pane. The accent is for the pane with the keyboard alone.
func (m *Model) addFilesTab(row *rowItems, b filesBox, i, w int) {
	p, style := m.files.panes[b.pane], look.Current().Button
	switch {
	case i == p.at && b.pane == m.files.cur:
		style = look.Current().ButtonAccent
	case i == p.at:
		style = look.Current().Selected
	}
	a, closes := p.tabs[i], m.filesCloses(p, i) && w > tabExtra+closeWidth
	if closes {
		w -= closeWidth
	}
	at := target{kind: onFilesTab, pane: b.pane, row: i, tip: m.filesTip(a)}
	name := m.method.Truncate(m.filesIcon(a)+m.filesName(a), w-tabExtra, "…")
	before := (w - m.method.StringWidth(name)) / 2
	id := b.side() + strconv.Itoa(i)
	row.add("filestab:"+id, m.pad(strings.Repeat(" ", before)+name, w), w, at, style)
	row.list[len(row.list)-1].icon = true
	if closes {
		row.add("filesclose:"+id, "× ", closeWidth, target{kind: onFilesClose, pane: b.pane, row: i}, style)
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

// drawFiles draws the window and returns the cursor of the tab with the keyboard.
func (m *Model) drawFiles(c *canvas, l layout) (at *tea.Cursor) {
	m.drawFilesWays(c, l.ways)
	for _, b := range l.files {
		a := m.files.panes[b.pane].front()
		if b.row.Height <= 0 || a == nil {
			continue
		}
		for _, it := range m.filesItems(b) {
			at := Rect{b.row.X + it.x, b.row.Y, it.w, 1}
			c.text(at.X, at.Y, at.Width, it.text, it.style)
			if it.icon {
				m.markIcons(c, at, look.IconNames()...)
			}
		}
		if b.at.Width <= 0 || b.at.Height <= 0 {
			continue
		}
		if cursor := m.drawArea(c, a, state.KindFiles, b.at, b.pane == m.files.cur); cursor != nil {
			at = cursor
		}
		m.drawFilesAway(c, b, a)
	}
	drawFilesLine(c, l.filesLine)
	return at
}

// placeFiles makes the window react to the mouse. Of a tab without its machine nothing does.
func (m *Model) placeFiles(l layout, add func(Surface, target)) {
	for _, it := range m.filesWays(l.ways) {
		add(Surface{ID: it.id, Rect: Rect{l.ways.X + it.x, l.ways.Y, it.w, 1}}, it.target)
	}
	if l.filesLine.Height > 0 {
		add(Surface{ID: "filesline", Rect: l.filesLine}, target{kind: onFilesLine})
	}
	for _, b := range l.files {
		if b.row.Height <= 0 {
			continue
		}
		if len(m.files.panes) > 1 {
			add(Surface{ID: "filesrow" + suffix(b.side()), Rect: b.row}, target{kind: onFilesPane, pane: b.pane})
		}
		for _, it := range m.filesItems(b) {
			add(Surface{ID: it.id, Rect: Rect{b.row.X + it.x, b.row.Y, it.w, 1}}, it.target)
		}
		body := target{kind: onFilesPane, pane: b.pane}
		a := m.files.panes[b.pane].front()
		if v, ok := m.filesView(a); ok && v.State == machines.Connected {
			body.kind, body.area = onAreaBody, a
		}
		if body.area != nil || len(m.files.panes) > 1 {
			add(Surface{ID: "filesbody" + suffix(b.side()), Rect: b.at}, body)
		}
	}
}

// filesGesture handles everything of the window but its areas, and reports whether t belongs to that.
func (m *Model) filesGesture(t target, g Gesture) bool {
	switch {
	case t.kind < onFiles || t.kind > onPlacesBar:
		return false
	case t.kind >= onPlace:
		m.placesGesture(t, g)
	case t.kind == onFilesLine:
		m.dragFilesLine(g)
	case !clicked(g):
	case t.kind == onFiles:
		m.do(actAllFiles)
	case t.kind == onFilesPanes:
		m.filesToolClick(t.action)
	default:
		m.focusFilesPane(t.pane)
		m.filesRowClick(t)
	}
	return true
}

// filesRowClick is a click on the row of tabs of the pane with the keyboard.
func (m *Model) filesRowClick(t target) {
	switch {
	case t.kind == onFilesTab:
		m.selectFilesTab(t.row)
	case t.kind == onFilesClose:
		m.closeFilesTab(t.row)
	case t.kind == onFilesNew:
		m.anotherFilesTab()
	case t.kind == onFilesPlaces:
		m.openPlaces()
	case t.kind == onFilesStep:
		m.selectFilesTab(m.files.pane().at + t.row)
	}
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
