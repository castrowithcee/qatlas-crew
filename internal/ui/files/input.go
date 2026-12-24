package files

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The buttons of the area.
const (
	buttonClose  = "close"
	buttonName   = "name"
	buttonText   = "text"
	buttonParent = "parent"
	buttonSpace  = "space"
	buttonTop    = "top"
	buttonRun    = "run"
	buttonStop   = "stop"
)

// key takes a key and reports that the area is done with the keyboard.
func (a *Area) key(msg tea.KeyPressMsg) (done bool) {
	p := a.at
	if p != nil {
		p.clicked = "" // the mark may move
	}
	switch {
	case p == nil:
		return a.keys.Is(msg, tui.ActionBack, tui.InputNavigation)
	case p.edit != nil:
		a.editKey(p.edit, msg)
	case p.file != nil:
		a.fileKey(p, msg)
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
	case v != nil && v.Update(msg):
	case a.keys.Is(msg, tui.ActionEdit, tui.InputNavigation):
		a.startEdit(p)
	case a.keys.Is(msg, tui.ActionBack, tui.InputNavigation):
		a.closeFile(p)
	}
}

func (a *Area) grepKey(p *place, msg tea.KeyPressMsg) {
	g := p.grep
	back := a.keys.Is(msg, tui.ActionBack, tui.InputNavigation)
	switch {
	case g.typing && msg.Code == tea.KeyEnter:
		a.run(p)
	case g.typing && msg.Code == tea.KeyBackspace:
		g.input = g.input[:max(len(g.input)-1, 0)]
	case g.typing && back && g.query != "":
		g.typing = false
	case g.typing && !back:
		g.insert(msg.Text)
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
	if a.opKey(p, msg) {
		return false
	}
	if p.browser != nil {
		was, dir := p.browser.Searching(), p.browser.Dir()
		res, handled := p.browser.Update(msg)
		a.result(p, res, was, len(dir))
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
			p.grep.insert(text)
		} else {
			p.grep.list.Paste(text)
		}
	case p.browser != nil && p.browser.Input() == tui.InputText:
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
}

// gesture takes the mouse. A double click is a click like any other.
func (a *Area) gesture(g ui.Gesture) {
	p := a.at
	switch {
	case p == nil:
	case g.Kind == ui.WheelStep && !g.Sideways:
		a.wheel(p, g.Steps)
	case a.grip.Own(a.bars, g, g.LX, g.LY) || a.grip.Kit(a.targets, g, g.LX, g.LY):
		p.clicked = ""
	case p.edit != nil:
		a.editGesture(p.edit, g)
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		a.contextMenu(p, g.LX, g.LY)
	case (g.Kind == ui.Click || g.Kind == ui.DoubleClick) && g.Button == ui.Left:
		a.click(p, g.LX, g.LY)
	}
}

func (a *Area) wheel(p *place, steps int) {
	switch {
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

func (a *Area) click(p *place, x, y int) {
	r := tui.NewMouseMap(a.targets, true, nil).Handle(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	if id, ok := look.Clicked(r); ok {
		a.press(p, id)
		return
	}
	switch {
	case p.file != nil:
		if p.file.view != nil {
			p.file.view.Click(r)
		}
	case p.grep != nil:
		if open, _ := p.grep.list.Click(r); open != "" {
			a.openMatch(p, open)
		}
	case p.browser != nil:
		was, dir := p.browser.Searching(), p.browser.Dir()
		res, _ := p.browser.Click(a.again(p, r))
		a.result(p, res, was, len(dir))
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

// again makes a click on the row that is marked already a double click, which
// opens it however long ago it was marked. The kit only opens at a quick pair.
// Among the matches of a search, which the kit does not tell the mark of, that
// is the row clicked last.
func (a *Area) again(p *place, r tui.MouseResult) tui.MouseResult {
	if r.Action != keyEnter || r.Item == "" {
		return r
	}
	if p.browser.Searching() {
		r.Double = r.Double || r.Item == p.clicked
	} else if e, ok := p.browser.Selected(); ok {
		r.Double = r.Double || r.Item == strconv.Quote(e.Name)
	}
	p.clicked = r.Item
	return r
}

// press does what a button says.
func (a *Area) press(p *place, id string) {
	switch id {
	case buttonEdit:
		a.startEdit(p)
	case buttonActions:
		if p.browsing() {
			a.menu(p.marked(), 1, 1)
		}
	case buttonClose:
		switch {
		case p.file != nil:
			a.closeFile(p)
		case p.grep != nil:
			a.closeGrep(p)
		}
	case buttonName:
		if p.browser != nil {
			// A filter that starts with "*" searches below the folder.
			p.browser.Act(tui.ActionSearch)
			p.browser.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}) // drops an older filter
			p.browser.Update(tea.KeyPressMsg{Code: '*', Text: "*"})
		}
	case buttonText:
		p.grep = a.newGrep(slices.Clone(p.dir()))
	case buttonParent:
		a.leave(p, parentOf(p.root))
	case buttonSpace:
		a.leave(p, "")
	case buttonTop:
		p.browser = nil
		a.open(p, nil)
	case buttonRun:
		a.run(p)
	case buttonStop:
		a.cancelSearch() // the answer says that it was canceled
	}
}
