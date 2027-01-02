package files

import (
	"path"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The actions without a key, by the ID of their button.
const (
	doMove      = "move to"
	doSend      = "send"
	doCopyPaths = "copypaths"
	doUpload    = "upload"
	doDownload  = "download"
)

const (
	keyCopy  = "ctrl+c"
	keyCut   = "ctrl+x"
	keyPaste = "ctrl+v"
	keyUndo  = "ctrl+z"
)

// copyKey takes the keys that copy, cut and paste entries.
func (a *Area) copyKey(p *place, msg tea.KeyPressMsg) bool {
	if !p.browsing() || p.browser.Input() == tui.InputText || p.choosing() {
		return false
	}
	switch key := msg.Keystroke(); key {
	case keyCopy, keyCut:
		a.takeEntries(p, key == keyCut)
	case keyPaste:
		a.pasteEntries(p.marked())
	default:
		return false
	}
	return true
}

// chosen are the selected entries, or else the marked one.
func (p *place) chosen() batch {
	if p.count() > 0 {
		return p.selected()
	}
	t := p.marked()
	b := batch{place: p, root: t.root, dir: t.dir}
	switch _, ok := p.browser.Selected(); {
	case t.name != "":
		b.entries = []batched{{t.name, t.kind}}
	case ok:
		b.unnamed = 1
	}
	return b
}

func (b batch) at() (out []api.FilesAt) {
	for _, path := range b.paths() {
		out = append(out, api.FilesAt{Space: b.place.space, Root: b.root, Path: path})
	}
	return out
}

// usable says what of b cannot be named to the server, and reports whether anything is left.
func (a *Area) usable(b batch) bool {
	switch {
	case len(b.entries) == 0:
		a.tell(b.place, "These names cannot be used.")
	default:
		a.tell(b.place, b.leftOut())
	}
	return len(b.entries) > 0
}

// takeEntries has a paste copy the entries, or with cut move them. Those of an archive cannot leave it.
func (a *Area) takeEntries(p *place, cut bool) {
	archived := cut && (p.count() > 0 && p.holdsArchived(p.picked()) || p.count() == 0 && p.inArchive(p.marked().dir))
	b := p.chosen()
	switch {
	case a.refused(p, archived) || !a.usable(b):
	case cut:
		a.host.CutFiles(b.at())
	default:
		a.host.CopyFiles(b.at())
	}
}

func (a *Area) sendEntries(p *place) {
	if b := p.chosen(); a.host.CanSend() && a.usable(b) {
		a.host.SendFiles(b.at(), selectionMsg{p, barDone})
	}
}

// into is where new entries go: into the folder marked of in if t is about one, or else beside what t is about.
func (t target) into() (in api.FilesAt, marked string) {
	if t.kind == api.FileKindDir {
		marked = t.name
	}
	return api.FilesAt{Root: t.root, Path: strings.Join(t.dir, "/")}, marked
}

// folder is the path of the folder that new entries go to.
func (t target) folder() string {
	in, marked := t.into()
	return path.Join(in.Path, marked)
}

// pasteEntries puts what was copied into the folder t is about, or else beside it.
func (a *Area) pasteEntries(t target) {
	if a.refusedInto(t) {
		return
	}
	in, marked := t.into()
	a.host.PasteFiles(in, marked)
}

func (a *Area) upload(t target, folder bool) {
	if a.refusedInto(t) {
		return
	}
	in, marked := t.into()
	a.host.UploadFiles(in, marked, folder)
}

func (a *Area) download(p *place) {
	if b := p.chosen(); a.host.Elsewhere() != "" && a.usable(b) {
		a.host.DownloadFiles(b.at(), selectionMsg{p, barDone})
	}
}

// exchanges are the buttons that bring entries to another machine or from there.
func (a *Area) exchanges(p *place) []look.Action {
	if a.host == nil || !p.browsing() {
		return nil
	}
	picked := p.count() > 0 || p.markedPath() != ""
	switch {
	case a.host.Elsewhere() != "" && picked:
		return []look.Action{{ID: doUpload, Label: "Upload"}, {ID: doDownload, Label: "Download"}}
	case a.host.Elsewhere() != "":
		return []look.Action{{ID: doUpload, Label: "Upload"}}
	case a.host.CanSend() && picked:
		return []look.Action{{ID: doSend, Label: "Send to"}}
	}
	return nil
}

// copyChoices are the entries of the menu that copy and paste, also between machines.
func (a *Area) copyChoices(t target) (out []ui.Choice) {
	add := func(label, what string) { out = append(out, ui.Choice{Label: label, Msg: opMsg{t, what}}) }
	usable := t.name != ""
	if usable {
		add("Cut", opCut)
		add("Copy", opCopy)
	}
	if a.host.FilesCopied() {
		add("Paste here", opPaste)
	}
	if usable && a.host.CanSend() {
		add("Send to", opSend)
	}
	if a.host.Elsewhere() == "" {
		return append(out, a.packChoices(t)...)
	}
	add("Upload here", opUpload)
	if a.host.FoldersApart() {
		add("Upload folder here", opUploadFolder)
	}
	if usable {
		add("Download", opDownload)
	}
	return append(out, a.packChoices(t)...)
}

func (a *Area) copyOp(msg opMsg) {
	t := msg.t
	switch msg.what {
	case opCopy:
		a.host.CopyFiles([]api.FilesAt{t.at()})
	case opCut:
		a.host.CutFiles([]api.FilesAt{t.at()})
	case opCopyPath:
		a.host.CopyPaths([]api.FilesAt{t.at()})
	case opPaste:
		a.pasteEntries(t)
	case opSend:
		a.host.SendFiles([]api.FilesAt{t.at()}, nil)
	case opUpload, opUploadFolder:
		a.upload(t, msg.what == opUploadFolder)
	case opDownload:
		a.host.DownloadFiles([]api.FilesAt{t.at()}, nil)
	}
}

// do runs an action that has no key.
func (a *Area) do(id string) bool {
	p := a.at
	if id == doEndSudo {
		a.stopSudo()
		return true
	}
	if id == doStopFind {
		a.stopFind(p)
		return true
	}
	if a.navigates(p, id) {
		return true
	}
	if id == doUseSudo {
		a.listWithSudo(p)
		return true
	}
	if !p.browsing() {
		return false
	}
	switch id {
	case doSend:
		a.sendEntries(p)
	case doCopyPaths:
		a.copyPaths(p)
	case doMove:
		a.selectionChoice(selectionMsg{p, doMove})
	case doCompareWith:
		a.compareSelected(p)
	case doUpload:
		a.upload(p.marked(), false)
	case doDownload:
		a.download(p)
	case doPack:
		a.packAction(packMsg{p.chosen(), doPack})
	default:
		return false
	}
	return true
}

// arrived reads the folder again that a transfer may have changed.
func (a *Area) arrived(msg ui.FilesArrived) {
	a.movedAll(msg.Root, msg.Moved)
	a.showMade(msg)
	if a.shown && a.at.browsing() {
		a.refresh(a.at)
	}
}
