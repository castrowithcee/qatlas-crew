package files

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// title adds the end of a path, which says more than its start.
func (a *Area) title(g *page, path string) {
	path = tui.Escape(path)
	for lipgloss.Width(path) > g.width && path != "" {
		path = string([]rune(path)[1:])
	}
	g.lines = append(g.lines, a.styles.Render(tui.StyleTitle, path))
}

func (a *Area) viewEdit(g *page, b *buffer, focused bool) {
	a.title(g, b.path)
	if b.owner != "" {
		g.text(a.styles, tui.StyleWarn, "Belongs to "+b.owner+".")
	}
	if b.sudo {
		g.text(a.styles, tui.StyleWarn, "Only sudo can read it, no draft is kept.")
	}
	if b.conflictButtons() != nil {
		what := "Changed on disk."
		if b.gone {
			what = "Deleted on disk."
		}
		g.text(a.styles, tui.StyleWarn, what)
	}
	if b.note != "" {
		style := tui.StyleHint
		if b.failed {
			style = tui.StyleWarn
		}
		g.text(a.styles, style, b.note)
	}
	if b.compare != nil {
		a.viewCompare(g, b.compare)
		return
	}
	b.editor.SetFocused(focused)
	view, targets := b.editor.View(a.styles, g.width, g.room())
	g.body(look.Restyle(view, targets), targets)
}

func (a *Area) editKey(b *buffer, msg tea.KeyPressMsg) {
	back := a.keys.Is(msg, tui.ActionBack, tui.InputNavigation)
	offered := func(e look.Action) bool { return e.Key == msg.String() }
	switch {
	case slices.ContainsFunc(b.conflictButtons(), offered):
		a.resolve(b, msg.String())
	case b.compare != nil:
		a.compareKey(b, msg, back)
	case msg.Code == 's' && msg.Mod == tea.ModCtrl:
		a.save(b, false)
	default:
		res, handled, paste := look.EditorKey(b.editor, msg)
		switch {
		case paste:
			a.host.Paste()
		case handled:
			a.editResult(b, res)
		case back:
			a.close(b)
		}
	}
}

func (a *Area) editPaste(b *buffer, text string) {
	if b.compare == nil {
		res, _ := b.editor.Paste(text)
		a.editResult(b, res)
	}
}

// resolve does what a key of a conflict says.
func (a *Area) resolve(b *buffer, key string) {
	switch key {
	case barCompare:
		a.answer(conflictMsg{b, doCompare, b.version()})
	case barOverwrite:
		b.closeAfter = false
		a.answer(conflictMsg{b, doOverwrite, b.version()})
	case barReload:
		a.askLoss(b, "Load file?", "Load file", doReload)
	case barCreate:
		a.answer(conflictMsg{b, doCreate, ""})
	case barDiscard:
		a.askLoss(b, "Discard changes?", "Discard", doDiscard)
	}
}

// askLoss asks before a single click gives up what was typed.
func (a *Area) askLoss(b *buffer, title, label, what string) {
	if !b.dirty() {
		a.answer(conflictMsg{b, what, b.version()})
		return
	}
	a.host.Ask(ui.Question{
		Title: title, Lines: []string{"Your changes to " + b.path + " will be lost."},
		Choices: []ui.Choice{a.conflictChoice(b, label, what), {Label: "Cancel"}},
	})
}

func mouseAt(g ui.Gesture, x, y int) tea.Mouse {
	m := tea.Mouse{Button: tea.MouseLeft, X: x, Y: y}
	if g.Mods&api.ModShift != 0 {
		m.Mod = tea.ModShift
	}
	return m
}

// editClick takes a click: the text first, then the row of the editor.
func (a *Area) editClick(b *buffer, g ui.Gesture) {
	m := tui.NewMouseMap(a.targets, true, nil)
	click := tea.MouseClickMsg(mouseAt(g, g.LX, g.LY))
	r := m.Handle(click)
	if b.compare != nil {
		return
	}
	if b.editor.Mouse(m, click) {
		b.editor.Mouse(m, tea.MouseReleaseMsg(click))
		return
	}
	res, _ := b.editor.Click(r)
	a.editResult(b, res)
}

// drag selects text.
func (a *Area) drag(b *buffer, g ui.Gesture) {
	if b.compare != nil || g.Button != ui.Left {
		return
	}
	m := tui.NewMouseMap(a.targets, true, nil)
	move := tea.MouseMotionMsg(mouseAt(g, g.LX, g.LY))
	switch g.Kind {
	case ui.DragStart:
		start := mouseAt(g, g.StartX-(g.X-g.LX), g.StartY-(g.Y-g.LY))
		b.editor.Mouse(m, tea.MouseClickMsg(start))
		b.editor.Mouse(m, move)
	case ui.DragMove:
		b.editor.Mouse(m, move)
	case ui.DragEnd:
		b.editor.Mouse(m, move)
		b.editor.Mouse(m, tea.MouseReleaseMsg(move))
	case ui.DragCancel:
		b.editor.Mouse(m, tea.MouseReleaseMsg(move))
	}
}
