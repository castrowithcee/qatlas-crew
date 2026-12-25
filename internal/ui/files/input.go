package files

import (
	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// key takes a key and reports that the area is done with the keyboard.
func (a *Area) key(msg tea.KeyPressMsg) (done bool) {
	p := a.at
	switch {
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

func (a *Area) fileKey(p *place, msg tea.KeyPressMsg) {
	v := p.file.view
	switch {
	case v != nil && msg.Keystroke() == "ctrl+f" && v.Input() != tui.InputText:
		v.Act(tui.ActionSearch)
	case v != nil && p.file.yank.update(v, msg, func() bool { return v.Update(msg) }):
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
		var open tui.ItemID
		handled := g.yank.update(g.list, msg, func() (handled bool) {
			open, handled = g.list.Update(msg)
			return handled
		})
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
		was, dir := p.browser.Searching(), p.browser.Dir()
		res, handled := p.browser.Update(msg)
		a.result(p, res, was, len(dir))
		a.keepSelection(p, a.keys.Is(msg, keyHidden, tui.InputNavigation))
		if handled {
			return false
		}
	}
	if !back {
		return false
	}
	if p.outside != "" {
		a.leave(p, "")
		return false
	}
	return true
}

// result does what the browser asks for. searched says that it showed matches
// before, depth how deep the shown folder was then.
func (a *Area) result(p *place, res tui.FileResult, searched bool, depth int) {
	b := p.browser
	if searched && !b.Searching() && p.finding {
		p.finding = false
		a.cancelSearch()
	}
	switch {
	case res.Load != nil:
		// A match is never above the searched folder, the path line only leads up.
		p.openMarked = searched && len(res.Load.Dir) >= depth
		a.navigate(p, *res.Load)
	case res.Search != nil:
		a.find(p, *res.Search)
	case res.Action != nil && res.Action.HasEntry:
		a.openEntry(p, res.Action.Entry)
	}
}

func (a *Area) openSelected(p *place) {
	if _, gone := p.browser.Vanished(); gone {
		return
	}
	if e, ok := p.browser.Selected(); ok && e.Kind == tui.FileRegular {
		a.openEntry(p, e)
	}
}

func (a *Area) openEntry(p *place, e tui.FileEntry) {
	if !p.list.names[e.Name] {
		p.file = &document{path: e.Name, message: "This name cannot be opened."}
		return
	}
	a.openFile(p, p.root, entryPath(p.browser.Dir(), e.Name), 0, "")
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
	case p.file != nil:
		if p.file.view != nil {
			p.file.view.Paste(text)
		}
	case p.grep != nil:
		if p.grep.typing {
			p.grep.input.Insert(text)
		} else {
			p.grep.list.Paste(text)
		}
	case p.pick != nil:
	case p.browser != nil:
		a.pasteList(p, text)
	}
}

// pasteList types a paste into the filter. Elsewhere in the list it does nothing, unless it stands for copied entries or
// names files dropped on it.
func (a *Area) pasteList(p *place, text string) {
	if p.browser.Input() != tui.InputText {
		switch t := p.marked(); {
		case !p.browsing() || p.choosing():
		case a.host.AreCopied(text):
			a.pasteEntries(t)
		default:
			in, marked := t.folder()
			a.host.DropFiles(in, marked, text)
		}
		return
	}
	// The browser has no paste: type the text, and search once for all of it.
	var last tui.FileResult
	for _, r := range text {
		if res, _ := p.browser.Update(tea.KeyPressMsg{Code: r, Text: string(r)}); res.Search != nil {
			last = res
		}
	}
	if last.Search != nil {
		a.find(p, *last.Search)
	}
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
		was, dir := p.browser.Searching(), p.browser.Dir()
		if a.ctrlClick(p, g, r) {
			return
		}
		res, _ := p.browser.Click(r)
		a.result(p, res, was, len(dir))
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
