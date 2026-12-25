package files

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// batched is an entry of the folder that is to be moved or deleted.
type batched struct{ name, kind string }

// batch is what an action on several entries is about: entries of the folder dir.
type batch struct {
	place   *place
	root    string
	dir     []string
	entries []batched
	unnamed int // selected entries whose names the server cannot take back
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

// selected are the selected entries of the shown folder.
func (p *place) selected() batch {
	b := batch{place: p, root: p.root, dir: p.browser.Dir()}
	for _, path := range p.browser.Selection() {
		name := path[len(path)-1]
		i := slices.IndexFunc(p.list.entries, func(x api.FileEntry) bool { return x.Name == name })
		if i < 0 {
			b.unnamed++
			continue
		}
		b.entries = append(b.entries, batched{name, p.list.entries[i].Kind})
	}
	return b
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
func (a *Area) ctrlClick(p *place, g ui.Gesture, r tui.MouseResult) bool {
	if g.Mods&api.ModCtrl == 0 || !p.browsing() || p.browser.Input() == tui.InputText {
		return false
	}
	if _, onEntry := a.entryAt(g.LX, g.LY); !onEntry {
		return false
	}
	if e, ok := p.browser.Selected(); !ok || strconv.Quote(e.Name) != string(r.Item) {
		r.Double = false
		p.browser.Click(r)
	}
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
	case p.count() > 0 && msg.Keystroke() == barMove:
		a.selectionChoice(selectionMsg{p, msg.Keystroke()})
	case p.count() > 0 && a.isOp(msg, tui.ActionDelete):
		a.selectionChoice(selectionMsg{p, barDeleteMany})
	default:
		return false
	}
	return true
}

func (a *Area) selectionChoice(msg selectionMsg) {
	p := msg.place
	if !p.browsing() {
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
	case doCopyPaths:
		a.copyPaths(p)
	case barMove:
		a.startPick(p.selected())
	case barDeleteMany:
		a.askRemoveMany(p.selected())
	}
}

func (a *Area) selectionChoices(p *place) []ui.Choice {
	choice := func(label, what string) ui.Choice { return ui.Choice{Label: label, Msg: selectionMsg{p, what}} }
	out := []ui.Choice{choice("Move", barMove), choice("Copy", keyCopy)}
	if a.host.CanSend() {
		out = append(out, choice("Send to", doSend))
	}
	if a.host.Elsewhere() != "" {
		out = append(out, choice("Upload here", doUpload))
		if a.host.FoldersApart() {
			out = append(out, choice("Upload folder here", opUploadFolder))
		}
		out = append(out, choice("Download", doDownload))
	}
	return append(out, choice("Copy paths", doCopyPaths), choice("Delete", barDeleteMany), choice("Done", barDone))
}

func (a *Area) copyPaths(p *place) {
	if b := p.selected(); a.usable(b) {
		a.host.CopyPaths(b.at())
	}
}

// filePath copies the path of the open file, or inserts it into the focused pane.
func (a *Area) filePath(p *place, insert bool) {
	d := p.file
	if d.root == "" {
		return
	}
	at := api.FilesAt{Space: p.space, Root: d.root, Path: d.path}
	if !insert {
		a.host.CopyPaths([]api.FilesAt{at})
		return
	}
	// The second choice is to insert, which is only there for a pane of the same machine.
	if choices := a.host.PathChoices(at); len(choices) > 1 {
		a.host.Run(choices[1])
	}
}
