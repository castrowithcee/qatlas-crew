package ui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// While the Files window shows, the sidebar has machines and folders in place of the spaces and agents.

// filesRow is a line of that sidebar, a heading without open.
type filesRow struct {
	id, label  string
	icon       tui.IconName // before the label
	sign, tail span         // sign takes the place of icon
	tip        string
	machine    bool
	on, half   bool // the folder that shows, or its machine
	quiet, dim bool // a line that only says something, or one for a machine that is not at hand
	open       func(*Model)
}

// filesRows are all lines. The narrow strip of a hidden sidebar has neither headings nor folders used recently, which
// would all look alike there.
func (m *Model) filesRows(strip bool) []filesRow {
	rows := m.filesWaysBack()
	add := func(heading string, more []filesRow) {
		if !strip && len(more) > 0 {
			rows = append(rows, filesRow{label: heading})
		}
		rows = append(rows, more...)
	}
	add("Machines", m.filesMachines())
	add("Places", m.filesPlaceRows())
	add("Favorites", m.favoriteRows(strip))
	if !strip {
		add("Recent", m.recentRows())
	}
	return rows
}

func (m *Model) filesWaysBack() []filesRow {
	back := "Back"
	if sp := m.space(); sp != nil {
		back += " to " + clean(sp.Name, false)
	}
	rows := []filesRow{{id: "back", label: back, sign: span{"‹", look.Current().Accent}, tip: back, open: (*Model).closeFiles}}
	waiting := 0
	for _, e := range m.agentEntries() {
		if e.info.AgentStatus == api.AgentBlocked {
			waiting++
		}
	}
	if waiting == 0 {
		return rows
	}
	text := "1 agent waits for you"
	if waiting > 1 {
		text = strconv.Itoa(waiting) + " agents wait for you"
	}
	return append(rows, filesRow{id: "agents", label: text, sign: dot(api.AgentBlocked), tip: "Back to the space, with the list of agents",
		open: (*Model).showWaiting})
}

// showWaiting leads to the agents that wait.
func (m *Model) showWaiting() {
	m.closeFiles()
	if m.side.Hidden {
		m.toggleSide()
	}
	m.showList(true)
}

func (m *Model) filesMachines() (rows []filesRow) {
	front := m.files.front()
	for _, v := range m.views() {
		sign, word := hostMark(v.Machine)
		if sign.text == "" {
			sign = span{"●", uv.Style{Fg: look.Current().Idle}}
		}
		name := m.placeName(v)
		row := filesRow{id: "machine:" + v.ID, machine: true, label: name, sign: sign, tip: "Home folder of " + name,
			half: front != nil && front.files.home.id == v.ID, open: func(m *Model) { m.openFilesPlace(filesPlace{Machine: v.ID}) }}
		if word != "" {
			row.tail, row.tip = span{word, sign.style}, name+": "+word
			row.open = func(m *Model) { m.wayBack(v).run(m) }
		}
		rows = append(rows, row)
	}
	return rows
}

// filesPlaceRows are the places of the machine of the tab in front.
func (m *Model) filesPlaceRows() []filesRow {
	a := m.files.front()
	if a == nil {
		return nil
	}
	machine, home, now := a.files.home.id, m.files.homes[a.files.client], a.shownFolder()
	place := func(id, label string, icon tui.IconName, root, path string) filesRow {
		return filesRow{id: id, label: label, icon: icon, tip: strings.TrimSpace(label + " " + clean(path, false)), on: path != "" && path == now,
			open: func(m *Model) { m.openFilesPlace(filesPlace{Machine: machine, FilesAt: api.FilesAt{Root: root}}) }}
	}
	rows := []filesRow{place("home", "Home", icons.Home, "", home.path)}
	if home.downloads != "" {
		rows = append(rows, place("downloads", downloadsName, icons.Download, home.downloads, home.downloads))
	}
	return append(rows, place("disk", wholeDisk, icons.Server, "/", "/"),
		filesRow{id: "trash", label: trashTitle, icon: icons.Trash, tip: trashTitle, open: (*Model).showTrash})
}

func (m *Model) recentRows() (rows []filesRow) {
	a := m.files.front()
	if a == nil {
		return nil
	}
	now := a.shownFolder()
	for i, at := range m.side.Files.Recent {
		v, ok := m.viewOf(at.Machine)
		if !ok {
			continue
		}
		row := filesRow{id: "recent:" + strconv.Itoa(i), label: look.BaseName(clean(at.Root, false)), icon: icons.Clock, tip: clean(at.Root, false),
			open: func(m *Model) { m.openFilesPlace(at) }}
		if here := at.Machine == a.files.home.id; here {
			row.on = at.Root == now
		} else {
			row.tail, row.tip = span{m.placeName(v), look.Current().Quiet}, row.tip+" on "+m.placeName(v)
		}
		rows = append(rows, row)
	}
	return rows
}

// openFilesPlace shows a folder in the tab in front, or in that of the folder of the file in front, which stays. A tab
// stays with its machine, so another machine gets a new one in place of the folder in front.
func (m *Model) openFilesPlace(at filesPlace) {
	a := m.files.front()
	if a == nil {
		return
	}
	folder := m.filesFolderTab(a)
	v, ok := m.viewOf(at.Machine)
	switch {
	case !ok || v.State != machines.Connected:
		m.hintRefused("Not connected to that machine")
	case a.files.home.id == at.Machine && folder >= 0:
		m.files.pane().at = folder
		m.showFilesFolder(at.FilesAt)
	case m.openFilesTab(at) && a.Kind == state.KindFiles:
		m.closeFilesTab(m.files.pane().at - 1)
	}
}

// filesList lays out the lines in a sidebar at r. Above a heading a row stays free.
func (m *Model) filesList(r Rect) ([]filesRow, sideList, sideParts) {
	p := m.side.parts(r)
	rows := m.filesRows(p.strip)
	heights := make([]int, len(rows))
	var cuts []int
	for i, row := range rows {
		heights[i] = 1
		if row.open == nil && !row.quiet && i > 0 {
			cuts = append(cuts, i)
		}
	}
	return rows, newCutList(at(r, 0, max(p.toggle.Y-r.Y, 0)), heights, m.files.scroll, cuts...), p
}

func (m *Model) drawFilesSide(c *canvas, r Rect) {
	rows, list, p := m.filesList(r)
	for y := range p.edge.Height {
		c.SetCell(p.edge.X, p.edge.Y+y, &uv.Cell{Content: "│", Width: 1, Style: look.Current().Frame})
	}
	list.each(func(i int, r Rect) { m.drawFilesRow(c, r, rows[i], p.strip) })
	if bar, at := list.bar(); list.scrolls() {
		bar.draw(c, at.X, at.Y, false)
	}
	m.drawSideToggle(c, p)
	m.markIcons(c, r, look.IconNames()...)
}

func (m *Model) drawFilesRow(c *canvas, r Rect, row filesRow, strip bool) {
	if row.open == nil {
		style := look.Current().Head
		if row.quiet {
			style = look.Current().Quiet
		}
		c.line(r.X, r.Y, r.Width, span{" " + row.label, style})
		return
	}
	sign := row.sign
	if icon := m.iconStyles().Icon(row.icon); row.icon != "" && icon != "" {
		sign = span{icon, look.Current().Accent}
	}
	if strip {
		first := span{text: m.method.Truncate(row.label, 1, "")}
		switch {
		case sign.text == "":
			c.line(r.X+1, r.Y, r.Width-1, first)
		case row.machine:
			c.line(r.X+1, r.Y, r.Width-1, sign, span{text: " "}, first)
		default:
			c.line(r.X+1, r.Y, r.Width-1, sign)
		}
	} else {
		room, tail := r.Width-2, row.tail
		if sign.text != "" {
			sign.text += " "
			room -= m.method.StringWidth(sign.text)
		}
		if tail.text != "" {
			tail.text = " " + m.method.Truncate(tail.text, max(room/2, 1), "…")
			room -= m.method.StringWidth(tail.text)
		}
		name := entryName(row.on)
		if row.dim {
			name = look.Current().Quiet
		}
		c.line(r.X+1, r.Y, r.Width-1, sign, span{m.method.Truncate(row.label, max(room, 1), "…"), name}, tail)
	}
	if row.half {
		c.line(r.X, r.Y, 1, span{"▎", look.Current().Accent})
	}
	if row.on {
		c.shade(r)
	}
}

func (m *Model) placeFilesSide(r Rect, add func(Surface, target)) {
	rows, list, p := m.filesList(r)
	put := func(id string, r Rect, t target) {
		if r.Width > 0 && r.Height > 0 {
			add(Surface{ID: id, Rect: r}, t)
		}
	}
	put("places", list.body, target{kind: onPlaces})
	list.each(func(i int, r Rect) {
		if row := rows[i]; row.open != nil {
			put("place:"+row.id, r, target{kind: onPlace, action: row.id, tip: row.tip})
		}
	})
	if _, at := list.bar(); list.scrolls() {
		put("placesbar", at, target{kind: onPlacesBar})
	}
	if !p.strip {
		put("edge", p.edge, target{kind: onEdge})
	}
	put("sidetoggle", p.toggle, target{kind: onSideToggle})
}

func (m *Model) placesGesture(t target, g Gesture) {
	rows, list, _ := m.filesList(m.layout().side)
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		m.files.scroll = min(max(list.wheeled(g.Steps), 0), list.last())
		m.relayout()
	case t.kind == onPlacesBar:
		bar, at := list.bar()
		if offset, ok := bar.drag(g, at.Y, &m.drag.grab); ok {
			m.files.scroll = list.last() - offset
			m.relayout()
		}
	case t.kind == onPlace && clicked(g):
		if i := slices.IndexFunc(rows, func(r filesRow) bool { return r.id == t.action }); i >= 0 {
			rows[i].open(m)
		}
	}
}

// filesHome is what the sidebar knows about the home folder of a machine.
type filesHome struct{ path, downloads string } // without downloads it has none

const downloadsName = "Downloads"

// askHome learns the home folder of the machine of a tab.
func (m *Model) askHome(a *areaTab) {
	c := a.files.client
	if m.files.homes == nil {
		m.files.homes = map[*client.Client]filesHome{}
	}
	was := m.files.homes[c]
	m.files.homes[c] = was // so that it is asked for once
	c.Call(api.MethodDirList, api.DirList{}, decoded(func(res api.Dirs, err error) {
		if err != nil {
			return
		}
		h := filesHome{path: res.Path}
		if i := slices.IndexFunc(res.Dirs, func(d api.Dir) bool { return d.Name == downloadsName }); i >= 0 {
			h.downloads = res.Dirs[i].Path
		}
		m.files.homes[c] = h
		m.relayout()
	}))
}

// recentMost is how many folders are remembered.
const recentMost = 8

// filesSaved is what the client remembers of the Files window.
type filesSaved struct {
	Open   bool         `json:"open,omitempty"`
	Tabs   []filesPlace `json:"tabs,omitempty"`
	At     int          `json:"at,omitempty"`
	Right  *filesRight  `json:"right,omitempty"`  // the second pane, nil for none
	Share  float64      `json:"share,omitempty"`  // of the first one, 0 for half
	Recent []filesPlace `json:"recent,omitempty"` // the last one first, with Root alone
}

// filesRight is the second pane of the window as it is remembered.
type filesRight struct {
	Tabs []filesPlace `json:"tabs"`
	At   int          `json:"at,omitempty"`
	Keys bool         `json:"keys,omitempty"` // it has the keyboard
}

func (r *filesRight) same(o *filesRight) bool {
	if r == nil || o == nil {
		return r == o
	}
	return r.At == o.At && r.Keys == o.Keys && slices.Equal(r.Tabs, o.Tabs)
}

// restoreFiles brings the window back as it was when the client ended. A machine that is not connected yet is waited for.
func (m *Model) restoreFiles() {
	was, w := m.side.Files, &m.files
	m.restoreFilesPane(was.Tabs, was.At)
	if r := was.Right; r != nil {
		m.restoreFilesPane(r.Tabs, r.At)
		if !r.Keys {
			w.cur = 0
		}
	}
	w.open = was.Open && len(w.panes) > 0
}

// restoreFilesPane adds a pane with these tabs, as far as their machines are still there, unless none is left.
func (m *Model) restoreFilesPane(tabs []filesPlace, at int) {
	w, p := &m.files, &filesPane{}
	w.panes, w.cur = append(w.panes, p), len(w.panes)
	for _, one := range tabs {
		if !m.insertFilesTab(one) && len(p.tabs) < at {
			at-- // its machine is gone
		}
	}
	if len(p.tabs) == 0 {
		w.drop(w.cur)
		return
	}
	p.at = min(max(at, 0), len(p.tabs)-1)
}

// noteFiles remembers what the window shows.
func (m *Model) noteFiles() {
	if m.files.ending != nil {
		return // its tabs are there again the next time
	}
	saved := &m.side.Files
	var tabs []filesPlace
	var at int
	var right *filesRight
	for i, p := range m.files.panes {
		switch one, front := p.places(); {
		case len(one) == 0:
		case tabs == nil:
			tabs, at = one, front
		default:
			right = &filesRight{one, front, i == m.files.cur}
		}
	}
	changed := saved.Open != m.files.open || saved.At != at || !slices.Equal(saved.Tabs, tabs) || !saved.Right.same(right)
	saved.Open, saved.Tabs, saved.At, saved.Right = m.files.open, tabs, at, right
	if m.inFiles() && m.noteRecent(m.files.front()) || changed {
		m.side.save()
	}
}

// noteRecent puts the folder of a tab first, and reports whether it was not there. It leaves out the places. On the way
// down only the last folder stays.
func (m *Model) noteRecent(a *areaTab) bool {
	home, path := m.files.homes[a.files.client], a.shownFolder()
	if home.path == "" || path == "" || path == "/" || path == home.path || path == home.downloads {
		return false
	}
	one, all := filesPlace{Machine: a.files.home.id, FilesAt: api.FilesAt{Root: path}}, m.side.Files.Recent
	if len(all) > 0 && all[0] == one {
		return false
	}
	all = slices.DeleteFunc(slices.Clone(all), func(r filesPlace) bool { _, there := m.viewOf(r.Machine); return r == one || !there })
	if len(all) > 0 && all[0].Machine == one.Machine && directlyIn(path, all[0].Root) {
		all = all[1:]
	}
	all = slices.Insert(all, 0, one)
	m.side.Files.Recent = all[:min(len(all), recentMost)]
	return true
}

func directlyIn(path, folder string) bool {
	rest, ok := strings.CutPrefix(path, folder)
	name := strings.TrimLeft(rest, `/\`)
	return ok && name != "" && name != rest && !strings.ContainsAny(name, `/\`)
}
