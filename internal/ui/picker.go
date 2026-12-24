package ui

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	pickerWidth  = 60
	pickerHeight = 20
	// pickerExtra is what the picker takes beside its rows: the frame, the
	// folder, the filter and a line for notes.
	pickerExtra = 5

	pickerOn       = "On machine "
	actPickMachine = "machine"
)

// picker asks for the folder of a new space, and for its machine if several are
// connected. The folders are those of that machine.
type picker struct {
	machine string // its id
	dirs    api.Dirs
	waiting bool // for the answer to the last question
	problem string
	filter  renaming
	at      int // the selected row
	first   int // the first one that shows
	asked   int // counts questions, so that a late answer is dropped
}

type pickKind int

const (
	pickHere pickKind = iota
	pickUp
	pickInto
)

type pickRow struct {
	kind  pickKind
	label string
	path  string
	repo  bool
}

func (m *Model) newSpace() {
	m.picker = &picker{machine: m.machine.now.ID}
	m.pickFrom(m.client.Pane(m.client.Focused()).Dir)
	m.relayout()
}

// pickable are the machines a space can be made on.
func (m *Model) pickable() []*machineView {
	return slices.DeleteFunc(m.views(), func(v *machineView) bool { return v.State != machines.Connected })
}

// pickOn shows the folders of another machine.
func (m *Model) pickOn(v *machineView) {
	m.picker.machine, m.picker.dirs = v.ID, api.Dirs{}
	m.pickFrom(v.c.Pane(v.c.Focused()).Dir)
	m.relayout()
}

// pickNext goes on to the next machine.
func (m *Model) pickNext() {
	if list := m.pickable(); len(list) > 1 {
		i := slices.IndexFunc(list, func(v *machineView) bool { return v.ID == m.picker.machine })
		m.pickOn(list[(i+1)%len(list)])
	}
}

// pickMachine opens the list of machines over the picker.
func (m *Model) pickMachine(x, y int) {
	p := m.picker
	var entries []entry
	for _, v := range m.pickable() {
		entries = append(entries, entry{machineName(v.Machine), func(m *Model) { m.pickOn(v) }})
	}
	m.openMenu(x, y, func(m *Model) bool { return m.picker != p }, entries)
}

// pickedOn names the machine of the picker, "" if there is no choice.
func (m *Model) pickedOn() string {
	if v, ok := m.viewOf(m.picker.machine); ok && (len(m.pickable()) > 1 || v.ID != m.machine.now.ID) {
		return machineName(v.Machine)
	}
	return ""
}

func (m *Model) closePicker() {
	m.picker = nil
	m.relayout()
}

// pickFrom shows the folders in a folder. If the first one cannot be read, the
// home folder takes its place.
func (m *Model) pickFrom(path string) {
	p := m.picker
	p.asked++
	n := p.asked
	p.waiting, p.problem, p.filter, p.at, p.first = true, "", renaming{}, 0, 0
	v, ok := m.viewOf(p.machine)
	if !ok || v.State != machines.Connected {
		p.waiting, p.problem = false, "the machine is not connected"
		return
	}
	v.c.ListDirs(path, func(dirs api.Dirs, err error) {
		if m.picker != p || p.asked != n {
			return
		}
		p.waiting = false
		var refused *proto.Error
		switch {
		case err == nil:
			p.dirs = dirs
		case p.dirs.Path == "" && path != "":
			m.pickFrom("")
		case errors.As(err, &refused):
			p.problem = refused.Message
		default:
			p.problem = err.Error()
		}
	})
}

func (p *picker) rows() []pickRow {
	if p.waiting || p.dirs.Path == "" {
		return nil
	}
	var out []pickRow
	filter := strings.ToLower(p.filter.String())
	if filter == "" {
		// The list of drives on Windows is no folder.
		drives := p.dirs.Path == api.DirDrives && len(p.dirs.Dirs) > 0 && !strings.HasPrefix(p.dirs.Dirs[0].Path, "/")
		if !drives {
			out = append(out, pickRow{pickHere, "Open this folder", p.dirs.Path, p.dirs.Repo})
		}
		if p.dirs.Parent != "" {
			out = append(out, pickRow{pickUp, "..", p.dirs.Parent, false})
		}
	}
	for _, d := range p.dirs.Dirs {
		if strings.Contains(strings.ToLower(d.Name), filter) {
			out = append(out, pickRow{pickInto, clean(d.Name, false), d.Path, d.Repo})
		}
	}
	return out
}

func (m *Model) pickerRect() Rect {
	w, h := min(pickerWidth, m.width), min(pickerHeight, m.height)
	return Rect{(m.width - w) / 2, (m.height - h) / 2, w, h}
}

// pickerBody is what lies below the line of the machine, which shows only if there
// is a choice.
func (m *Model) pickerBody() Rect {
	box := m.pickerRect()
	if m.pickedOn() == "" {
		return box
	}
	return Rect{box.X, box.Y + 1, box.Width, max(box.Height-1, 0)}
}

// pickerRows is the room for rows.
func (m *Model) pickerRows() Rect {
	box := m.pickerBody()
	rule := len(look.Divider(box.Width)) // below the filter
	return Rect{box.X + 1, box.Y + 3 + rule, max(box.Width-2, 0), max(box.Height-pickerExtra-rule, 0)}
}

// selectRow moves the selection and keeps it in view.
func (m *Model) selectRow(i int) {
	p, room := m.picker, m.pickerRows().Height
	p.at = max(min(i, len(p.rows())-1), 0)
	p.first = max(min(p.first, p.at), p.at-room+1, 0)
	m.relayout()
}

func (m *Model) pick(i int) {
	rows := m.picker.rows()
	if i >= len(rows) {
		return
	}
	if row := rows[i]; row.kind != pickHere {
		m.pickFrom(row.path)
		return
	}
	on, path := m.picker.machine, rows[i].path
	if v, ok := m.viewOf(on); !ok || v.State != machines.Connected {
		m.picker.problem = "the machine is not connected"
		m.relayout()
		return
	}
	m.closePicker()
	m.onMachine(on, destination{}, func(m *Model) {
		m.toTerminal()
		m.newSpaceIn(path)
	})
}

// newSpaceIn creates a space in dir, asking for its name first if the settings say so. The name of the folder is
// filled in and selected, and it is also what an empty name gets. Left like that, the space follows its folder.
func (m *Model) newSpaceIn(dir string) {
	folder := client.SpaceName(dir)
	create := func(m *Model, name string) {
		m.client.Act(api.MethodSpaceCreate,
			api.SpaceCreate{Name: name, AutoName: name == folder, Focus: true, Launch: api.Launch{Dir: dir}})
	}
	if !m.tabSettings().AskSpaceName {
		create(m, folder)
		return
	}
	input := &renaming{Line: line.Selected(folder)}
	m.show(&dialog{
		title: "New space", input: input, buttons: []string{"Create", "Cancel"},
		accept: func(m *Model) { create(m, cmp.Or(strings.TrimSpace(input.String()), folder)) },
	})
}

func (m *Model) pickerKey(k tea.Key) {
	p := m.picker
	page := max(m.pickerRows().Height-1, 1)
	switch k.Code {
	case tea.KeyEscape:
		m.closePicker()
	case tea.KeyEnter, tea.KeyKpEnter:
		m.pick(p.at)
	case tea.KeyTab:
		m.pickNext()
	case tea.KeyUp, tea.KeyKpUp:
		m.selectRow(p.at - 1)
	case tea.KeyDown, tea.KeyKpDown:
		m.selectRow(p.at + 1)
	case tea.KeyPgUp, tea.KeyKpPgUp:
		m.selectRow(p.at - page)
	case tea.KeyPgDown, tea.KeyKpPgDown:
		m.selectRow(p.at + page)
	default:
		if k.Code == tea.KeyBackspace && p.filter.String() == "" {
			if p.dirs.Parent != "" {
				m.pickFrom(p.dirs.Parent)
			}
			return
		}
		before := p.filter.String()
		p.filter.edit(k)
		m.filtered(before)
	}
}

// filtered selects the first match after a change of the filter.
func (m *Model) filtered(before string) {
	if m.picker.filter.String() != before {
		m.picker.at, m.picker.first = 0, 0
	}
	m.relayout()
}

func (m *Model) pickerPaste(text string) {
	before := m.picker.filter.String()
	m.picker.filter.Insert(text)
	m.filtered(before)
}

func (m *Model) placePicker(add func(Surface, target)) {
	box := m.pickerRect()
	add(Surface{ID: "away", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onAway})
	add(Surface{ID: "picker", Rect: box}, target{kind: onPicker})
	r := m.pickerRows()
	for i := m.picker.first; i < min(len(m.picker.rows()), m.picker.first+r.Height); i++ {
		at := Rect{r.X, r.Y + i - m.picker.first, r.Width, 1}
		add(Surface{ID: "pick:" + strconv.Itoa(i), Rect: at}, target{kind: onPick, row: i})
	}
	if r := m.pickerMachine(); r.Width > 0 {
		add(Surface{ID: "pickmachine", Rect: r}, target{kind: onPicker, action: actPickMachine})
	}
	add(Surface{ID: "pickclose", Rect: Rect{box.X + box.Width - 4, box.Y, 3, 1}}, target{kind: onAway})
}

func (m *Model) pickerGesture(t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways && t.kind != onAway:
		m.selectRow(m.picker.at + g.Steps)
	case t.action == actPickMachine && clicked(g):
		m.pickMachine(g.X, g.Y+1)
	case g.Kind == Click && t.kind == onAway:
		m.closePicker()
	case g.Kind == Click && g.Button == Left && t.kind == onPick: // the second click of a double one would hit the next list
		m.pick(t.row)
	}
}

// pickerMachine is the button with the machine, empty if there is no choice.
func (m *Model) pickerMachine() Rect {
	name := m.pickedOn()
	if name == "" {
		return Rect{}
	}
	box := m.pickerRect()
	x := box.X + 2 + len(pickerOn)
	return Rect{x, box.Y + 1, max(min(m.method.StringWidth(name)+4, box.X+box.Width-2-x), 0), 1}
}

func (m *Model) drawPickerMachine(c *canvas) {
	r := m.pickerMachine()
	if r.Width == 0 {
		return
	}
	c.line(r.X-len(pickerOn), r.Y, len(pickerOn), span{pickerOn, look.Current().Quiet})
	c.line(r.X, r.Y, r.Width, span{" " + m.method.Truncate(m.pickedOn(), max(r.Width-4, 0), "…") + " ▾ ", look.Current().Button})
}

// drawPicker draws the picker over everything else and returns its cursor.
func (m *Model) drawPicker(c *canvas) *tea.Cursor {
	p, box := m.picker, m.pickerRect()
	c.ClearArea(uv.Rect(box.X, box.Y, box.Width, box.Height))
	drawBox(c, box, look.Current().Focus)
	bold := uv.Style{Attrs: uv.AttrBold}
	c.line(box.X+2, box.Y, box.Width-7, span{" New space ", bold})
	c.line(box.X+box.Width-4, box.Y, 3, span{" × ", look.Current().Button})

	m.drawPickerMachine(c)
	in := m.pickerBody()
	x, w := in.X+2, max(in.Width-4, 0)
	path := clean(p.dirs.Path, false)
	if over := m.method.StringWidth(path) - w; over > 0 {
		path = m.method.TruncateLeft(path, over+1, "…")
	}
	c.line(x, in.Y+1, w, span{path, bold})
	text, column := p.filter.shown(m, max(w-2, 1))
	c.line(x, in.Y+2, w, span{"> ", look.Current().Quiet}, span{text: text})
	if text == "" {
		c.line(x+3, in.Y+2, w-3, span{"type to filter", look.Current().Quiet})
	}

	if at := m.pickerRows(); at.Y > in.Y+3 && at.Height > 0 {
		c.rule(Rect{at.X, at.Y - 1, at.Width, 1}, look.Current().Quiet)
	}
	rows := p.rows()
	r := beside(m.pickerRows(), len(rows))
	for i := p.first; i < min(len(rows), p.first+r.Height); i++ {
		m.drawPickRow(c, Rect{r.X, r.Y + i - p.first, r.Width, 1}, rows[i], i == p.at)
	}
	if note := p.note(len(rows)); note != "" && in.Height >= pickerExtra {
		c.line(x, in.Y+in.Height-2, w, span{clean(note, false), look.Current().Quiet})
	}
	if x += 2 + column; x >= m.width || in.Y+2 >= m.height {
		return nil
	}
	return tea.NewCursor(x, in.Y+2)
}

func (p *picker) note(rows int) string {
	switch {
	case p.problem != "":
		return "Not possible: " + p.problem
	case rows == 0 && !p.waiting:
		return "No folder matches"
	case p.dirs.Truncated:
		return "This folder has more folders than are listed"
	}
	return ""
}

func (m *Model) drawPickRow(c *canvas, r Rect, row pickRow, selected bool) {
	style, quiet := uv.Style{}, look.Current().Quiet
	if selected {
		style, quiet = look.Current().OnSelected(style), look.Current().OnSelected(quiet)
	}
	tag := ""
	if row.repo {
		tag = " git"
	}
	room := max(r.Width-2-len(tag), 0)
	label := m.method.Truncate(row.label, room, "…")
	c.line(r.X, r.Y, r.Width, span{" " + m.pad(label, room), style}, span{tag + " ", quiet})
}
