package ui

import (
	"cmp"
	"errors"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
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
)

// picker asks for the folder of a new space. The folders are those of the
// server's machine.
type picker struct {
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
	m.picker = &picker{}
	m.pickFrom(m.client.Pane(m.client.Focused()).Dir)
	m.relayout()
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
	m.client.ListDirs(path, func(dirs api.Dirs, err error) {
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

// pickerRows is the room for rows.
func pickerRows(box Rect) Rect {
	rule := len(look.Divider(box.Width)) // below the filter
	return Rect{box.X + 1, box.Y + 3 + rule, max(box.Width-2, 0), max(box.Height-pickerExtra-rule, 0)}
}

// selectRow moves the selection and keeps it in view.
func (m *Model) selectRow(i int) {
	p, room := m.picker, pickerRows(m.pickerRect()).Height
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
	m.closePicker()
	m.toTerminal()
	m.newSpaceIn(rows[i].path)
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
	page := max(pickerRows(m.pickerRect()).Height-1, 1)
	switch k.Code {
	case tea.KeyEscape:
		m.closePicker()
	case tea.KeyEnter, tea.KeyKpEnter:
		m.pick(p.at)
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
	r := pickerRows(box)
	for i := m.picker.first; i < min(len(m.picker.rows()), m.picker.first+r.Height); i++ {
		at := Rect{r.X, r.Y + i - m.picker.first, r.Width, 1}
		add(Surface{ID: "pick:" + strconv.Itoa(i), Rect: at}, target{kind: onPick, row: i})
	}
	add(Surface{ID: "pickclose", Rect: Rect{box.X + box.Width - 4, box.Y, 3, 1}}, target{kind: onAway})
}

func (m *Model) pickerGesture(t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways && t.kind != onAway:
		m.selectRow(m.picker.at + g.Steps)
	case g.Kind == Click && t.kind == onAway:
		m.closePicker()
	case g.Kind == Click && g.Button == Left && t.kind == onPick: // the second click of a double one would hit the next list
		m.pick(t.row)
	}
}

// drawPicker draws the picker over everything else and returns its cursor.
func (m *Model) drawPicker(c *canvas) *tea.Cursor {
	p, box := m.picker, m.pickerRect()
	c.ClearArea(uv.Rect(box.X, box.Y, box.Width, box.Height))
	drawBox(c, box, look.Current().Focus)
	bold := uv.Style{Attrs: uv.AttrBold}
	c.line(box.X+2, box.Y, box.Width-7, span{" New space ", bold})
	c.line(box.X+box.Width-4, box.Y, 3, span{" × ", look.Current().Button})

	x, w := box.X+2, max(box.Width-4, 0)
	path := clean(p.dirs.Path, false)
	if over := m.method.StringWidth(path) - w; over > 0 {
		path = m.method.TruncateLeft(path, over+1, "…")
	}
	c.line(x, box.Y+1, w, span{path, bold})
	text, column := p.filter.shown(m, max(w-2, 1))
	c.line(x, box.Y+2, w, span{"> ", look.Current().Quiet}, span{text: text})
	if text == "" {
		c.line(x+3, box.Y+2, w-3, span{"type to filter", look.Current().Quiet})
	}

	if at := pickerRows(box); at.Y > box.Y+3 && at.Height > 0 {
		c.rule(Rect{at.X, at.Y - 1, at.Width, 1}, look.Current().Quiet)
	}
	rows := p.rows()
	r := beside(pickerRows(box), len(rows))
	for i := p.first; i < min(len(rows), p.first+r.Height); i++ {
		m.drawPickRow(c, Rect{r.X, r.Y + i - p.first, r.Width, 1}, rows[i], i == p.at)
	}
	if note := p.note(len(rows)); note != "" && box.Height >= pickerExtra {
		c.line(x, box.Y+box.Height-2, w, span{clean(note, false), look.Current().Quiet})
	}
	if x += 2 + column; x >= m.width || box.Y+2 >= m.height {
		return nil
	}
	return tea.NewCursor(x, box.Y+2)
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
