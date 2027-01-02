package files

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

func (f *File) viewEdit(g *page, b *buffer, focused bool) {
	if b.owner != "" {
		g.text(f.styles, tui.StyleWarn, "Belongs to "+b.owner+".")
	}
	if b.sudo {
		g.text(f.styles, tui.StyleWarn, "Only sudo can read it, no draft is kept.")
	}
	if b.conflictButtons() != nil {
		what := "Changed on disk."
		if b.gone {
			what = "No longer there: deleted, moved or renamed."
		}
		g.text(f.styles, tui.StyleWarn, what)
	}
	if m := f.moving(); m != nil {
		g.text(f.styles, tui.StyleHint, m.line())
	} else if b.note != "" {
		style := tui.StyleHint
		if b.failed {
			style = tui.StyleWarn
		}
		g.text(f.styles, style, b.note)
	}
	if b.compare != nil {
		f.viewCompare(g, b.compare)
		return
	}
	f.colorNote(g, b.editor.HighlightError())
	b.editor.SetFocused(focused)
	view, targets := b.editor.View(f.iconStyles(), g.width, g.room())
	g.body(look.Restyle(view, targets), targets)
}

func (f *File) editKey(b *buffer, msg tea.KeyPressMsg) {
	back := f.keys.Is(msg, tui.ActionBack, tui.InputNavigation)
	offered := func(e look.Action) bool { return e.Key == msg.String() }
	switch {
	case slices.ContainsFunc(b.conflictButtons(), offered):
		f.resolve(b, msg.String())
	case b.compare != nil:
		f.compareKey(b, msg, back)
	case msg.Code == 's' && msg.Mod == tea.ModCtrl:
		f.save(b, false)
	default:
		res, handled := b.editor.Update(msg)
		switch {
		case handled:
			f.editResult(b, res)
		case back && !f.stopMoving():
			f.close(b)
		}
	}
}

func (f *File) editGesture(b *buffer, g ui.Gesture) {
	switch {
	case b.compare == nil && (g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right):
		f.textMenu(b, g.LX, g.LY)
	case g.Kind == ui.WheelStep && b.compare != nil:
		b.compare.sideways(g.Steps)
	case (g.Kind == ui.Click || g.Kind == ui.DoubleClick) && g.Button == ui.Left:
		f.editClick(b, g)
	default:
		f.drag(b, g)
	}
}

func (f *File) editPaste(b *buffer, text string) {
	if b.compare == nil {
		res, _ := b.editor.Paste(text)
		f.editResult(b, res)
	}
}

// resolve does what a key of a conflict says.
func (f *File) resolve(b *buffer, key string) {
	switch key {
	case barCompare:
		f.answer(conflictMsg{b, doCompare, b.version()})
	case barOverwrite:
		b.closeAfter = false
		f.answer(conflictMsg{b, doOverwrite, b.version()})
	case barReload:
		f.askLoss(b, "Load file?", "Load file", doReload)
	case barCreate:
		f.answer(conflictMsg{b, doCreate, ""})
	case barDiscard:
		f.askLoss(b, "Discard changes?", "Discard", doDiscard)
	}
}

// askLoss asks before a single click gives up what was typed.
func (f *File) askLoss(b *buffer, title, label, what string) {
	if !b.dirty() {
		f.answer(conflictMsg{b, what, b.version()})
		return
	}
	f.host.Ask(ui.Question{
		Title: title, Lines: []string{"Your changes to " + f.path + " will be lost."},
		Choices: []ui.Choice{f.conflictChoice(b, label, what), {Label: "Cancel"}},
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
func (f *File) editClick(b *buffer, g ui.Gesture) {
	m := tui.NewMouseMap(f.targets, true, nil)
	click := tea.MouseClickMsg(mouseAt(g, g.LX, g.LY))
	r := m.Handle(click)
	if b.compare != nil {
		return
	}
	if b.editor.Mouse(m, click) {
		f.release(b, m, tea.MouseReleaseMsg(click))
		return
	}
	res, _ := b.editor.Click(r)
	f.editResult(b, res)
}

// release lets go of the button in the text, which may tick a formatted check box. The editor tells that only by its
// revision.
func (f *File) release(b *buffer, m *tui.MouseMap, msg tea.MouseReleaseMsg) {
	_, was := b.editor.Snapshot()
	b.editor.Mouse(m, msg)
	if _, now := b.editor.Snapshot(); now != was {
		f.changed(b)
	}
}

// drag selects text.
func (f *File) drag(b *buffer, g ui.Gesture) {
	if b.compare != nil || g.Button != ui.Left {
		return
	}
	m := tui.NewMouseMap(f.targets, true, nil)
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
		f.release(b, m, tea.MouseReleaseMsg(move))
	case ui.DragCancel:
		f.release(b, m, tea.MouseReleaseMsg(move))
	}
}
