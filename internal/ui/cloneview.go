package ui

import (
	"strconv"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	cloneWidth = 64
	// cloneOutput is how many rows of what git said show.
	cloneOutput = 6
)

// cloneLayout is where the parts of the clone window are.
type cloneLayout struct {
	windowLayout
	parts    map[int]Rect
	head     []messageRow // the refused login
	said     []string
	quiet    []string
	note     []messageRow
	labels   map[int]Rect
	machines []string // as their buttons say them
	at       Rect     // of the content below the head
}

func (f *cloneForm) window() popupWindow {
	button := func(label string, row int) windowButton {
		return windowButton{label: label, surface: "form:" + strconv.Itoa(row), target: target{kind: onItem, row: row}}
	}
	cancel, last := button("Cancel", cloneCancel), button("Clone", cloneGo)
	cancel.cancel, last.main = true, true
	buttons := []windowButton{cancel, last}
	if f.login {
		last = button("Try again", cloneAgain)
		last.main = true
		buttons = []windowButton{cancel, button("Open terminal", cloneTerminal), last}
	}
	return popupWindow{title: "Clone repository", width: cloneWidth, buttons: buttons}
}

func (f *cloneForm) machineName(m *Model) string {
	if v, ok := m.viewOf(f.machine); ok {
		return clean(machineName(v.Machine), false)
	}
	return "the machine"
}

// layoutLogin is the window after a refused login.
func (f *cloneForm) layoutLogin(m *Model) cloneLayout {
	w := f.window()
	room, name := w.room(m), f.machineName(m)
	out := cloneLayout{head: m.messageRows(look.LevelCritical, room, "Git on "+name+" could not log in")}
	for _, line := range f.output {
		out.said = append(out.said, wrapped(m, clean(line, false), room)...)
	}
	out.said = out.said[max(len(out.said)-cloneOutput, 0):]
	out.quiet = wrapped(m, "Crew uses the login of Git on "+name+" and keeps none of its own. "+
		"Set it up there in a terminal, then try again.", room)
	w.rows = len(out.head) + len(out.said) + len(out.quiet) + 2
	out.windowLayout = w.layout(m)
	out.at = out.content
	return out
}

func (f *cloneForm) layout(m *Model) cloneLayout {
	if f.login {
		return f.layoutLogin(m)
	}
	w := f.window()
	views := m.cloneViews()
	var names []string
	var widths []int
	for _, v := range views {
		name := " " + clean(machineName(v.Machine), false) + " "
		if !f.can(m, v.ID) {
			name = " " + clean(machineName(v.Machine), false) + " (needs update) "
		}
		names, widths = append(names, name), append(widths, m.method.StringWidth(name))
	}
	buttons, rows := flow(widths, 0, 0, max(w.room(m), 1), 1)
	notes := m.messageRows(f.level, w.room(m), f.note)
	w.rows = 4 + rows + 3*fieldRows + len(notes)
	out := cloneLayout{windowLayout: w.layout(m), parts: map[int]Rect{}, labels: map[int]Rect{}, note: notes, machines: names}
	in := out.content
	height, y := fieldHeight(in.Height, w.rows), in.Y
	line := func(h int) Rect {
		r := Rect{in.X, y, in.Width, max(min(h, in.Y+in.Height-y), 0)}
		y += h
		return r
	}
	part := func(row int, r Rect) {
		if r.Height > 0 && r.Width > 0 {
			out.parts[row] = r
		}
	}
	out.labels[cloneAddress] = line(1)
	part(cloneAddress, line(height))
	out.labels[cloneMachine] = line(1)
	at := line(rows)
	for i, b := range buttons {
		if b.Y < at.Height {
			part(cloneMachines+i, Rect{at.X + b.X, at.Y + b.Y, b.Width, 1})
		}
	}
	out.labels[cloneDir] = line(1)
	part(cloneDir, line(height))
	out.labels[cloneName] = line(1)
	part(cloneName, line(height))
	out.at = line(len(notes))
	return out
}

func (f *cloneForm) place(m *Model, add func(Surface, target)) {
	l := f.layout(m)
	l.windowLayout.place(m, add)
	for row, r := range l.parts {
		add(Surface{ID: "form:" + strconv.Itoa(row), Rect: r}, target{kind: onItem, row: row})
	}
}

func (f *cloneForm) draw(m *Model, c *canvas) *tea.Cursor {
	l := f.layout(m)
	l.windowLayout.draw(m, c)
	if f.login {
		f.drawLogin(m, c, l)
		return nil
	}
	quiet := look.Current().Quiet
	for row, text := range map[int]string{cloneAddress: "Address", cloneMachine: "On machine, with its Git login",
		cloneDir: "Into folder", cloneName: "Name"} {
		if r := l.labels[row]; r.Height > 0 {
			c.line(r.X, r.Y, r.Width, span{text, quiet})
		}
	}
	for i, v := range m.cloneViews() {
		r, ok := l.parts[cloneMachines+i]
		if !ok {
			continue
		}
		style := look.Current().Button
		switch {
		case !f.can(m, v.ID):
			style = quiet
		case v.ID == f.machine:
			style = look.Current().Selected
			if f.focus == cloneMachine {
				style.Underline = uv.UnderlineSingle
			}
		}
		c.line(r.X, r.Y, r.Width, span{l.machines[i], style})
	}
	var cursor *tea.Cursor
	for row, in := range map[int]*renaming{cloneAddress: &f.address, cloneDir: &f.dir, cloneName: &f.name} {
		hint := ""
		if row == cloneAddress {
			hint = "https://github.com/you/project"
		}
		if at := m.drawField(c, l.parts[row], in, hint, f.focus == row); at != nil {
			cursor = at
		}
	}
	for i := range min(l.at.Height, len(l.note)) {
		m.drawMessageRow(c, l.at.X, l.at.Y+i, l.at.Width, l.note[i])
	}
	if f.busy {
		return nil
	}
	return cursor
}

func (f *cloneForm) drawLogin(m *Model, c *canvas, l cloneLayout) {
	y, end := l.at.Y, l.at.Y+l.at.Height
	for _, row := range l.head {
		if y < end {
			m.drawMessageRow(c, l.at.X, y, l.at.Width, row)
			y++
		}
	}
	text := func(lines []string, style uv.Style) {
		y++
		for _, line := range lines {
			if y < end {
				c.line(l.at.X, y, l.at.Width, span{line, style})
				y++
			}
		}
	}
	text(l.said, uv.Style{})
	text(l.quiet, look.Current().Quiet)
}
