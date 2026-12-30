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
	seen    follower
	busy    bool
	note    []string
	level   look.Level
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
			l.level, l.note = look.LevelCritical, []string{"Could not read the worktrees: " + why(err)}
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
		l.level, l.note = look.LevelWarning, []string{"The folder of this worktree is gone."}
		m.relayout()
		return
	}
	m.closeFiles()
	l.busy, l.level, l.note = true, look.LevelHint, []string{"Opening..."}
	m.relayout()
	req := api.WorktreeOpen{GitAt: l.at, Path: w.Path, Focus: true}
	request(m, api.MethodGitWorktreeOpen, req, func(res api.WorktreeOpened, err error) {
		l.busy = false
		var note []string
		switch {
		case err != nil:
			note = []string{"Could not open the worktree: " + why(err)}
		case res.Status != api.ActionDone:
			note = append(res.Output, res.Hint)
		}
		switch {
		case m.pop != l:
			if note != nil && m.free() {
				m.inform("Worktree not opened", note...)
			}
		case note != nil:
			l.level, l.note = look.LevelCritical, note
			m.relayout()
		default:
			m.closePopup()
		}
	})
}

func (l *treeList) gone(m *Model) bool { return m.spaceByID(l.at.Space) == nil }

func (l *treeList) paste(*Model, string) {}

// reveal brings the selected worktree back into view and reports whether it was out of it.
func (l *treeList) reveal(m *Model) bool {
	_, rows, _ := l.layout(m)
	if len(l.trees) == 0 || rows.Height == 0 || !outOfView(l.pick, l.first, rows.Height) {
		return false
	}
	l.seen = follower{}
	m.relayout()
	return true
}

func (l *treeList) key(m *Model, k tea.Key) {
	if k.Code != tea.KeyEscape && l.reveal(m) {
		return
	}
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
		l.first = max(l.first+g.Steps*wheelRows, 0) // layout holds it back at the end
		m.relayout()
	case g.Kind == Click && t.kind == onOutside:
		m.closePopup()
	case g.Kind == Click && g.Button == Left && t.kind == onItem:
		l.choose(m, t.row)
		l.open(m, t.row)
	}
}

// layout also scrolls, because the size of the screen and the notes decide how
// many rows show: the selected one is always among them.
func (l *treeList) layout(m *Model) (win windowLayout, rows Rect, notes []messageRow) {
	w := popupWindow{title: "Open worktree", width: listWidth}
	note, level := l.note, l.level
	switch {
	case l.loading:
		note, level = []string{"Reading the worktrees..."}, look.LevelHint
	case len(l.trees) == 0 && note == nil:
		note, level = []string{"There is no worktree to open. Create one with New worktree."}, look.LevelHint
	}
	notes = m.messageRows(level, w.room(m), note...)
	n := min(len(l.trees), listRows)
	w.rows = n + len(notes)
	win = w.layout(m)
	in := win.content
	rows = Rect{in.X, in.Y, in.Width, max(min(n, in.Height-len(notes)), 0)}
	shown := max(rows.Height, 1)
	l.first = l.seen.view(l.first, l.pick, shown, len(l.trees))
	return win, rows, notes
}

func (l *treeList) place(m *Model, add func(Surface, target)) {
	win, rows, _ := l.layout(m)
	win.place(m, add)
	for i := range rows.Height {
		if at := l.first + i; at < len(l.trees) {
			add(Surface{ID: "tree:" + strconv.Itoa(at), Rect: Rect{rows.X, rows.Y + i, rows.Width, 1}},
				target{kind: onItem, row: at})
		}
	}
}

func (l *treeList) draw(m *Model, c *canvas) *tea.Cursor {
	win, rows, notes := l.layout(m)
	win.draw(m, c)
	narrow := beside(rows, len(l.trees))
	for i := range rows.Height {
		if at := l.first + i; at < len(l.trees) {
			l.drawRow(m, c, Rect{rows.X, rows.Y + i, narrow.Width, 1}, l.trees[at], at == l.pick)
		}
	}
	for i, line := range notes {
		if y := rows.Y + rows.Height + i; y < win.content.Y+win.content.Height {
			m.drawMessageRow(c, rows.X, y, rows.Width, line)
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
