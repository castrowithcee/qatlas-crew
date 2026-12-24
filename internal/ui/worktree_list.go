package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	listWidth  = 70
	listRows   = 12
	listBranch = 24
)

// treeList shows the worktrees of a repository to open one.
type treeList struct {
	at      api.GitAt
	trees   []api.GitWorktree // without the main one
	loading bool
	pick    int
	first   int
	busy    bool
	note    []string
}

func (m *Model) listWorktrees(at api.GitAt) {
	l := &treeList{at: at, loading: true}
	m.show(l)
	request(m, api.MethodGitWorktrees, at, func(res api.GitWorktrees, err error) {
		if m.pop != l {
			return
		}
		l.loading = false
		if err != nil {
			l.note = []string{why(err)}
		}
		l.trees = slices.DeleteFunc(res.Worktrees, func(w api.GitWorktree) bool { return w.Main })
		m.relayout()
	})
}

func (l *treeList) choose(m *Model, i int) {
	l.pick = max(min(i, len(l.trees)-1), 0)
	m.relayout()
}

// open shows the worktree of row i, which the server keeps from being opened
// twice.
func (l *treeList) open(m *Model, i int) {
	if l.busy || i >= len(l.trees) {
		return
	}
	w := l.trees[i]
	if w.Prunable {
		l.note = []string{"The folder of this worktree is gone."}
		m.relayout()
		return
	}
	l.busy, l.note = true, []string{"Opening..."}
	m.relayout()
	req := api.WorktreeOpen{GitAt: l.at, Path: w.Path, Focus: true}
	request(m, api.MethodGitWorktreeOpen, req, func(res api.WorktreeOpened, err error) {
		l.busy = false
		var note []string
		switch {
		case err != nil:
			note = []string{why(err)}
		case res.Status != api.ActionDone:
			note = append(res.Output, res.Hint)
		}
		switch {
		case m.pop != l:
			if note != nil && m.free() {
				m.inform("Worktree not opened", note...)
			}
		case note != nil:
			l.note = note
			m.relayout()
		default:
			m.closePopup()
			m.toTerminal()
		}
	})
}

func (l *treeList) gone(m *Model) bool { return m.spaceByID(l.at.Space) == nil }

func (l *treeList) paste(*Model, string) {}

func (l *treeList) key(m *Model, k tea.Key) {
	switch k.Code {
	case tea.KeyEscape:
		m.closePopup()
	case tea.KeyEnter, tea.KeyKpEnter:
		l.open(m, l.pick)
	case tea.KeyUp, tea.KeyKpUp:
		l.choose(m, l.pick-1)
	case tea.KeyDown, tea.KeyKpDown:
		l.choose(m, l.pick+1)
	case tea.KeyPgUp, tea.KeyKpPgUp:
		_, rows, _ := l.layout(m)
		l.choose(m, l.pick-max(rows.Height, 1))
	case tea.KeyPgDown, tea.KeyKpPgDown:
		_, rows, _ := l.layout(m)
		l.choose(m, l.pick+max(rows.Height, 1))
	}
}

func (l *treeList) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		l.choose(m, l.pick+g.Steps)
	case g.Kind == Click && t.kind == onOutside:
		m.closePopup()
	case g.Kind == Click && g.Button == Left && t.kind == onItem:
		l.choose(m, t.row)
		l.open(m, t.row)
	}
}

// layout also scrolls, because the size of the screen and the notes decide how
// many rows show: the selected one is always among them.
func (l *treeList) layout(m *Model) (box, rows Rect, notes []string) {
	w := max(min(listWidth, m.width), 0)
	note := l.note
	switch {
	case l.loading:
		note = []string{"Reading the worktrees..."}
	case len(l.trees) == 0 && note == nil:
		note = []string{"There is no worktree to open. Create one with New worktree."}
	}
	for _, line := range note {
		notes = append(notes, wrapped(m, clean(line, false), w-4)...)
	}
	n := min(len(l.trees), listRows)
	h := max(min(n+len(notes)+2, m.height), 0)
	box = Rect{(m.width - w) / 2, (m.height - h) / 2, w, h}
	rows = Rect{box.X + 1, box.Y + 1, max(w-2, 0), max(min(n, h-2-len(notes)), 0)}
	shown := max(rows.Height, 1)
	l.first = max(min(l.first, l.pick, len(l.trees)-shown), l.pick-shown+1, 0)
	return box, rows, notes
}

func (l *treeList) place(m *Model, add func(Surface, target)) {
	box, rows, _ := l.layout(m)
	placeFrame(m, box, add)
	for i := range rows.Height {
		if at := l.first + i; at < len(l.trees) {
			add(Surface{ID: "tree:" + strconv.Itoa(at), Rect: Rect{rows.X, rows.Y + i, rows.Width, 1}},
				target{kind: onItem, row: at})
		}
	}
}

func (l *treeList) draw(m *Model, c *canvas) *tea.Cursor {
	box, rows, notes := l.layout(m)
	popupFrame(c, box, "Open worktree")
	narrow := beside(rows, len(l.trees))
	for i := range rows.Height {
		if at := l.first + i; at < len(l.trees) {
			l.drawRow(m, c, Rect{rows.X, rows.Y + i, narrow.Width, 1}, l.trees[at], at == l.pick)
		}
	}
	for i, line := range notes {
		if y := rows.Y + rows.Height + i; y < box.Y+box.Height-1 {
			c.line(box.X+2, y, box.Width-4, span{line, look.Current().Quiet})
		}
	}
	return nil
}

func (l *treeList) drawRow(m *Model, c *canvas, r Rect, w api.GitWorktree, selected bool) {
	style, quiet := uv.Style{}, look.Current().Quiet
	if selected {
		style, quiet = look.Current().OnSelected(style), look.Current().OnSelected(quiet)
	}
	branch := clean(w.Branch, false)
	if w.Detached || branch == "" {
		branch = "(detached)"
	}
	var tags []string
	if w.Group != "" {
		tags = append(tags, "open")
	}
	if w.Prunable {
		tags = append(tags, "folder gone")
	}
	if w.Locked {
		tags = append(tags, "locked")
	}
	tag := ""
	if len(tags) > 0 {
		tag = " " + strings.Join(tags, ", ")
	}
	column := min(listBranch, r.Width/2)
	name := m.pad(m.method.Truncate(branch, column, "…"), column)
	room := max(r.Width-column-3-len(tag), 0)
	path := clean(w.Path, false)
	if over := m.method.StringWidth(path) - room; over > 0 {
		path = m.method.TruncateLeft(path, over+1, "…")
	}
	c.line(r.X, r.Y, r.Width, span{" " + name + " " + m.pad(path, room), style}, span{tag + " ", quiet})
}

// placeFrame adds the surfaces that every framed overlay has.
func placeFrame(m *Model, box Rect, add func(Surface, target)) {
	add(Surface{ID: "outside", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onOutside})
	add(Surface{ID: "popup", Rect: box}, target{kind: onPopup})
	add(Surface{ID: "popupclose", Rect: Rect{box.X + box.Width - 4, box.Y, 3, 1}}, target{kind: onOutside})
}

// popupFrame clears the box and draws its frame and title.
func popupFrame(c *canvas, box Rect, title string) {
	c.ClearArea(uv.Rect(box.X, box.Y, box.Width, box.Height))
	if box.Width < 3 || box.Height < 3 {
		return
	}
	bold := uv.Style{Attrs: uv.AttrBold}
	drawBox(c, box, look.Current().Focus)
	c.line(box.X+2, box.Y, box.Width-7, span{" " + title + " ", bold})
	c.line(box.X+box.Width-4, box.Y, 3, span{" × ", look.Current().Button})
}

func splitLines(s string) []string { return strings.Split(s, "\n") }
