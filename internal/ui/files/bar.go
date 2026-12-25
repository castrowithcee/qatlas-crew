package files

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The keys of the actions that are not those of the list or the editor.
const (
	barFindName  = "ctrl+f"
	barFindText  = "f"
	barNewSearch = "ctrl+f"
	barMore      = "m"
	barParent    = "u"
	barTop       = "t"
	barSpace     = "b"
	barStop      = "x"
	barCompare   = "ctrl+t"
	barOverwrite = "ctrl+o"
	barReload    = "ctrl+r"
	barCreate    = "ctrl+n"
	barDiscard   = "ctrl+d"

	barCopyPath   = "c" // of the open file
	barInsertPath = "i"

	barSelect     = "x" // starts or ends selecting
	barDone       = "esc"
	barMove       = "ctrl+x"
	barDeleteMany = "delete"
)

// headButtons are the actions at the top right: only what applies to the screen.
func (a *Area) headButtons() []look.Action {
	p := a.at
	switch {
	case p == nil:
		return nil
	case p.edit != nil:
		return nil // the editor has its buttons below
	case p.file != nil:
		return a.sudoButtons(p.file.headButtons())
	case p.pick != nil:
		return nil // it has its buttons below
	case p.grep != nil:
		return a.sudoButtons(p.grep.headButtons())
	}
	return a.sudoButtons(p.headButtons(a.host != nil && a.host.CanSend()))
}

// footButtons confirm and cancel, at the bottom right. The main one is Active.
func (a *Area) footButtons() []look.Action {
	switch p := a.at; {
	case p == nil:
		return nil
	case p.edit != nil:
		return append(a.sudoButtons(nil), p.edit.footButtons()...) // Save stays at the right end
	case p.file != nil:
		if v := p.file.view; v != nil && v.Input() == tui.InputText {
			return confirm("Find")
		}
		return nil
	case p.pick != nil:
		return p.pick.footButtons()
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
	return []look.Action{{Key: "esc", Label: "Cancel"}, {Key: "enter", Label: label, Active: true}}
}

func (b *buffer) footButtons() []look.Action {
	out := b.conflictButtons()
	if b.compare != nil {
		return append(out, look.Action{Key: "esc", Label: "Back"})
	}
	return append(out, look.Action{Key: "esc", Label: "Cancel"}, look.Action{Key: "ctrl+s", Label: "Save", Active: true})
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

func (d *document) headButtons() []look.Action {
	var out []look.Action
	if d.editable() {
		out = append(out, look.Action{Key: "e", Label: "Edit"})
	}
	if d.root == "" || d.message == "This name cannot be opened." {
		return out
	}
	return append(out, look.Action{Key: barCopyPath, Label: "Copy path"},
		look.Action{Key: barInsertPath, Label: "Insert path"})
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

// headButtons are those of the list. With send its entries can go to another machine.
func (p *place) headButtons(send bool) []look.Action {
	if p.choosing() || p.browser != nil && p.browser.Input() == tui.InputText {
		return nil
	}
	var out []look.Action
	sending := look.Action{ID: doSend, Label: "Send to"}
	if p.browsing() && p.count() > 0 {
		out = append(out, look.Action{Key: barMove, Label: "Move"})
		if send {
			out = append(out, sending)
		}
		return append(out, look.Action{ID: doCopyPaths, Label: "Copy paths"},
			look.Action{Key: barDeleteMany, Label: "Delete"}, look.Action{Key: barDone, Label: "Done"})
	}
	if p.outside != "" {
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
		out = append(out, look.Action{Key: barSelect, Label: label})
		if send && p.marked().name != "" {
			out = append(out, sending)
		}
	}
	return append(out, look.Action{Key: barMore, Label: "More"})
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
	case key == barMore:
		a.more(p, 1, 1)
	case key == barFindName && p.browser != nil:
		a.findName(p)
	case key == barFindText:
		a.findText(p)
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

func (a *Area) findName(p *place) {
	// A filter that starts with "*" searches below the folder.
	p.browser.Act(tui.ActionSearch)
	p.browser.Update(look.Press("ctrl+u")) // drops an older filter
	p.browser.Update(look.Press("*"))
}

func (a *Area) findText(p *place) { p.grep = a.newGrep(slices.Clone(p.dir())) }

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
	if g.Kind != ui.Click && g.Kind != ui.DoubleClick || g.Button != ui.Left {
		return false
	}
	key, ok := look.ActionClicked(tui.NewMouseMap(a.targets, true, nil).Hit(g.LX, g.LY))
	switch {
	case !ok || a.do(key):
	case key == barMore && a.at.file == nil && a.at.grep == nil && a.at.edit == nil:
		a.more(a.at, g.LX, g.LY) // the menu opens at the button
	default:
		a.key(look.Press(key))
	}
	return ok
}
