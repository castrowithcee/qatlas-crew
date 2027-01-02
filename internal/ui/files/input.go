package files

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// key takes a key and reports that the area is done with the keyboard.
func (a *Area) key(msg tea.KeyPressMsg) (done bool) {
	p := a.at
	defer a.takeCopy()
	switch {
	case p.path != nil:
		a.pathKey(p, msg)
	case msg.Keystroke() == "ctrl+v" && a.at.field() != nil:
		a.host.Paste()
	case a.navKey(p, msg):
	case p.cmp != nil:
		a.cmpKey(p, msg)
	case p.drives != nil:
		a.driveKey(p, msg)
	case msg.Keystroke() == keyUndo && p.pick == nil && !p.inSearchScreen() && p.usage == nil && p.field() == nil:
		a.host.Undo()
	case p.pick != nil:
		a.pickKey(p, msg)
	case p.usage != nil:
		a.usageKey(p, msg)
	case p.inSearchScreen():
		a.searchKey(p, msg)
	default:
		return a.listKey(p, msg)
	}
	return false
}

// field is the one-line field of the kit that is typed into: a filter.
func (p *place) field() kitField {
	var f kitField
	switch {
	case p.pick != nil:
		f = p.pick.browser
	case p.finder != nil:
		return nil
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

// inSearchScreen reports that a search is in place of the list.
func (p *place) inSearchScreen() bool { return p.grep != nil || p.finder != nil }

func (a *Area) searchKey(p *place, msg tea.KeyPressMsg) {
	if p.finder != nil {
		a.finderKey(p, msg)
		return
	}
	a.grepKey(p, msg)
}

// inFields lets the left button put the cursor into a field of a search and select there.
func (a *Area) inFields(p *place, g ui.Gesture) bool { return a.findGesture(p, g) || a.inSearch(p, g) }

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
	if a.onlyReveals(p, msg) || a.copyKey(p, msg) || a.selectionKey(p, msg) || a.opKey(p, msg) || a.listBarKey(p, msg) ||
		a.enterKey(p, msg) {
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
	return back && a.stepBack(p)
}

// stepBack goes a folder up or back to the space, and reports that there is nothing left to go back from.
func (a *Area) stepBack(p *place) bool {
	switch {
	case p.browser != nil && len(p.browser.Dir()) > 0:
		a.up(p)
	case p.roams: // nothing is beside it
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
		a.tell(p, "This name cannot be opened.")
		return
	}
	a.tell(p, "")
	a.openFile(p.root, entryPath(dir, e.Name), ui.FileSpot{})
}

// openFile shows a file in a tab of its own.
func (a *Area) openFile(root, path string, spot ui.FileSpot) {
	a.host.OpenFile(api.FilesAt{Root: root, Path: path}, spot)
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
	case p.path != nil:
		p.path.line.Insert(text)
		a.typed(p, p.path)
	case p.cmp != nil:
	case p.pick != nil:
		a.pickPaste(p.pick, text)
	case p.usage != nil:
	case p.finder != nil:
		a.findPaste(p, text)
	case p.grep != nil && p.grep.typing:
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
	if p.reveal() {
		return
	}
	t := p.marked()
	if a.host.AreCopied(text) {
		a.pasteEntries(t)
		return
	}
	if a.refusedInto(t) {
		return
	}
	in, marked := t.into()
	a.host.DropFiles(in, marked, text)
}

// gesture takes the mouse. Only a list tells a double click from a click.
func (a *Area) gesture(g ui.Gesture) {
	p := a.at
	switch {
	case g.Kind == ui.WheelStep && !g.Sideways:
		a.wheel(p, g.Steps)
	case a.onBar(g):
	case a.barClick(g):
	case p.usage != nil:
		a.usageClick(p, g)
	case a.inFields(p, g) || a.selects(g) || a.drags(p, g):
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		a.contextMenu(p, g.LX, g.LY)
	case (g.Kind == ui.Click || g.Kind == ui.DoubleClick) && g.Button == ui.Left:
		a.click(p, g)
	}
}

// onBar reports a gesture that is about a scroll bar, which it moves.
func (a *Area) onBar(g ui.Gesture) bool {
	return a.grip.Own(a.bars, g, g.LX, g.LY) || a.grip.Kit(a.targets, g, g.LX, g.LY)
}

func (a *Area) wheel(p *place, steps int) {
	switch {
	case p.cmp != nil:
		p.cmp.move(p.cmp.at + steps*tui.WheelTextLines)
	case p.pick != nil:
		p.pick.browser.Wheel(steps)
	case p.usage != nil:
		p.usage.cursor = max(min(p.usage.cursor+steps, len(p.usage.entries())-1), 0)
	case p.grep != nil:
		p.grep.list.Wheel(steps)
	case p.finder != nil:
		p.finder.wheel(steps)
	case p.drives != nil:
		p.drives.list.Wheel(steps)
	case p.browser != nil:
		p.browser.Wheel(steps)
	}
}

func (a *Area) click(p *place, g ui.Gesture) {
	r := tui.NewMouseMap(a.targets, true, nil).Handle(tea.MouseClickMsg{Button: tea.MouseLeft, X: g.LX, Y: g.LY})
	r.Double = g.Kind == ui.DoubleClick // the map is new for each click and knows none
	switch {
	case a.placeClick(p, r):
	case p.cmp != nil:
		a.cmpClick(p.cmp, r)
	case p.pick != nil:
		a.pickClick(p, r)
	case p.finder != nil:
		a.findClick(p, r.Item, r.Double)
	case p.grep != nil:
		if open, _ := p.grep.list.Click(r); open != "" {
			a.openMatch(p, open)
		}
	case r.Action == keyGit:
		a.toggleGit(p)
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
		res := clickBrowser(p.browser, r)
		a.result(p, res, was, dir, match)
		if res.Load == nil && (r.Double || strings.HasPrefix(r.Item, foldTarget)) {
			a.mayFold(p)
		}
		a.keepSelection(p, r.Action == keyHidden)
	}
}
