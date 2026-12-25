package files

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The keys of the bar that are not those of the list or the editor.
const (
	barFindName  = "f"
	barFindText  = "ctrl+f"
	barParent    = "u"
	barTop       = "t"
	barSpace     = "b"
	barStop      = "x"
	barCompare   = "ctrl+t"
	barOverwrite = "ctrl+o"
	barReload    = "ctrl+r"
	barCreate    = "ctrl+n"
	barDiscard   = "ctrl+d"
	barMenu      = "m"
)

// barButtons are the entries of the bar for what is on the screen: only what applies there.
func (a *Area) barButtons() []look.Action {
	if a.at == nil {
		return nil
	}
	return a.sudoButtons(a.viewButtons())
}

func (a *Area) viewButtons() []look.Action {
	switch p := a.at; {
	case p.edit != nil:
		return p.edit.barButtons()
	case p.file != nil:
		return p.file.barButtons()
	case p.grep != nil:
		return p.grep.barButtons()
	default:
		return p.barButtons()
	}
}

func (b *buffer) barButtons() []look.Action {
	var out []look.Action
	if b.compare == nil {
		out = append(out, look.Action{Key: "ctrl+s", Label: "Save"}, look.Action{Key: "esc", Label: "Cancel"})
	} else {
		out = append(out, look.Action{Key: "esc", Label: "Back"})
	}
	return append(out, b.conflictButtons()...)
}

// conflictButtons offer what can be done while the file is not the one edited.
func (b *buffer) conflictButtons() []look.Action {
	switch {
	case b.gone:
		return []look.Action{{Key: barCreate, Label: "Create again"}, {Key: barDiscard, Label: "Discard"}}
	case b.disk != nil:
		out := []look.Action{{Key: barOverwrite, Label: "Overwrite"}, {Key: barReload, Label: "Load file"}}
		if b.compare == nil {
			out = append([]look.Action{{Key: barCompare, Label: "Compare"}}, out...)
		}
		return out
	}
	return nil
}

func (d *document) barButtons() []look.Action {
	if d.view != nil && d.view.Input() == tui.InputText {
		return []look.Action{{Key: "enter", Label: "Find"}, {Key: "esc", Label: "Cancel"}}
	}
	out := []look.Action{{Key: "esc", Label: "Back"}}
	if d.editable() {
		out = append(out, look.Action{Key: "e", Label: "Edit"})
	}
	return out
}

func (g *grep) barButtons() []look.Action {
	switch {
	case g.typing:
		return []look.Action{{Key: "enter", Label: "Search"}, {Key: "esc", Label: "Back"}}
	case g.list.Input() == tui.InputText:
		return []look.Action{{Key: "enter", Label: "Apply"}, {Key: "esc", Label: "Cancel"}}
	}
	out := []look.Action{{Key: "esc", Label: "Back"}}
	if g.running {
		return append(out, look.Action{Key: barStop, Label: "Stop"})
	}
	if len(g.matches) > 0 {
		out = append(out, look.Action{Key: "enter", Label: "Open"})
	}
	return append(out, look.Action{Key: barFindText, Label: "New search"})
}

func (p *place) barButtons() []look.Action {
	if p.browser != nil && p.browser.Input() == tui.InputText {
		return []look.Action{{Key: "enter", Label: "Apply"}, {Key: "esc", Label: "Cancel"}}
	}
	if p.choosing() {
		return []look.Action{{Key: "space", Label: "Switch column"}, {Key: "esc", Label: "Done"}}
	}
	var out []look.Action
	add := func(key, label string) { out = append(out, look.Action{Key: key, Label: label}) }
	if p.searching() {
		add("enter", "Open")
		add("esc", "Back")
	} else if p.browsing() {
		if _, ok := p.browser.Selected(); ok {
			add("enter", "Open")
		}
		if _, ok := p.editableEntry(); ok {
			add("e", "Edit")
		}
		add("n", "New")
		add(barMenu, "Actions")
	}
	if p.browser != nil {
		add("/", "Filter")
		add(barFindName, "Find name")
	}
	add(barFindText, "Find text")
	if p.canGoUp() {
		add(barParent, "Parent folder")
	}
	if p.canGoTop() {
		add(barTop, "Top folder")
	}
	if p.outside != "" {
		add(barSpace, "Back to space")
	}
	return out
}

// choosing reports that the list of the columns is open, which takes the keys. The browser has actions, or an empty
// list of them, at any other time.
func (p *place) choosing() bool { return p.browser != nil && p.browser.BarActions() == nil }

// canGoUp reports that the list is at its root and there is a folder above.
func (p *place) canGoUp() bool {
	return p.browser != nil && len(p.browser.Dir()) == 0 && parentOf(p.root) != ""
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
	return e, ok && !gone && e.Kind == tui.FileRegular && !e.Unreadable && e.Size <= maxEdit && p.list.names[e.Name]
}

// editFile opens a file of the list and goes on into the editor once it is read.
func (a *Area) editFile(p *place, root, path string) {
	a.openFile(p, root, path, 0, "")
	p.file.edit = true
}

// listBarKey takes the keys of the bar that the list itself does not know.
func (a *Area) listBarKey(p *place, msg tea.KeyPressMsg) bool {
	if p.browser != nil && p.browser.Input() == tui.InputText || p.choosing() {
		return false
	}
	switch key := msg.String(); {
	case key == barFindName && p.browser != nil:
		// A filter that starts with "*" searches below the folder.
		p.browser.Act(tui.ActionSearch)
		p.browser.Update(look.Press("ctrl+u")) // drops an older filter
		p.browser.Update(look.Press("*"))
	case key == barFindText:
		p.grep = a.newGrep(slices.Clone(p.dir()))
	case key == barParent && p.canGoUp():
		a.leave(p, parentOf(p.root))
	case key == barTop && p.canGoTop():
		p.browser = nil
		a.open(p, nil)
	case key == barSpace && p.outside != "":
		a.leave(p, "")
	default:
		return false
	}
	return true
}

// grepBarKey takes the keys of the bar of a search that is not typed into.
func (a *Area) grepBarKey(p *place, msg tea.KeyPressMsg) bool {
	g := p.grep
	switch key := msg.String(); {
	case g.typing || g.list.Input() == tui.InputText:
		return false
	case g.running && key == barStop:
		a.cancelSearch() // the answer says that it was canceled
	case !g.running && key == barFindText:
		p.grep = a.newGrep(slices.Clone(p.dir()))
	default:
		return false
	}
	return true
}

// barClick does what the key of the button at x, y does and reports that there was one.
func (a *Area) barClick(g ui.Gesture) bool {
	if g.Kind != ui.Click && g.Kind != ui.DoubleClick || g.Button != ui.Left {
		return false
	}
	key, ok := look.ActionClicked(tui.NewMouseMap(a.targets, true, nil).Hit(g.LX, g.LY))
	if ok {
		a.key(look.Press(key))
	}
	return ok
}
