package files

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// batched is an entry that is to be moved or deleted. name is its path below the folder of the batch.
type batched struct{ name, kind string }

// batch is what an action on several entries is about: entries of the folder dir or of open ones below it.
type batch struct {
	place   *place
	root    string
	dir     []string
	entries []batched
	unnamed int // selected entries whose names the server cannot take back
	linked  int // selected entries that are only seen through a selected link
	// noTrash is why no trash takes the entries, which are then deleted for good, and failed what else stays.
	noTrash string
	failed  []string
	// sudo says that the action has asked for sudo already, so that it goes on with that.
	sudo bool
	// uncounted says that nobody can tell what the folders hold.
	uncounted bool
}

func (b batch) path(name string) string { return entryPath(b.dir, name) }

func (b batch) paths() (out []string) {
	for _, e := range b.entries {
		out = append(out, b.path(e.name))
	}
	return out
}

type selectionMsg struct {
	place *place
	what  string
}

// count is how many entries are selected.
func (p *place) count() int {
	if p.browser == nil {
		return 0
	}
	return p.browser.SelectionCount()
}

// picked are the selected entries of all folders.
func (p *place) picked() batch {
	b := batch{place: p, root: p.root, dir: p.browser.Dir()}
	for _, path := range p.browser.Selection() {
		last := len(path) - 1
		e, ok := p.listing(path[:last]).find(path[last])
		if !ok {
			b.unnamed++
			continue
		}
		b.entries = append(b.entries, batched{keyOf(path[len(b.dir):]), e.Kind})
	}
	return b
}

// selected are the selected entries without those that a selected folder holds, which go with it.
func (p *place) selected() batch {
	b := p.picked()
	all := b.entries
	b.entries = nil
	for _, e := range all { // a folder comes right before what it holds
		last := len(b.entries) - 1
		switch {
		case last < 0 || !below(e.name, b.entries[last].name):
			b.entries = append(b.entries, e)
		case b.entries[last].kind == api.FileKindLink:
			b.linked++
		}
	}
	return b
}

// leftOut says how many of what was selected an action does not take, if any.
func (b batch) leftOut() string {
	var out []string
	if b.unnamed > 0 {
		out = append(out, fmt.Sprintf("%d entries with names that cannot be used are left out.", b.unnamed))
	}
	if b.linked > 0 {
		out = append(out, fmt.Sprintf("%d entries below a selected link are left out.", b.linked))
	}
	return strings.Join(out, " ")
}

func (p *place) unselect() {
	p.selecting = false
	if p.browser != nil {
		p.browser.ClearSelection()
	}
}

// keepSelection drops what the user can no longer see as selected: while a filter or a search changes what is
// shown, or once hidden entries were switched.
func (a *Area) keepSelection(p *place, hidden bool) {
	switch {
	case p.browser == nil:
	case hidden || p.browser.Input() == tui.InputText || p.browser.Searching():
		p.unselect()
	case p.count() > 0:
		p.selecting = true
	}
}

// ctrlClick selects or unselects the entry under the pointer and reports that it was one.
func (a *Area) ctrlClick(p *place, g ui.Gesture) bool {
	if g.Mods&api.ModCtrl == 0 || !p.browsing() || p.browser.Input() == tui.InputText {
		return false
	}
	r, onEntry := a.entryAt(g.LX, g.LY)
	if !onEntry {
		return false
	}
	p.browser.Click(r) // which only marks it
	p.browser.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	a.keepSelection(p, false)
	return true
}

// selectionKey takes the keys of selecting, which the buttons of the head send too.
func (a *Area) selectionKey(p *place, msg tea.KeyPressMsg) bool {
	if !p.browsing() || p.browser.Input() == tui.InputText || p.choosing() {
		return false
	}
	switch {
	case msg.String() == barSelect:
		if p.selecting || p.count() > 0 {
			p.unselect()
		} else {
			p.selecting = true
		}
	case (p.selecting || p.count() > 0) && a.keys.Is(msg, tui.ActionBack, tui.InputNavigation):
		p.unselect()
	case p.count() > 0:
		return a.selectedKey(p, msg)
	default:
		return false
	}
	return true
}

// selectedKey takes the keys of the actions on the selected entries.
func (a *Area) selectedKey(p *place, msg tea.KeyPressMsg) bool {
	switch {
	case msg.Keystroke() == barMove:
		a.selectionChoice(selectionMsg{p, barMove})
	case a.isOp(msg, tui.ActionRename):
		a.selectionChoice(selectionMsg{p, barRename})
	case a.isOp(msg, tui.ActionDelete):
		a.selectionChoice(selectionMsg{p, barDeleteMany})
	default:
		return false
	}
	return true
}

func (a *Area) selectionChoice(msg selectionMsg) {
	p := msg.place
	if a.barred(msg) {
		return
	}
	switch msg.what {
	case barDone:
		p.unselect()
	case keyCopy:
		a.copyEntries(p)
	case doSend:
		a.sendEntries(p)
	case doUpload:
		a.upload(p.marked(), false)
	case opUploadFolder:
		a.upload(p.marked(), true)
	case doDownload:
		a.download(p)
	case doPack, doZip:
		a.packAction(packMsg{p.selected(), msg.what})
	case doCopyPaths:
		a.copyPaths(p)
	case doCompareWith:
		a.compareSelected(p)
	case barMove:
		a.startPick(p.selected())
	case barRename:
		a.renameSelected(p)
	case opPermit:
		a.askPermissions(p.selected())
	case barDeleteMany:
		a.deleteEntries(p.selected())
	}
}

// barred reports that the choice cannot be taken now.
func (a *Area) barred(msg selectionMsg) bool {
	p := msg.place
	if !p.browsing() {
		return true
	}
	switch msg.what {
	case barMove, barRename, opPermit, barDeleteMany:
		return a.refused(p, p.holdsArchived(p.picked()))
	}
	return false
}

func (a *Area) selectionChoices(p *place) []ui.Choice {
	choice := func(label, what string) ui.Choice { return ui.Choice{Label: label, Msg: selectionMsg{p, what}} }
	if p.holdsArchived(p.picked()) {
		out := []ui.Choice{choice("Copy", keyCopy)}
		if a.host.CanSend() {
			out = append(out, choice("Send to", doSend))
		}
		if a.host.Elsewhere() != "" {
			out = append(out, choice("Download", doDownload))
		}
		return append(out, choice("Copy paths", doCopyPaths), ui.Choice{}, choice("Done", barDone))
	}
	out := []ui.Choice{choice("Move", barMove), choice("Rename", barRename)}
	if a.permittable() {
		out = append(out, choice("Permissions", opPermit))
	}
	out = append(out, choice("Copy", keyCopy), choice("Pack", doPack))
	if a.host.CanSend() {
		out = append(out, choice("Send to", doSend))
	}
	if a.host.Elsewhere() != "" {
		out = append(out, choice("Upload here", doUpload))
		if a.host.FoldersApart() {
			out = append(out, choice("Upload folder here", opUploadFolder))
		}
		out = append(out, choice("Download", doDownload), choice("Download as ZIP", doZip))
	}
	if p.count() <= 2 {
		out = append(out, choice("Compare with...", doCompareWith))
	}
	return append(out, choice("Copy paths", doCopyPaths), ui.Choice{}, choice("Done", barDone),
		ui.Choice{}, a.host.TrashChoice(), choice("Delete", barDeleteMany))
}

func (a *Area) copyPaths(p *place) {
	if b := p.picked(); a.usable(b) {
		a.host.CopyPaths(b.at())
	}
}
