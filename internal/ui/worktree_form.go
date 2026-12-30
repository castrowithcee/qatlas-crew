package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	formWidth = 64
	// formList is how many branches show at once.
	formList = 6
)

// The parts of the form, as the rows of its surfaces. Branches follow formRows.
const (
	formNew = iota
	formExisting
	formBranch
	formFolder
	formCreate
	formCancel
	formRows = 100
)

// The fields the keyboard can be in.
const (
	focusMode = iota
	focusBranch
	focusFolder
	focusCount
)

// createForm asks for the branch and folder of a new worktree.
type createForm struct {
	at          api.GitAt
	existing    bool
	name, path  renaming
	typed       bool // the folder was changed by the user, so it no longer follows the branch
	branches    []string
	pick, first int // in branches
	focus       int
	asked       int // counts questions about the folder, so that a late answer is dropped
	busy        bool
	note        []string
	level       look.Level
	atBranch    bool // the note is about the branch, else about no field
}

func (m *Model) newWorktree(space state.ID) {
	m.chooseRepo(space, func(m *Model, at api.GitAt) {
		f := &createForm{at: at, focus: focusBranch}
		m.show(f)
		f.suggest(m, "")
		f.loadBranches(m)
	})
}

func (f *createForm) branch() string {
	if !f.existing {
		return strings.TrimSpace(f.name.String())
	}
	if f.pick < len(f.branches) {
		return f.branches[f.pick]
	}
	return ""
}

// suggest asks for the folder of a branch, or for both without one.
func (f *createForm) suggest(m *Model, branch string) {
	f.asked++
	n := f.asked
	request(m, api.MethodGitWorktreeSuggest, api.WorktreeSuggest{GitAt: f.at, Branch: branch},
		func(res api.WorktreeSuggestion, err error) {
			if m.pop != f || f.asked != n || err != nil {
				return
			}
			if branch == "" && f.name.String() == "" && !f.existing {
				f.name = field(res.Branch)
			}
			if !f.typed {
				f.path = field(res.Path)
			}
			m.relayout()
		})
}

func field(text string) renaming {
	return newRenaming(clean(text, false))
}

// follow lets the folder follow the branch.
func (f *createForm) follow(m *Model) {
	if b := f.branch(); b != "" && !f.typed {
		f.suggest(m, b)
	}
}

// loadBranches lists the local branches that no worktree has checked out.
func (f *createForm) loadBranches(m *Model) {
	request(m, api.MethodGitWorktrees, f.at, func(trees api.GitWorktrees, err error) {
		if m.pop != f || err != nil {
			return
		}
		request(m, api.MethodGitBranches, api.GitBranchesRead{GitAt: f.at}, func(res api.GitBranches, err error) {
			if m.pop != f || err != nil {
				return
			}
			for _, b := range res.Branches {
				if !b.Remote && !slices.ContainsFunc(trees.Worktrees, func(w api.GitWorktree) bool { return w.Branch == b.Name }) {
					f.branches = append(f.branches, b.Name)
				}
			}
			m.relayout()
		})
	})
}

func (f *createForm) setMode(m *Model, existing bool) {
	if f.existing != existing {
		f.existing, f.note = existing, nil
		f.follow(m)
		m.relayout()
	}
}

// reveal brings the chosen branch back into view and reports whether it was out of it.
func (f *createForm) reveal(m *Model) bool {
	rows := f.layout(m).list.Height
	if rows == 0 || f.pick >= len(f.branches) || !outOfView(f.pick, f.first, rows) {
		return false
	}
	f.first = max(min(f.first, f.pick), f.pick-rows+1, 0)
	m.relayout()
	return true
}

func (f *createForm) choose(m *Model, i int) {
	f.pick, f.note = max(min(i, len(f.branches)-1), 0), nil
	f.first = max(min(f.first, f.pick), f.pick-formList+1, 0)
	f.follow(m)
	m.relayout()
}

func (f *createForm) create(m *Model) {
	branch := f.branch()
	switch {
	case f.busy:
		return
	case branch == "":
		f.say(look.LevelWarning, true, "A branch is needed. Type a name or choose an existing one.")
		m.relayout()
		return
	}
	if f.existing && f.reveal(m) {
		return
	}
	m.closeFiles()
	f.busy = true
	f.say(look.LevelHint, false, "Creating the worktree...")
	m.relayout()
	req := api.WorktreeCreate{GitAt: f.at, Branch: branch, New: !f.existing, Path: strings.TrimSpace(f.path.String()), Focus: true}
	request(m, api.MethodGitWorktreeCreate, req, func(res api.WorktreeOpened, err error) { f.created(m, res, err) })
}

func (f *createForm) created(m *Model, res api.WorktreeOpened, err error) {
	f.busy = false
	var note []string
	switch {
	case err != nil:
		note = []string{"Could not create the worktree: " + why(err)}
	case res.Status != api.ActionDone:
		note = append(res.Output, res.Hint)
	}
	switch {
	case note == nil:
		if m.pop == f {
			m.closePopup()
		}
	case m.pop == f:
		f.say(look.LevelCritical, false, note...)
		m.relayout()
	case m.free():
		m.inform("Worktree not created", note...)
	}
}

func (f *createForm) say(level look.Level, atBranch bool, note ...string) {
	f.level, f.atBranch, f.note = level, atBranch, note
}

func (f *createForm) gone(m *Model) bool { return m.spaceByID(f.at.Space) == nil }

func (f *createForm) key(m *Model, k tea.Key) {
	switch {
	case k.Code == tea.KeyEscape:
		m.closePopup()
	case f.busy:
	case k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter:
		f.create(m)
	case k.Code == tea.KeyTab:
		by := 1
		if k.Mod&tea.ModShift != 0 {
			by = focusCount - 1
		}
		f.focus = (f.focus + by) % focusCount
		m.relayout()
	default:
		f.edit(m, k)
	}
}

func (f *createForm) edit(m *Model, k tea.Key) {
	switch {
	case f.focus == focusMode:
		switch k.Code {
		case tea.KeyLeft, tea.KeyRight, tea.KeySpace:
			f.setMode(m, !f.existing)
		}
	case f.focus == focusBranch && f.existing:
		if (k.Code == tea.KeyUp || k.Code == tea.KeyKpUp || k.Code == tea.KeyDown || k.Code == tea.KeyKpDown) && f.reveal(m) {
			return
		}
		switch k.Code {
		case tea.KeyUp, tea.KeyKpUp:
			f.choose(m, f.pick-1)
		case tea.KeyDown, tea.KeyKpDown:
			f.choose(m, f.pick+1)
		}
	default:
		f.input(m, func(r *renaming) { r.edit(m, k) })
	}
}

// input changes the field that has the keyboard.
func (f *createForm) input(m *Model, change func(*renaming)) {
	r := &f.name
	if f.focus == focusFolder {
		r = &f.path
	}
	before := r.String()
	change(r)
	if r.String() != before {
		f.note = nil
		if f.focus == focusFolder {
			f.typed = true
		} else {
			f.follow(m)
		}
	}
	m.relayout()
}

func (f *createForm) paste(m *Model, text string) {
	if !f.busy && (f.focus == focusFolder || f.focus == focusBranch && !f.existing) {
		f.input(m, func(r *renaming) { r.Insert(text) })
	}
}

func (f *createForm) gesture(m *Model, t target, g Gesture) {
	switch {
	case t.kind == onItem && !f.busy && f.inField(m, t.row, g):
		m.relayout()
	case g.Kind == WheelStep && !g.Sideways && f.existing && !f.busy:
		f.first = max(min(f.first+g.Steps*wheelRows, len(f.branches)-f.layout(m).list.Height), 0)
		m.relayout()
	case g.Kind != Click:
	case t.kind == onOutside:
		m.closePopup()
	case g.Button == Left && t.kind == onItem && !f.busy:
		f.click(m, t.row)
	}
}

// inField gives a gesture to the field it is in, which gets the keyboard, and reports whether it was one for a field.
func (f *createForm) inField(m *Model, row int, g Gesture) bool {
	in, focus := &f.name, focusBranch
	switch row {
	case formBranch:
	case formFolder:
		in, focus = &f.path, focusFolder
	default:
		return false
	}
	if !m.fieldGesture(in, g) {
		return false
	}
	f.focus = focus
	return true
}

func (f *createForm) click(m *Model, row int) {
	switch {
	case row >= formRows:
		f.focus = focusBranch
		f.choose(m, row-formRows)
	case row == formNew || row == formExisting:
		f.focus = focusMode
		f.setMode(m, row == formExisting)
	case row == formCreate:
		f.create(m)
	case row == formCancel:
		m.closePopup()
	}
	m.relayout()
}

// formLayout is where the parts of the form are.
type formLayout struct {
	windowLayout
	mode, branch, folder Rect
	list                 Rect
	note                 Rect // where the notes are, below their field or above the buttons
	notes                []messageRow
	parts                map[int]Rect
}

func (f *createForm) window() popupWindow {
	return popupWindow{title: "New worktree", width: formWidth, buttons: []windowButton{
		formButton("Create", formCreate, true), formButton("Cancel", formCancel, false),
	}}
}

// formButton confirms or cancels a form. row is its part of the form.
func formButton(label string, row int, main bool) windowButton {
	return windowButton{label: label, surface: "form:" + strconv.Itoa(row), target: target{kind: onItem, row: row}, main: main, cancel: !main}
}

func (f *createForm) layout(m *Model) formLayout {
	w := f.window()
	notes := m.messageRows(f.level, w.room(m), f.note...)
	rows, fields := max(min(len(f.branches), formList), 1), 1
	if !f.existing {
		rows, fields = 0, 2
	}
	w.rows = 2 + rows + fields*fieldRows + len(notes)
	out := formLayout{windowLayout: w.layout(m), notes: notes, parts: map[int]Rect{}}
	in := out.content
	field := fieldHeight(in.Height, w.rows)
	y := in.Y
	line := func(height int) Rect {
		r := Rect{in.X, y, in.Width, max(min(height, in.Y+in.Height-y), 0)}
		y += height
		return r
	}
	out.mode = line(1)
	if f.existing {
		out.list = line(rows)
	} else {
		out.branch = line(field)
	}
	if f.atBranch {
		out.note = line(len(notes))
	}
	line(1) // the label of the folder
	out.folder = line(field)
	if !f.atBranch {
		out.note = line(len(notes))
	}
	part := func(row int, r Rect) {
		if r.Height > 0 && r.Width > 0 {
			out.parts[row] = r
		}
	}
	part(formNew, Rect{out.mode.X + 8, out.mode.Y, min(12, out.mode.Width-8), out.mode.Height})
	part(formExisting, Rect{out.mode.X + 21, out.mode.Y, min(10, out.mode.Width-21), out.mode.Height})
	part(formBranch, out.branch)
	for i := range out.list.Height {
		if f.first+i < len(f.branches) {
			part(formRows+f.first+i, Rect{out.list.X, out.list.Y + i, out.list.Width, 1})
		}
	}
	part(formFolder, out.folder)
	return out
}

func (f *createForm) place(m *Model, add func(Surface, target)) {
	l := f.layout(m)
	l.windowLayout.place(m, add)
	for row, r := range l.parts {
		add(Surface{ID: "form:" + strconv.Itoa(row), Rect: r}, target{kind: onItem, row: row})
	}
}

func (f *createForm) draw(m *Model, c *canvas) *tea.Cursor {
	l := f.layout(m)
	l.windowLayout.draw(m, c)
	choice := func(row int, text string, on bool) {
		style := look.Current().Button
		if on {
			style = look.Current().Selected
			if f.focus == focusMode {
				style.Underline = uv.UnderlineSingle
			}
		}
		if r, ok := l.parts[row]; ok {
			c.line(r.X, r.Y, r.Width, span{text, style})
		}
	}
	if l.mode.Height == 0 {
		return nil
	}
	c.line(l.mode.X, l.mode.Y, l.mode.Width, span{"Branch:", look.Current().Quiet})
	choice(formNew, " new branch ", !f.existing)
	choice(formExisting, " existing ", f.existing)
	var cursor *tea.Cursor
	if f.existing {
		f.drawBranches(m, c, l.list)
	} else {
		cursor = m.drawField(c, l.branch, &f.name, "", f.focus == focusBranch)
	}
	if l.folder.Height > 0 {
		c.line(l.folder.X, l.folder.Y-1, l.folder.Width, span{"Folder:", look.Current().Quiet})
	}
	if at := m.drawField(c, l.folder, &f.path, "", f.focus == focusFolder); at != nil {
		cursor = at
	}
	for i := range l.note.Height {
		m.drawMessageRow(c, l.note.X, l.note.Y+i, l.note.Width, l.notes[i])
	}
	if f.busy {
		return nil
	}
	return cursor
}

func (f *createForm) drawBranches(m *Model, c *canvas, r Rect) {
	if len(f.branches) == 0 {
		c.line(r.X, r.Y, r.Width, span{"No branch is free.", look.Current().Quiet})
		return
	}
	r = beside(r, len(f.branches))
	for i := range r.Height {
		if at := f.first + i; at < len(f.branches) {
			style := uv.Style{}
			if at == f.pick {
				style = look.Current().Selected
			}
			name := m.method.Truncate(clean(f.branches[at], false), max(r.Width-2, 0), "…")
			c.line(r.X, r.Y+i, r.Width, span{" " + m.pad(name, r.Width-2) + " ", style})
		}
	}
}

func (m *Model) openWorktree(space state.ID) {
	m.chooseRepo(space, func(m *Model, at api.GitAt) { m.listWorktrees(at) })
}
