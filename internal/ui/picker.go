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
	pickerWidth    = 60
	pickerHeight   = 20
	pickerOn       = "On machine "
	actPickMachine = "machine"
	actPickClone   = "clone"
)

// picker asks for the folder of a new space, and for its machine if several are
// connected, or for the one of another machine that send goes to. The folders are
// those of that machine.
type picker struct {
	machine string // its id
	dirs    api.Dirs
	waiting bool // for the answer to the last question
	problem string
	filter  renaming
	at      int // the selected row
	first   int // the first one that shows
	asked   int // counts questions, so that a late answer is dropped
	send    *sending
	files   []api.FileEntry // of the folder, while a file is looked for
}

type pickKind int

const (
	pickHere pickKind = iota
	pickUp
	pickInto
	pickFile // the file to compare with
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

// pickable are the machines the picker offers.
func (m *Model) pickable() []*machineView {
	return slices.DeleteFunc(m.views(), func(v *machineView) bool {
		return v.State != machines.Connected || m.picker != nil && m.picker.send.sends() && v.ID == machines.Own
	})
}

// pickOn shows the folders of another machine.
func (m *Model) pickOn(v *machineView) {
	m.picker.machine, m.picker.dirs = v.ID, api.Dirs{}
	dir := v.c.Pane(v.c.Focused()).Dir
	if s := m.picker.send; s != nil && s.start != "" {
		dir = s.start
	}
	m.pickFrom(dir)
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
		entries = append(entries, entry{label: machineName(v.Machine), run: func(m *Model) { m.pickOn(v) }})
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
	p.waiting, p.problem, p.filter, p.at, p.first, p.files = true, "", renaming{}, 0, 0, nil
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
			if p.seeksFile() && dirs.Path != api.DirDrives {
				p.waiting = true
				m.pickFiles(v, n, 0)
			}
		case p.dirs.Path == "" && path != "":
			m.pickFrom("")
		case errors.As(err, &refused):
			p.problem = refused.Message
		default:
			p.problem = err.Error()
		}
	})
}

// canPick reports that a folder shows, not the list of drives on Windows.
func (p *picker) canPick() bool {
	drives := p.dirs.Path == api.DirDrives && len(p.dirs.Dirs) > 0 && !strings.HasPrefix(p.dirs.Dirs[0].Path, "/")
	return p.dirs.Path != "" && !drives
}

func (p *picker) rows() []pickRow {
	if p.waiting || p.dirs.Path == "" {
		return nil
	}
	var out []pickRow
	filter := strings.ToLower(p.filter.String())
	if filter == "" {
		if p.canPick() && !p.seeksFile() {
			label := "Open this folder"
			switch {
			case p.send.sends():
				label = "Send into this folder"
			case p.send != nil:
				label = "Compare with this folder"
			}
			out = append(out, pickRow{pickHere, label, p.dirs.Path, p.dirs.Repo})
		}
		if p.dirs.Parent != "" {
			out = append(out, pickRow{pickUp, "..", p.dirs.Parent, false})
		}
	}
	for _, d := range p.dirs.Dirs {
		if strings.Contains(strings.ToLower(d.Name), filter) {
			name := clean(d.Name, false)
			if p.seeksFile() {
				name += "/"
			}
			out = append(out, pickRow{pickInto, name, d.Path, d.Repo})
		}
	}
	for _, f := range p.files {
		if strings.Contains(strings.ToLower(f.Name), filter) {
			out = append(out, pickRow{pickFile, clean(f.Name, false), f.Name, false})
		}
	}
	return out
}

// pickerLayout is where the parts of the picker are.
type pickerLayout struct {
	windowLayout
	machine, path, filter, rows, note Rect
}

// pickerLayout has a line for the machine only if there is a choice.
func (m *Model) pickerLayout() pickerLayout {
	title := "New space"
	if m.picker.send != nil {
		title = m.picker.send.title()
	}
	l := pickerLayout{windowLayout: popupWindow{title: title, width: pickerWidth, height: pickerHeight, buttons: m.picker.buttons(),
		manage: m.picker.manage()}.layout(m)}
	in := l.content
	line := func(height int) Rect {
		r := Rect{in.X, in.Y, in.Width, min(height, in.Height)}
		in.Y, in.Height = in.Y+r.Height, in.Height-r.Height
		return r
	}
	if name := m.pickedOn(); name != "" {
		at := line(1)
		x := at.X + len(m.picker.label())
		l.machine = Rect{x, at.Y, max(min(m.method.StringWidth(name)+4, at.X+at.Width-x), 0), at.Height}
	}
	l.path = line(1)
	l.filter = line(look.SearchRows(in.Height))
	l.rows = Rect{in.X, in.Y, in.Width, max(in.Height-1, 0)}
	l.note = Rect{in.X, in.Y + l.rows.Height, in.Width, in.Height - l.rows.Height}
	return l
}

func (p *picker) label() string {
	if p.send.sends() {
		return pickerTo
	}
	return pickerOn
}

func (m *Model) pickerRows() Rect { return m.pickerLayout().rows }

// selectRow moves the selection and keeps it in view.
func (m *Model) selectRow(i int) {
	p, room := m.picker, m.pickerRows().Height
	p.at = max(min(i, len(p.rows())-1), 0)
	p.first = max(min(p.first, p.at), p.at-room+1, 0)
	m.relayout()
}

// revealRow brings the selected folder back into view and reports whether it was out of it.
func (m *Model) revealRow() bool {
	p := m.picker
	if len(p.rows()) == 0 || !outOfView(p.at, p.first, m.pickerRows().Height) {
		return false
	}
	m.selectRow(p.at)
	return true
}

func (m *Model) pick(i int) {
	rows := m.picker.rows()
	if i >= len(rows) {
		return
	}
	switch row := rows[i]; row.kind {
	case pickHere:
	case pickFile:
		m.pickedFile(row.path)
		return
	default:
		m.pickFrom(row.path)
		return
	}
	on, path := m.picker.machine, rows[i].path
	if v, ok := m.viewOf(on); !ok || v.State != machines.Connected {
		m.picker.problem = "the machine is not connected"
		m.relayout()
		return
	}
	if m.picker.send != nil {
		m.sendInto(on, path)
		return
	}
	m.closePicker()
	m.onMachine(on, destination{}, func(m *Model) {
		m.newSpaceIn(path)
	})
}

// newSpaceIn creates a space in dir, asking for its name first if the settings say so. The name of the folder is
// filled in and selected, and it is also what an empty name gets. Left like that, the space follows its folder.
func (m *Model) newSpaceIn(dir string) {
	folder := client.SpaceName(dir)
	create := func(m *Model, name string) {
		m.closeFiles()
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
	case tea.KeyEnter, tea.KeyKpEnter, tea.KeyUp, tea.KeyKpUp, tea.KeyDown, tea.KeyKpDown,
		tea.KeyPgUp, tea.KeyKpPgUp, tea.KeyPgDown, tea.KeyKpPgDown:
		if m.revealRow() {
			return
		}
	}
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
		p.filter.edit(m, k)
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
	l := m.pickerLayout()
	add(Surface{ID: "away", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onAway})
	add(Surface{ID: "picker", Rect: l.box}, target{kind: onPicker})
	add(Surface{ID: "pickfilter", Rect: l.filter}, target{kind: onPicker, action: actField})
	r := l.rows
	for i := m.picker.first; i < min(len(m.picker.rows()), m.picker.first+r.Height); i++ {
		at := Rect{r.X, r.Y + i - m.picker.first, r.Width, 1}
		add(Surface{ID: "pick:" + strconv.Itoa(i), Rect: at}, target{kind: onPick, row: i})
	}
	if r := l.machine; r.Width > 0 {
		add(Surface{ID: "pickmachine", Rect: r}, target{kind: onPicker, action: actPickMachine})
	}
	add(Surface{ID: "pickclose", Rect: l.close}, target{kind: onAway})
	for i, b := range l.manage {
		add(Surface{ID: b.surface, Rect: l.manageAt[i]}, b.tipped())
	}
	for i, b := range l.buttons {
		add(Surface{ID: b.surface, Rect: l.buttonsAt[i]}, b.tipped())
	}
}

func (m *Model) pickerGesture(t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways && t.kind != onAway:
		p := m.picker
		p.first = max(min(p.first+g.Steps*wheelRows, len(p.rows())-m.pickerRows().Height), 0)
		m.relayout()
	case t.action == actField && m.searchBoxGesture(&m.picker.filter.Line, m.pickerLayout().filter, g):
		m.relayout()
	case t.action != "":
		if clicked(g) {
			m.pickerPress(t.action, g)
		}
	case g.Kind == Click && t.kind == onAway:
		m.closePicker()
	case g.Kind == Click && g.Button == Left && t.kind == onPick: // the second click of a double one would hit the next list
		m.pick(t.row)
	}
}

// pickerPress is a click on the machine or on a button.
func (m *Model) pickerPress(action string, g Gesture) {
	switch p := m.picker; {
	case action == actPickMachine:
		m.pickMachine(g.X, g.Y+1)
	case action == actPickSend && !p.waiting && p.seeksFile():
		m.pick(p.at)
	case action == actPickClone:
		m.closePicker()
		m.openClone(p.machine, "")
	case action == actPickSend && !p.waiting && p.canPick():
		m.sendInto(p.machine, p.dirs.Path)
	}
}

// drawPicker draws the picker over everything else and returns its cursor.
func (m *Model) drawPicker(c *canvas) *tea.Cursor {
	p, l := m.picker, m.pickerLayout()
	l.draw(m, c)
	if r := l.machine; r.Width > 0 && r.Height > 0 {
		label := p.label()
		c.line(r.X-len(label), r.Y, len(label), span{label, look.Current().Quiet})
		c.line(r.X, r.Y, r.Width, span{" " + m.method.Truncate(m.pickedOn(), max(r.Width-4, 0), "…") + " ▾ ", look.Current().Button})
	}
	path := clean(p.dirs.Path, false)
	if over := m.method.StringWidth(path) - l.path.Width; over > 0 {
		path = m.method.TruncateLeft(path, over+1, "…")
	}
	if l.path.Height > 0 {
		c.line(l.path.X, l.path.Y, l.path.Width, span{path, uv.Style{Attrs: uv.AttrBold}})
	}
	rows := p.rows()
	r := beside(l.rows, len(rows))
	for i := p.first; i < min(len(rows), p.first+r.Height); i++ {
		m.drawPickRow(c, Rect{r.X, r.Y + i - p.first, r.Width, 1}, rows[i], i == p.at)
	}
	if said := p.note(len(rows)); l.note.Height > 0 {
		if note := m.messageRows(said.level, l.note.Width, said.text); len(note) > 0 {
			m.drawMessageRow(c, l.note.X, l.note.Y, l.note.Width, note[0])
		}
	}
	return m.drawSearchBox(c, l.filter, &p.filter.Line, "type to filter", true)
}

func (p *picker) note(rows int) formMessage {
	switch {
	case p.problem != "":
		return formMessage{look.LevelCritical, "Not possible: " + p.problem}
	case rows == 0 && !p.waiting && p.seeksFile():
		return formMessage{look.LevelHint, "Nothing matches"}
	case rows == 0 && !p.waiting:
		return formMessage{look.LevelHint, "No folder matches"}
	case p.dirs.Truncated:
		return formMessage{look.LevelHint, "This folder has more folders than are listed"}
	}
	return formMessage{}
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
