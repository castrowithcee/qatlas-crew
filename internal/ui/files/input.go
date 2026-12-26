package files

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// key takes a key and reports that the area is done with the keyboard.
func (a *Area) key(msg tea.KeyPressMsg) (done bool) {
	p := a.at
	defer a.takeCopy()
	switch {
	case msg.Keystroke() == "ctrl+v" && a.at.field() != nil:
		a.host.Paste()
	case msg.String() == keyEndSudo && a.sudoOpen():
		a.stopSudo()
	case p == nil:
		return a.keys.Is(msg, tui.ActionBack, tui.InputNavigation)
	case p.edit != nil:
		a.editKey(p.edit, msg)
	case p.file != nil:
		a.fileKey(p, msg)
	case p.pick != nil:
		a.pickKey(p, msg)
	case p.grep != nil:
		a.grepKey(p, msg)
	default:
		return a.listKey(p, msg)
	}
	return false
}

// field is the one-line field of the kit that is typed into: a filter or the search of an open file.
func (p *place) field() kitField {
	var f kitField
	switch {
	case p == nil || p.edit != nil:
	case p.file != nil:
		if p.file.view != nil {
			f = p.file.view
		}
	case p.pick != nil:
		f = p.pick.browser
	case p.grep != nil:
		f = p.grep.list
	case p.browser != nil:
		f = p.browser
	}
	if f == nil || f.Input() != tui.InputText {
		return nil
	}
	return f
}

type kitField interface {
	Input() tui.InputFocus
	Paste(text string) bool
}

// takeCopy gives the clipboard what such a field has copied.
func (a *Area) takeCopy() {
	if text, ok := a.keys.TakeCopy(); ok {
		a.host.Copy(text)
	}
}

func (a *Area) fileKey(p *place, msg tea.KeyPressMsg) {
	v := p.file.view
	switch {
	case v != nil && msg.Keystroke() == "ctrl+f" && v.Input() != tui.InputText:
		v.Act(tui.ActionSearch)
	case v != nil && v.Update(msg):
	case a.keys.Is(msg, tui.ActionEdit, tui.InputNavigation):
		a.startEdit(p)
	case a.keys.Is(msg, tui.ActionBack, tui.InputNavigation):
		a.closeFile(p)
	case msg.String() == barCopyPath:
		a.filePath(p, false)
	case msg.String() == barInsertPath:
		a.filePath(p, true)
	}
}

func (a *Area) grepKey(p *place, msg tea.KeyPressMsg) {
	g := p.grep
	back := a.keys.Is(msg, tui.ActionBack, tui.InputNavigation)
	switch {
	case a.grepBarKey(p, msg):
	case g.typing && msg.Code == tea.KeyEnter:
		a.run(p)
	case g.typing && msg.Code == tea.KeyBackspace:
		g.input.Key(tea.Key(msg), a.host)
	case g.typing && back && g.query != "":
		g.typing = false
	case g.typing && !back:
		g.input.Key(tea.Key(msg), a.host)
	case g.typing:
		a.closeGrep(p)
	default:
		open, handled := g.list.Update(msg)
		switch {
		case open != "":
			a.openMatch(p, open)
		case !handled && back:
			a.closeGrep(p)
		}
	}
}

func (a *Area) listKey(p *place, msg tea.KeyPressMsg) (done bool) {
	back := a.keys.Is(msg, tui.ActionBack, tui.InputNavigation)
	if a.copyKey(p, msg) || a.selectionKey(p, msg) || a.opKey(p, msg) || a.listBarKey(p, msg) {
		return false
	}
	if p.browser != nil {
		p.forget()
		was, dir, match, folding := p.browser.Searching(), p.browser.Dir(), p.match(), a.folding(p, msg)
		res, handled := p.browser.Update(msg)
		a.result(p, res, was, dir, match)
		if folding && res.Load == nil {
			a.mayFold(p)
		}
		a.keepSelection(p, a.keys.Is(msg, keyHidden, tui.InputNavigation))
		if handled {
			return false
		}
	}
	if !back {
		return false
	}
	switch {
	case p.browser != nil && len(p.browser.Dir()) > 0:
		a.up(p)
	case p.outside != "":
		a.leave(p, "")
	default:
		return true
	}
	return false
}

// result does what the browser asks for. searched says that it showed matches
// before, match which one was marked and dir which folder it showed.
func (a *Area) result(p *place, res tui.FileResult, searched bool, dir, match []string) {
	b := p.browser
	if searched && !b.Searching() && p.finding {
		p.finding = false
		a.cancelSearch()
	}
	switch {
	case res.Up:
		a.up(p)
	// A match is never above the searched folder, the path line only leads up.
	case res.Load != nil && searched && match != nil && len(res.Load.Dir) >= len(dir):
		a.jump(p, dir, match, res)
	case res.Load != nil && !slices.Equal(res.Load.Dir, b.Dir()):
		a.unfolded(p, *res.Load)
	case res.Load != nil:
		a.navigate(p, *res.Load)
	case res.Search != nil:
		a.find(p, *res.Search)
	case res.Action != nil && res.Action.HasEntry:
		a.openEntry(p, res.Action.Dir, res.Action.Entry)
	}
}

func (a *Area) openSelected(p *place) {
	if _, gone := p.browser.Vanished(); gone {
		return
	}
	if e, ok := p.browser.Selected(); ok && e.Kind == tui.FileRegular {
		a.openEntry(p, p.browser.SelectedDir(), e)
	}
}

func (a *Area) openEntry(p *place, dir []string, e tui.FileEntry) {
	if _, usable := p.listing(dir).find(e.Name); !usable {
		p.file = &document{path: e.Name, message: "This name cannot be opened."}
		return
	}
	a.openFile(p, p.root, entryPath(dir, e.Name), 0, "")
}

func (a *Area) closeFile(p *place) {
	p.file = nil
	if p.grep == nil {
		if p.browser == nil {
			a.open(p, nil)
			return
		}
		a.refresh(p)
		a.askMarks(p)
	}
}

func (a *Area) closeGrep(p *place) {
	if p.grep.running {
		a.cancelSearch()
	}
	p.grep = nil
}

func (a *Area) paste(text string) {
	p := a.at
	switch {
	case p == nil:
	case p.edit != nil:
		a.editPaste(p.edit, text)
	case p.file == nil && p.pick != nil:
		a.pickPaste(p.pick, text)
	case p.file == nil && p.grep != nil && p.grep.typing:
		p.grep.input.Insert(text)
	case p.field() != nil:
		was := p.browser != nil && p.browser.Searching()
		p.field().Paste(text)
		if p.browser == nil {
			return
		}
		var res tui.FileResult
		if search, ok := p.browser.TakeSearch(); ok {
			res.Search = &search
		}
		a.result(p, res, was, p.browser.Dir(), nil)
		a.mayFold(p)
	case p.browsing() && !p.choosing():
		a.pasteList(p, text)
	}
}

// pasteList takes a paste in the list, which does nothing unless it stands for copied entries or names files dropped
// on it.
func (a *Area) pasteList(p *place, text string) {
	t := p.marked()
	if a.host.AreCopied(text) {
		a.pasteEntries(t)
		return
	}
	in, marked := t.into()
	a.host.DropFiles(in, marked, text)
}

// HoverAt implements ui.Hoverer.
func (a *Area) HoverAt(x, y int) (ui.Rect, bool) { return ui.HoverTarget(a.targets, a.bars, x, y) }

// gesture takes the mouse. Only a list tells a double click from a click.
func (a *Area) gesture(g ui.Gesture) {
	p := a.at
	switch {
	case p == nil:
	case g.Kind == ui.WheelStep && !g.Sideways:
		a.wheel(p, g.Steps)
	case a.grip.Own(a.bars, g, g.LX, g.LY) || a.grip.Kit(a.targets, g, g.LX, g.LY):
	case a.barClick(g):
	case a.inText(p, g):
	case p.edit != nil:
		a.editGesture(p.edit, g)
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		a.contextMenu(p, g.LX, g.LY)
	case (g.Kind == ui.Click || g.Kind == ui.DoubleClick) && g.Button == ui.Left:
		a.click(p, g)
	}
}

func (a *Area) wheel(p *place, steps int) {
	switch {
	case p.pick != nil && p.file == nil && p.edit == nil:
		p.pick.browser.Wheel(steps)
	case p.edit != nil && p.edit.compare != nil:
		p.edit.compare.scroll(steps)
	case p.edit != nil:
		p.edit.editor.Wheel(steps)
	case p.file != nil:
		if p.file.view != nil {
			p.file.view.Wheel(steps)
		}
	case p.grep != nil:
		p.grep.list.Wheel(steps)
	case p.browser != nil:
		p.browser.Wheel(steps)
	}
}

func (a *Area) click(p *place, g ui.Gesture) {
	r := tui.NewMouseMap(a.targets, true, nil).Handle(tea.MouseClickMsg{Button: tea.MouseLeft, X: g.LX, Y: g.LY})
	r.Double = g.Kind == ui.DoubleClick // the map is new for each click and knows none
	switch {
	case p.file != nil:
		if p.file.view != nil {
			p.file.view.Click(r)
		}
	case p.pick != nil:
		a.pickClick(p, r)
	case p.grep != nil:
		if open, _ := p.grep.list.Click(r); open != "" {
			a.openMatch(p, open)
		}
	case p.browser != nil:
		p.forget()
		if a.ctrlClick(p, g) {
			return
		}
		was, dir := p.browser.Searching(), p.browser.Dir()
		if was && r.Double {
			p.markRow(r.Item) // so that it is the match opened
		}
		match := p.match()
		res, _ := p.browser.Click(r)
		a.result(p, res, was, dir, match)
		if res.Load == nil && (r.Double || strings.HasPrefix(r.Item, foldTarget)) {
			a.mayFold(p)
		}
		a.keepSelection(p, r.Action == keyHidden)
	}
}

func (a *Area) editGesture(b *buffer, g ui.Gesture) {
	switch {
	case g.Kind == ui.WheelStep && b.compare != nil:
		b.compare.sideways(g.Steps)
	case (g.Kind == ui.Click || g.Kind == ui.DoubleClick) && g.Button == ui.Left:
		a.editClick(b, g)
	default:
		a.drag(b, g)
	}
}
