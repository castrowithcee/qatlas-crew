package files

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// The actions without a key, by the ID of their button.
const (
	doSend      = "send"
	doCopyPaths = "copypaths"
)

const (
	keyCopy  = "ctrl+c"
	keyPaste = "ctrl+v"
)

// copyKey takes the keys that copy and paste entries.
func (a *Area) copyKey(p *place, msg tea.KeyPressMsg) bool {
	if !p.browsing() || p.browser.Input() == tui.InputText || p.choosing() {
		return false
	}
	switch msg.Keystroke() {
	case keyCopy:
		a.copyEntries(p)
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
	case t.name != "" && p.list.names[t.name]:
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
	case b.unnamed > 0 && len(b.entries) == 0:
		a.tell(b.place, "These names cannot be used.")
	case b.unnamed > 0:
		a.tell(b.place, fmt.Sprintf("%d entries with names that cannot be used are left out.", b.unnamed))
	default:
		a.tell(b.place, "")
	}
	return len(b.entries) > 0
}

func (a *Area) copyEntries(p *place) {
	if b := p.chosen(); a.usable(b) {
		a.host.CopyFiles(b.at())
	}
}

func (a *Area) sendEntries(p *place) {
	if b := p.chosen(); a.host.CanSend() && a.usable(b) {
		a.host.SendFiles(b.at(), selectionMsg{p, barDone})
	}
}

// pasteEntries puts what was copied into the folder t is about, or else beside it.
func (a *Area) pasteEntries(t target) {
	in, marked := t.folder()
	a.host.PasteFiles(in, marked)
}

// folder is the shown folder, and the one in it that t is about, "" for none.
func (t target) folder() (in api.FilesAt, marked string) {
	if t.kind == api.FileKindDir && t.place.list.names[t.name] {
		marked = t.name
	}
	return api.FilesAt{Root: t.root, Path: strings.Join(t.dir, "/")}, marked
}

// copyChoices are the entries of the menu that copy, paste and send.
func (a *Area) copyChoices(t target) (out []ui.Choice) {
	add := func(label, what string) { out = append(out, ui.Choice{Label: label, Msg: opMsg{t, what}}) }
	usable := t.name != "" && t.place.list.names[t.name]
	if usable {
		add("Copy", opCopy)
	}
	if a.host.FilesCopied() {
		add("Paste here", opPaste)
	}
	if usable && a.host.CanSend() {
		add("Send to", opSend)
	}
	return out
}

func (a *Area) copyOp(msg opMsg) {
	t := msg.t
	switch msg.what {
	case opCopy:
		a.host.CopyFiles([]api.FilesAt{t.at()})
	case opCopyPath:
		a.host.CopyPaths([]api.FilesAt{t.at()})
	case opPaste:
		a.pasteEntries(t)
	case opSend:
		a.host.SendFiles([]api.FilesAt{t.at()}, nil)
	}
}

// do runs an action that has no key.
func (a *Area) do(id string) bool {
	p := a.at
	if !p.browsing() || id != doSend && id != doCopyPaths {
		return false
	}
	if id == doSend {
		a.sendEntries(p)
	} else {
		a.copyPaths(p)
	}
	return true
}

// arrived reads the folder again that a transfer may have changed.
func (a *Area) arrived() {
	if a.shown && a.at.browsing() {
		a.refresh(a.at)
	}
}
