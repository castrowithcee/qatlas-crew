package ui

import (
	"slices"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The Files window has one pane or two side by side, each with tabs of its own. One of them has the keyboard, and what
// the sidebar and the status line show is about that one.

const (
	// minFilesPane is the least width of a pane beside another one. In less room only the one with the keyboard shows.
	minFilesPane = 36
	otherPaneKey = "f6"

	twoPanesLabel  = "Two panes"
	onePaneLabel   = "One pane"
	otherPaneLabel = "Other pane"
)

// filesPane is a row of tabs with what the one in front shows.
type filesPane struct {
	tabs  []*areaTab
	at    int // the tab in front
	first int // the first one that the row shows
}

// filesBox is where a pane of the window is.
type filesBox struct {
	pane        int
	row, at     Rect
	first, last bool
}

// suffix is side as the end of the name of a surface.
func suffix(side string) string { return strings.TrimSuffix(":"+side, ":") }

func (p *filesPane) front() *areaTab {
	if p == nil || p.at >= len(p.tabs) {
		return nil
	}
	return p.tabs[p.at]
}

// pane is the one with the keyboard, nil if there is none.
func (w *filesWindow) pane() *filesPane {
	if w.cur >= len(w.panes) {
		return nil
	}
	return w.panes[w.cur]
}

func (w *filesWindow) front() *areaTab { return w.pane().front() }

// all are the tabs of both panes.
func (w *filesWindow) all() (out []*areaTab) {
	for _, p := range w.panes {
		out = append(out, p.tabs...)
	}
	return out
}

// find is the pane with a tab and its place there, -1 if no pane has it.
func (w *filesWindow) find(a *areaTab) (pane, at int) {
	for i, p := range w.panes {
		if at := slices.Index(p.tabs, a); at >= 0 {
			return i, at
		}
	}
	return -1, -1
}

// insert puts a tab behind the one in front of the pane with the keyboard.
func (w *filesWindow) insert(a *areaTab) {
	if len(w.panes) == 0 {
		w.panes, w.cur = []*filesPane{{}}, 0
	}
	p := w.pane()
	if len(p.tabs) > 0 {
		p.at++
	}
	p.tabs = slices.Insert(p.tabs, p.at, a)
}

// drop takes the pane i away.
func (w *filesWindow) drop(i int) {
	w.panes = slices.Delete(w.panes, i, i+1)
	w.cur = 0
}

// showFilesTab goes to a tab, in whichever pane it is.
func (m *Model) showFilesTab(a *areaTab) {
	if pane, at := m.files.find(a); pane >= 0 {
		m.files.cur, m.files.panes[pane].at = pane, at
		m.relayout()
	}
}

// focusFilesPane gives the keyboard to a pane.
func (m *Model) focusFilesPane(i int) {
	if i != m.files.cur && i >= 0 && i < len(m.files.panes) {
		m.files.cur = i
		m.relayout()
	}
}

func (m *Model) otherFilesPane() {
	if len(m.files.panes) > 1 {
		m.focusFilesPane(1 - m.files.cur)
	}
}

// filesPaneKey goes to the other pane, also while the machine of this one is away.
func (m *Model) filesPaneKey(k hostKey) bool {
	if !m.inFiles() || len(m.files.panes) < 2 || keyName(k.Key) != otherPaneKey {
		return false
	}
	m.swallowed[k.Code] = true
	m.otherFilesPane()
	return true
}

// toggleFilesPanes adds a pane with the home folder of the same machine, or puts the tabs of both into one. The tab with
// the keyboard stays in front.
func (m *Model) toggleFilesPanes() {
	w, a := &m.files, m.files.front()
	switch {
	case a == nil:
		return
	case len(w.panes) > 1:
		w.panes[0].tabs = append(w.panes[0].tabs, w.panes[1].tabs...)
		w.drop(1)
		m.showFilesTab(a)
		return
	case !m.twoFit(m.layout().panes.Width):
		m.hintRefused("Not enough room for two panes, widen the terminal or collapse the sidebar")
		return
	}
	w.panes, w.cur = append(w.panes, &filesPane{}), 1
	if !m.insertFilesTab(filesPlace{Machine: a.files.home.id}) {
		w.drop(1)
	}
	m.relayout()
}

// twoFit reports that two panes can show in width columns. The narrow view shows one.
func (m *Model) twoFit(width int) bool { return !m.narrow() && width > 2*minFilesPane }

// giveFiles gives the Files window the room of the workspace, in full screen and the narrow view all above the lines at
// the bottom. The room of the groups stays as it is for the server.
func (m *Model) giveFiles(l *layout) {
	at := l.main
	if at.Width <= 0 {
		at = l.panes
	}
	var ways Rect
	if m.narrow() {
		if l.foot.Height > 0 {
			at.Height = l.foot.Y - at.Y // it may have a row that leads back
		}
		ways = Rect{at.X, at.Y, at.Width, min(at.Height, 1)}
		at.Y, at.Height = at.Y+ways.Height, at.Height-ways.Height
	}
	row := min(at.Height, 1)
	*l = layout{menu: l.menu, main: l.main, foot: l.foot, side: l.side, status: l.status, room: l.room, covered: true, ways: ways,
		panes: Rect{at.X, at.Y + row, at.Width, at.Height - row}}
	box := func(pane, x, width int) filesBox {
		return filesBox{pane: pane, row: Rect{x, at.Y, width, row}, at: Rect{x, at.Y + row, width, at.Height - row}}
	}
	if len(m.files.panes) < 2 || !m.twoFit(at.Width) {
		l.files = []filesBox{box(m.files.cur, at.X, at.Width)}
	} else {
		left := filesLeft(m.side.Files.Share, at.Width)
		l.files = []filesBox{box(0, at.X, left), box(1, at.X+left+1, at.Width-left-1)}
		l.filesLine = Rect{at.X + left, at.Y, 1, at.Height}
	}
	l.files[0].first, l.files[len(l.files)-1].last = true, true
}

// filesLeft is the width of the left one of two panes in width columns, which gets that share, 0 for half.
func filesLeft(share float64, width int) int {
	left := (width - 1) / 2
	if share > 0 {
		left = int(share*float64(width-1) + 0.5)
	}
	return min(max(left, minFilesPane), width-1-minFilesPane)
}

// dragFilesLine moves the line between the panes, a double click makes them equal.
func (m *Model) dragFilesLine(g Gesture) {
	room := m.layout().panes
	switch {
	case g.Kind == DoubleClick:
		m.side.Files.Share = 0
	case moves(g) && m.twoFit(room.Width):
		share := float64(max(g.X-room.X, 1)) / float64(room.Width-1)
		m.side.Files.Share = float64(filesLeft(share, room.Width)) / float64(room.Width-1)
	default:
		return
	}
	m.dragged(g)
}

// filesTools are the buttons for the panes at the end of the row of the last one. room is what the tabs leave free: in
// less only the icons show.
func (m *Model) filesTools(b filesBox, gap, room int) (out []barItem, width int) {
	if !b.last || !m.mouseSettings().Capture || m.narrow() && len(m.files.panes) < 2 {
		return nil, 0
	}
	type button struct{ id, label, tip, key string }
	row := []button{{"filespanes", twoPanesLabel, "Another folder beside this one", ""}}
	if len(m.files.panes) > 1 {
		row[0].label, row[0].tip = onePaneLabel, "The tabs of both in one row"
		if b.first { // the other one has no room
			row = slices.Insert(row, 0, button{"filesother", otherPaneLabel, "Show the other one of the two panes", otherPaneKey})
		}
	}
	for _, short := range []bool{false, true} {
		out, width = nil, 0
		for _, one := range row {
			text := look.Labeled(m.iconStyles(), one.label)
			if icon := m.iconStyles().Icon(look.ActionIcon(one.label)); short && icon != "" {
				text = icon
			}
			tip, key := Tip(one.label, one.tip, one.key, m.method.StringWidth(text)+2)
			it := m.barButton(one.id, text, target{kind: onFilesPanes, action: one.id, tip: tip, tipKey: key})
			it.icon, it.x = true, width
			out, width = append(out, it), width+it.w+gap
		}
		if width <= room {
			break
		}
	}
	return out, width
}

func (m *Model) filesToolClick(id string) {
	if id == "filesother" {
		m.otherFilesPane()
		return
	}
	m.toggleFilesPanes()
}

// filesCommands are the entries of the list of actions about the panes.
func (m *Model) filesCommands() []command {
	if !m.inFiles() {
		return nil
	}
	one := func(name, desc, key string, run func(*Model)) command {
		return command{id: "files:" + name, name: name, desc: desc, key: key, icon: look.ActionIcon(name), here: true, run: run}
	}
	if len(m.files.panes) < 2 {
		if m.narrow() {
			return nil
		}
		return []command{one(twoPanesLabel, "Another folder beside this one", "", (*Model).toggleFilesPanes)}
	}
	return []command{one(otherPaneLabel, "Give it the keyboard", otherPaneKey, (*Model).otherFilesPane),
		one(onePaneLabel, "The tabs of both in one row", "", (*Model).toggleFilesPanes)}
}

// drawFilesAway says at the bottom of a pane without the keyboard that its machine is not connected. For the one with
// it the notice does.
func (m *Model) drawFilesAway(c *canvas, b filesBox, a *areaTab) {
	v, ok := m.filesView(a)
	if !ok || v.State == machines.Connected || b.pane == m.files.cur || b.at.Height <= 0 {
		return
	}
	line := Rect{b.at.X, b.at.Y + b.at.Height - 1, b.at.Width, 1}
	c.text(line.X, line.Y, line.Width, m.pad(" "+m.method.Truncate(awayWhy(v.Machine), line.Width-2, "…"), line.Width), look.Current().Notice)
}

func drawFilesLine(c *canvas, r Rect) {
	for y := range r.Height {
		c.SetCell(r.X, r.Y+y, &uv.Cell{Content: "│", Width: 1, Style: look.Current().Frame})
	}
}
