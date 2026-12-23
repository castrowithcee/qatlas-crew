package ui

import (
	"slices"
	"strconv"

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
		return trimmed(f.name.text)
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
			if branch == "" && len(f.name.text) == 0 && !f.existing {
				f.name = field(res.Branch)
			}
			if !f.typed {
				f.path = field(res.Path)
			}
			m.relayout()
		})
}

func field(text string) renaming {
	r := []rune(clean(text, false))
	return renaming{text: r, pos: len(r)}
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

func (f *createForm) choose(m *Model, i int) {
	f.pick = max(min(i, len(f.branches)-1), 0)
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
		f.note = []string{"A branch is needed."}
		m.relayout()
		return
	}
	f.busy, f.note = true, []string{"Creating the worktree..."}
	m.relayout()
	req := api.WorktreeCreate{GitAt: f.at, Branch: branch, New: !f.existing, Path: trimmed(f.path.text), Focus: true}
	request(m, api.MethodGitWorktreeCreate, req, func(res api.WorktreeOpened, err error) { f.created(m, res, err) })
}

func (f *createForm) created(m *Model, res api.WorktreeOpened, err error) {
	f.busy = false
	var note []string
	switch {
	case err != nil:
		note = []string{why(err)}
	case res.Status != api.ActionDone:
		note = append(res.Output, res.Hint)
	}
	switch {
	case note == nil:
		if m.pop == f {
			m.closePopup()
			m.toTerminal()
		}
	case m.pop == f:
		f.note = note
		m.relayout()
	case m.free():
		m.inform("Worktree not created", note...)
	}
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
		switch k.Code {
		case tea.KeyUp, tea.KeyKpUp:
			f.choose(m, f.pick-1)
		case tea.KeyDown, tea.KeyKpDown:
			f.choose(m, f.pick+1)
		}
	default:
		f.input(m, func(r *renaming) { r.edit(k) })
	}
}

// input changes the field that has the keyboard.
func (f *createForm) input(m *Model, change func(*renaming)) {
	r := &f.name
	if f.focus == focusFolder {
		r = &f.path
	}
	before := string(r.text)
	change(r)
	if string(r.text) != before {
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
		f.input(m, func(r *renaming) { r.insert(text) })
	}
}

func (f *createForm) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways && f.existing && !f.busy:
		f.choose(m, f.pick+g.Steps)
	case g.Kind != Click:
	case t.kind == onOutside:
		m.closePopup()
	case g.Button == Left && t.kind == onItem && !f.busy:
		f.click(m, t.row)
	}
}

func (f *createForm) click(m *Model, row int) {
	switch {
	case row >= formRows:
		f.focus = focusBranch
		f.choose(m, row-formRows)
	case row == formNew || row == formExisting:
		f.focus = focusMode
		f.setMode(m, row == formExisting)
	case row == formBranch:
		f.focus = focusBranch
	case row == formFolder:
		f.focus = focusFolder
	case row == formCreate:
		f.create(m)
	case row == formCancel:
		m.closePopup()
	}
	m.relayout()
}

// formLayout is where the parts of the form are.
type formLayout struct {
	box                  Rect
	mode, branch, folder Rect
	list                 Rect
	note                 Rect
	notes                []string
	parts                map[int]Rect
}

func (f *createForm) layout(m *Model) formLayout {
	w := max(min(formWidth, m.width), 0)
	var notes []string
	for _, line := range f.note {
		notes = append(notes, wrapped(m, clean(line, false), w-4)...)
	}
	rows := 1
	if f.existing {
		rows = max(min(len(f.branches), formList), 1)
	}
	h := max(min(rows+len(notes)+8, m.height), 0)
	box := Rect{(m.width - w) / 2, (m.height - h) / 2, w, h}
	x, width, y := box.X+2, max(w-4, 0), box.Y+1
	out := formLayout{box: box, notes: notes, parts: map[int]Rect{}}
	line := func(height int) Rect {
		r := Rect{x, y, width, max(min(height, box.Y+box.Height-1-y), 0)}
		y += height
		return r
	}
	out.mode = line(1)
	if f.existing {
		out.list = line(rows)
	} else {
		out.branch = line(1)
	}
	line(1) // the label of the folder
	out.folder = line(1)
	out.note = line(len(notes))
	line(1)
	buttons := line(1)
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
	part(formCreate, Rect{buttons.X, buttons.Y, min(8, buttons.Width), buttons.Height})
	part(formCancel, Rect{buttons.X + 10, buttons.Y, min(8, buttons.Width-10), buttons.Height})
	return out
}

func wrapped(m *Model, text string, width int) []string {
	return splitLines(m.method.Wrap(text, max(width, 1), ""))
}

func (f *createForm) place(m *Model, add func(Surface, target)) {
	l := f.layout(m)
	placeFrame(m, l.box, add)
	for row, r := range l.parts {
		add(Surface{ID: "form:" + strconv.Itoa(row), Rect: r}, target{kind: onItem, row: row})
	}
}

func (f *createForm) draw(m *Model, c *canvas) *tea.Cursor {
	l := f.layout(m)
	popupFrame(c, l.box, "New worktree")
	choice := func(row int, text string, on bool) {
		style := uv.Style{Attrs: uv.AttrBold}
		if on {
			style = look.Current().ButtonAccent
			if f.focus != focusMode {
				style = uv.Style{Attrs: uv.AttrBold | uv.AttrReverse}
			}
		}
		if r, ok := l.parts[row]; ok {
			c.line(r.X, r.Y, r.Width, span{text, style})
		}
	}
	c.line(l.mode.X, l.mode.Y, l.mode.Width, span{"Branch:", look.Current().Quiet})
	choice(formNew, " new branch ", !f.existing)
	choice(formExisting, " existing ", f.existing)
	var cursor *tea.Cursor
	if f.existing {
		f.drawBranches(m, c, l.list)
	} else {
		cursor = f.drawField(m, c, l.branch, &f.name, focusBranch)
	}
	c.line(l.box.X+2, l.folder.Y-1, l.box.Width-4, span{"Folder:", look.Current().Quiet})
	if at := f.drawField(m, c, l.folder, &f.path, focusFolder); at != nil {
		cursor = at
	}
	for i := range l.note.Height {
		c.line(l.note.X, l.note.Y+i, l.note.Width, span{text: l.notes[i]})
	}
	for _, b := range []struct {
		row   int
		label string
	}{{formCreate, " Create "}, {formCancel, " Cancel "}} {
		style := uv.Style{Attrs: uv.AttrBold}
		if b.row == formCreate {
			style = look.Current().ButtonAccent
		}
		if r, ok := l.parts[b.row]; ok {
			c.line(r.X, r.Y, r.Width, span{b.label, style})
		}
	}
	return cursor
}

func (f *createForm) drawBranches(m *Model, c *canvas, r Rect) {
	if len(f.branches) == 0 {
		c.line(r.X, r.Y, r.Width, span{"No branch is free.", look.Current().Quiet})
		return
	}
	for i := range r.Height {
		if at := f.first + i; at < len(f.branches) {
			style := uv.Style{}
			if at == f.pick {
				style = look.Current().ButtonAccent
			}
			name := m.method.Truncate(clean(f.branches[at], false), max(r.Width-2, 0), "…")
			c.line(r.X, r.Y+i, r.Width, span{" " + m.pad(name, r.Width-2) + " ", style})
		}
	}
}

// drawField draws an input and returns its cursor if it has the keyboard.
func (f *createForm) drawField(m *Model, c *canvas, r Rect, in *renaming, focus int) *tea.Cursor {
	if r.Height == 0 || r.Width < 3 {
		return nil
	}
	text, column := in.shown(m, r.Width-2)
	style := look.Current().Quiet
	if f.focus == focus {
		style = look.Current().Accent
	}
	c.line(r.X, r.Y, r.Width, span{"> ", style}, span{text: text})
	if x := r.X + 2 + column; f.focus == focus && !f.busy && x < m.width {
		return tea.NewCursor(x, r.Y)
	}
	return nil
}

func (m *Model) openWorktree(space state.ID) {
	m.chooseRepo(space, func(m *Model, at api.GitAt) { m.listWorktrees(at) })
}
