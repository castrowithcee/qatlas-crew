package files

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/client/texts"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The keys of the actions that are not those of the list.
const (
	barFindName  = "ctrl+f"
	barFindText  = "f"
	barNewSearch = "ctrl+f"
	barMore      = "m"
	barParent    = "u"
	barTop       = "t"
	barSpace     = "b"
	barStop      = "x"

	barSelect     = "x" // starts or ends selecting
	barDone       = "esc"
	barDeleteMany = "delete"
	barRename     = "f2"
)

// headButtons are the actions at the top right: only what applies to the screen.
func (a *Area) headButtons() []look.Action {
	p := a.at
	switch {
	case p.cmp != nil:
		return p.cmp.headButtons()
	case p.pick != nil:
		return nil // it has its buttons below
	case p.usage != nil:
		return p.usage.headButtons()
	case p.drives != nil:
		return nil
	case p.grep != nil:
		return a.sudoButtons(p.grep.headButtons())
	case p.finder != nil:
		return a.sudoButtons(p.finder.headButtons())
	}
	return a.sudoButtons(a.closedButton(p, p.headButtons(a.exchanges(p))))
}

// footButtons confirm and cancel, at the bottom right. The main one is Active.
func (a *Area) footButtons() []look.Action {
	switch p := a.at; {
	case p.cmp != nil:
		return nil
	case p.pick != nil:
		return p.pick.footButtons()
	case p.usage != nil:
		return nil
	case p.grep != nil:
		if p.grep.typing {
			return confirm("Search")
		}
		if p.grep.list.Input() == tui.InputText {
			return confirm("Apply")
		}
		return nil
	case p.browser != nil && p.browser.Input() == tui.InputText:
		return confirm("Apply")
	case p.choosing():
		return []look.Action{{Key: "esc", Label: "Done", Active: true}}
	}
	return nil
}

func confirm(label string) []look.Action {
	return []look.Action{{Key: "esc", Label: "Cancel", Answer: true},
		{Key: "enter", Label: label, Active: true, Answer: true}}
}

func (g *grep) headButtons() []look.Action {
	switch {
	case g.typing || g.list.Input() == tui.InputText:
		return nil
	case g.running:
		return []look.Action{{Key: barStop, Label: "Stop"}}
	}
	return []look.Action{{Key: barNewSearch, Label: "New search"}}
}

func (f *finder) headButtons() []look.Action {
	if f.run == nil || f.run.done {
		return nil
	}
	return []look.Action{{ID: doStopFind, Label: "Stop"}}
}

// headButtons are those of the list, with exchanges among them.
func (p *place) headButtons(exchanges []look.Action) []look.Action {
	if p.choosing() || p.browser != nil && p.browser.Input() == tui.InputText {
		return nil
	}
	var out []look.Action
	if p.browsing() && p.count() > 0 {
		out = append(out, look.Action{ID: doMove, Label: "Move"}, look.Action{Key: barRename, Label: "Rename"},
			look.Action{ID: doPack, Label: "Pack"})
		out = append(out, exchanges...)
		if p.count() == 2 {
			out = append(out, look.Action{ID: doCompareWith, Label: "Compare with", Desc: "These two"})
		}
		return append(out, look.Action{ID: doCopyPaths, Label: "Copy paths"},
			look.Action{Key: barDeleteMany, Label: "Delete"}, look.Action{Key: barDone, Label: "Done"})
	}
	if p.outside != "" && !p.roams {
		out = append(out, look.Action{Key: barSpace, Label: "Back to space"})
	}
	if p.browsing() {
		out = append(out, look.Action{Key: "n", Label: "New"})
	}
	if p.browser != nil {
		out = append(out, look.Action{Key: barFindName, Label: "Find"})
	}
	if p.browsing() {
		label := "Select"
		if p.selecting {
			label = "Done"
		}
		out = append(append(out, look.Action{Key: barSelect, Label: label}), exchanges...)
	}
	return append(out, look.Action{Key: barMore, Label: "More"})
}

// choosing reports that the list of the columns is open, which takes the keys. The browser has actions, or an empty
// list of them, at any other time.
func (p *place) choosing() bool { return p.browser != nil && p.browser.BarActions() == nil }

// canGoUp reports that there is a folder above the shown one.
func (a *Area) canGoUp(p *place) bool {
	return p.browser != nil && len(p.browser.Dir()) > 0 || (p.browser != nil || p.roams) && a.above(p) != ""
}

// canGoTop reports that a folder below the root could not be read.
func (p *place) canGoTop() bool { return p.list.failed != "" && len(p.dir()) > 0 }

// editableEntry is the marked entry, if it is a file the editor can take.
func (p *place) editableEntry() (tui.FileEntry, bool) {
	if !p.browsing() {
		return tui.FileEntry{}, false
	}
	e, ok := p.browser.Selected()
	_, gone := p.browser.Vanished()
	return e, ok && !gone && e.Kind == tui.FileRegular && !e.Unreadable && e.Size <= texts.MaxText
}

// listBarKey takes the keys of the bar that the list itself does not know.
func (a *Area) listBarKey(p *place, msg tea.KeyPressMsg) bool {
	if p.browser != nil && p.browser.Input() == tui.InputText || p.choosing() {
		return false
	}
	switch key := msg.String(); {
	case key == barMore:
		a.more(p, 1, 1)
	case key == barFindName && p.browser != nil:
		a.findName(p)
	case key == barFindText:
		a.findText(p)
	case key == barParent && a.canGoUp(p):
		a.up(p)
	case key == barTop && p.canGoTop():
		p.browser = nil
		a.open(p, nil)
	case key == barSpace && p.outside != "" && !p.roams:
		a.leave(p, "")
	default:
		return false
	}
	return true
}

func (a *Area) findName(p *place) {
	if a.searches() {
		a.openFinder(p, false)
		return
	}
	// A filter that starts with "*" searches below the folder.
	p.browser.Act(tui.ActionSearch)
	p.browser.Update(look.Press("ctrl+u")) // drops an older filter
	p.browser.Update(look.Press("*"))
}

func (a *Area) findText(p *place) {
	if a.searches() {
		a.openFinder(p, true)
		return
	}
	p.grep = a.newGrep(slices.Clone(p.dir()))
}

// grepBarKey takes the keys of the bar of a search that is not typed into.
func (a *Area) grepBarKey(p *place, msg tea.KeyPressMsg) bool {
	g := p.grep
	switch key := msg.String(); {
	case g.typing || g.list.Input() == tui.InputText:
		return false
	case g.running && key == barStop:
		a.cancelSearch() // the answer says that it was canceled
	case !g.running && key == barNewSearch:
		p.grep = a.newGrep(slices.Clone(p.dir()))
	default:
		return false
	}
	return true
}

// barClick does what the key of the button at x, y does and reports that there was one.
func (a *Area) barClick(g ui.Gesture) bool {
	key := a.clicked(g)
	switch {
	case key == "":
		return false
	case a.do(key):
	case key == barMore && a.at.grep == nil && a.at.finder == nil:
		a.more(a.at, g.LX, g.LY) // the menu opens at the button
	default:
		a.key(look.Press(key))
	}
	return true
}
