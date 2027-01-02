package files

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	opEdit      = "edit"
	opNewFile   = "new file"
	opNewFolder = "new folder"
	opRename    = "rename"
	opPermit    = "permissions"
	opDelete    = "delete"
	opOpen      = "open"
	opBlame     = "blame"
	opSource    = doSource // open Markdown as its source, or formatted
	opFormatted = doFormatted
	opFilter    = "filter"
	opFindText  = "find text"
	opParent    = "parent"
	opTop       = "top"
	opMove      = "move"
	opCut       = "cut"
	opCopy      = "copy"
	opPaste     = "paste"
	opSend      = "send"
	opCopyPath  = "copy path"
	opUpload    = "upload"
	opUsage     = "disk usage"
	opDownload  = "download"
	// opUploadFolder is for dialogs of a system that ask either for files or for a folder.
	opUploadFolder = "upload folder"
)

// target is what an action on the list is about: a folder that shows and, if one
// is marked, an entry of it.
type target struct {
	place *place
	root  string
	dir   []string
	name  string // "" for none
	kind  string
}

func (t target) path(name string) string { return entryPath(t.dir, name) }

func (t target) at() api.FilesAt {
	return api.FilesAt{Space: t.place.space, Root: t.root, Path: t.path(t.name)}
}

type opMsg struct {
	t    target
	what string
}

type namedMsg struct {
	t          target
	what, name string
}

type deleteMsg struct {
	t     target
	whole bool // a folder with all that is in it
}

// browsing reports that the list shows the entries of a folder, to act on.
func (p *place) browsing() bool {
	return p.grep == nil && p.finder == nil && p.pick == nil && p.cmp == nil && p.usage == nil && p.browser != nil && !p.searching() && p.list.failed == ""
}

// marked is the marked entry, as far as the server can take its name back.
func (p *place) marked() target {
	t := target{place: p, root: p.root, dir: p.browser.SelectedDir()}
	e, ok := p.browser.Selected()
	if _, gone := p.browser.Vanished(); gone {
		return t
	}
	if !ok {
		if folder := p.notedFolder(); folder != "" {
			t.dir = partsOf(folder)
		}
		return t
	}
	if found, usable := p.listing(t.dir).find(e.Name); usable {
		t.name, t.kind = e.Name, found.Kind
	}
	return t
}

// holds reports whether t is about the entry of a path or about something below it.
func (t target) holds(path string) bool {
	return t.name != "" && (path == t.path(t.name) || below(path, t.path(t.name)))
}

// choices are what can be done with the folder and the marked entry, or with the selected ones.
func (a *Area) choices(t target) []ui.Choice {
	p := t.place
	if p.browsing() && p.count() > 0 {
		return a.selectionChoices(p)
	}
	if p.browsing() && p.inArchive(t.dir) {
		return a.archiveChoices(t)
	}
	var paths []ui.Choice
	if t.name != "" {
		paths = a.host.PathChoices(t.at())
		paths[0].Msg = opMsg{t, opCopyPath} // so that the entry can be pasted too
	}
	groups := [][]ui.Choice{append(a.entryChoices(t), a.viewChoices(t)...), nil, append(a.favoriteChoices(t), paths...),
		{a.host.TrashChoice()}}
	if t.name != "" {
		groups[1] = []ui.Choice{{Label: "Move", Msg: opMsg{t, opMove}}, {Label: "Rename", Msg: opMsg{t, opRename}}}
		if a.permittable(t.kind) {
			groups[1] = append(groups[1], ui.Choice{Label: "Permissions", Msg: opMsg{t, opPermit}})
		}
		groups[3] = append(groups[3], ui.Choice{Label: "Delete", Msg: opMsg{t, opDelete}})
	}
	if p.browsing() {
		groups[1] = append(append(groups[1], a.copyChoices(t)...), compareChoice(t))
	}
	if a.host.CanUndo() {
		groups[0] = append(groups[0], ui.Choice{Label: "Undo", Msg: undoMsg{}})
	}
	var out []ui.Choice
	for _, group := range groups {
		out = append(append(out, group...), ui.Choice{})
	}
	return out
}

// cloneMsg is the choice of "Clone repository".
type cloneMsg struct{}

// entryChoices open what is marked and make what is new.
func (a *Area) entryChoices(t target) (choices []ui.Choice) {
	p := t.place
	if !p.browsing() {
		return nil
	}
	if _, ok := p.editableEntry(); ok && t.name != "" && p.markedPath() == t.path(t.name) {
		choices = append(choices, ui.Choice{Label: "Edit", Msg: opMsg{t, opEdit}})
	}
	if t.name != "" {
		choices = append(choices, ui.Choice{Label: "Open", Msg: opMsg{t, opOpen}, As: "Open entry"})
	}
	if a.blamable(t) {
		choices = append(choices, ui.Choice{Label: "Blame", Msg: opMsg{t, opBlame}})
	}
	choices = append(append(choices, a.markdownChoices(t)...), a.previewChoices(t)...)
	return append(choices, ui.Choice{Label: "New file", Msg: opMsg{t, opNewFile}},
		ui.Choice{Label: "New folder", Msg: opMsg{t, opNewFolder}},
		ui.Choice{Label: "Clone repository", Msg: cloneMsg{}})
}

// viewChoices are the entries of the menu that are about the list, not an entry.
func (a *Area) viewChoices(t target) (out []ui.Choice) {
	p := t.place
	add := func(label, what string) { out = append(out, ui.Choice{Label: label, Msg: opMsg{t, what}}) }
	if p.browser != nil {
		add("Filter", opFilter)
	}
	add("Find text", opFindText)
	if p.browsing() {
		add("Disk usage", opUsage) // of the marked folder, else of the shown one
	}
	if a.canGoUp(p) {
		add("Parent folder", opParent)
	}
	if p.canGoTop() {
		add("Top folder", opTop)
	}
	return out
}

// about is what the menu of the list is for: the marked entry, if there is one to act on.
func (p *place) about() target {
	if p.browsing() {
		return p.marked()
	}
	return target{place: p}
}

// more opens the menu of the list, for the marked entry if there is one.
func (a *Area) more(p *place, x, y int) {
	a.openMenu(x, y, a.choices(p.about()))
}

// contextMenu marks the entry under the pointer and opens the menu for it.
func (a *Area) contextMenu(p *place, x, y int) {
	if p.finder != nil {
		a.findMenu(p, x, y)
		return
	}
	if !p.browsing() {
		return
	}
	r, onEntry := a.entryAt(x, y)
	if p.count() > 0 {
		a.openMenu(x, y, a.selectionChoices(p)) // it is about the selection, which the click keeps
		return
	}
	t := target{place: p, root: p.root, dir: p.browser.Dir()}
	if onEntry || strings.HasPrefix(r.Item, noteRow) {
		p.browser.Click(r) // which only marks it
		t = p.marked()
	}
	a.openMenu(x, y, a.choices(t))
}

// entryAt reports whether a row of an entry is at x, y.
func (a *Area) entryAt(x, y int) (tui.MouseResult, bool) {
	r := tui.NewMouseMap(a.targets, true, nil).Hit(x, y)
	r.Item = strings.TrimPrefix(r.Item, foldTarget)
	// The rows of the list are named by the quoted names of the path of their entry.
	return r, strings.HasPrefix(r.Item, `"`)
}

// LongPressAt implements ui.LongPresser.
func (a *Area) LongPressAt(x, y int) bool {
	_, onEntry := a.entryAt(x, y)
	return onEntry && a.at.browsing()
}

// opKey runs the actions of the list that have a key.
func (a *Area) opKey(p *place, msg tea.KeyPressMsg) bool {
	if !p.browsing() || p.browser.Input() == tui.InputText || p.choosing() {
		return false
	}
	for _, k := range []struct {
		id   tui.ActionID
		what string
	}{{tui.ActionEdit, opEdit}, {tui.ActionNew, opNewFile}, {keyNewFolder, opNewFolder}, {tui.ActionRename, opRename},
		{tui.ActionDelete, opDelete}} {
		if a.isOp(msg, k.id) {
			a.keyed(p.marked(), k.what)
			return true
		}
	}
	return false
}

// keyed does what a key asks for t, if it can be done.
func (a *Area) keyed(t target, what string) {
	p := t.place
	if what == opNewFile || what == opNewFolder {
		if a.refusedInto(t) {
			return
		}
	} else if a.refused(p, p.inArchive(t.dir)) {
		return
	}
	_, editable := p.editableEntry()
	if what == opEdit && editable || what != opEdit && t.name != "" || what == opNewFile || what == opNewFolder {
		a.operate(opMsg{t, what})
	}
}

// operate asks for what an action needs.
func (a *Area) operate(msg opMsg) {
	t := msg.t
	switch p := t.place; msg.what {
	case opOpen:
		if p.markedPath() == t.path(t.name) { // it may be gone by now
			a.key(look.Press("enter"))
		}
	case opFilter:
		p.browser.Act(tui.ActionSearch)
	case opFindText:
		a.findText(p)
	case opParent:
		a.up(p)
	case opUsage:
		dir := t.dir
		if t.kind == api.FileKindDir {
			dir = append(slices.Clone(dir), t.name)
		}
		a.openUsage(p, dir)
	case opTop:
		p.browser = nil
		a.open(p, nil)
	case opEdit, opBlame, opSource, opFormatted:
		a.openAs(t, msg.what)
	case opNewFile, opNewFolder:
		a.newEntry(t, msg.what)
	case opRename:
		a.askName(msg, "Rename", "Rename")
	case opMove, opPermit:
		b := batch{place: p, root: t.root, dir: t.dir, entries: []batched{{t.name, t.kind}}}
		map[string]func(batch){opMove: a.startPick, opPermit: a.askPermissions}[msg.what](b)
	case opCut, opCopy, opCopyPath, opPaste, opSend, opUpload, opUploadFolder, opDownload:
		a.copyOp(msg)
	case opDelete:
		a.deleteEntry(t)
	default:
		a.previewOp(msg)
	}
}

// newEntry asks for the name of a new file or folder.
func (a *Area) newEntry(t target, what string) {
	if a.refusedInto(t) {
		return
	}
	t.dir, t.name = partsOf(t.folder()), ""
	title := map[string]string{opNewFile: "New file", opNewFolder: "New folder"}[what]
	a.askName(opMsg{t, what}, title, "Create", "In "+whichFolder(keyOf(t.dir))+".")
}

// askName asks for a name, starting with that of the entry msg is about.
func (a *Area) askName(msg opMsg, title, label string, lines ...string) {
	a.host.Ask(ui.Question{
		Title: title, Text: msg.t.name, Lines: lines, Choices: []ui.Choice{{Label: label}, {Label: "Cancel"}},
		Named: func(name string) tea.Msg { return namedMsg{msg.t, msg.what, name} },
	})
}

func (a *Area) countAndAsk(t target) {
	at := api.FilesAt{Root: t.root, Path: t.path(t.name)}
	direct(a, api.MethodFilesCount, at, func(in api.FileCount, err error) {
		if err != nil {
			a.tell(t.place, "Could not read the folder: "+reason(err)+".")
			return
		}
		line, whole := "The folder is empty.", in.Files+in.Folders > 0 || in.More
		if whole {
			line = fmt.Sprintf("It holds %d files and %d folders.", in.Files, in.Folders)
			if in.More {
				line = fmt.Sprintf("It holds more than %d files and %d folders.", in.Files, in.Folders)
			}
		}
		a.confirmDelete(t, []string{"Delete " + t.path(t.name) + "?", line}, whole)
	})
}

func (a *Area) confirmDelete(t target, lines []string, whole bool) {
	if !a.shown {
		return
	}
	a.host.Ask(ui.Question{Title: "Delete?", Lines: lines, Choices: []ui.Choice{
		{Label: "Delete", Msg: deleteMsg{t, whole}}, {Label: "Cancel"},
	}})
}

// tell shows a short line above the list.
func (a *Area) tell(p *place, note string) { p.note = note }

func (a *Area) named(msg namedMsg) {
	t, name := msg.t, msg.name
	switch {
	case name == "" || msg.what == opRename && name == t.name:
		return
	case name == "." || name == ".." || strings.ContainsAny(name, `/\`):
		a.tell(t.place, "That is not a name.")
		return
	}
	if msg.what == opRename {
		at, c := api.FilesAt{Root: t.root, Path: t.path(t.name)}, a.client
		act(a, t.place, "Rename", at, api.MethodFilesRename, func(sudo bool) any {
			return api.FilesRename{FilesAt: at, Name: name, Sudo: sudo}
		}, func(res api.FileRenamed) {
			a.offerUndo(c, res.Undo, t.name+" renamed to "+name)
			a.moved(t.root, t.path(t.name), t.path(name))
			a.expose(t.place, t.path(name))
		})
		return
	}
	at, c := api.FilesAt{Root: t.root, Path: t.path(name)}, a.client
	act(a, t.place, "Create", at, api.MethodFilesCreate, func(sudo bool) any {
		return api.FilesCreate{FilesAt: at, Folder: msg.what == opNewFolder, Sudo: sudo}
	}, func(res api.FileCreated) {
		a.offerUndo(c, res.Undo, name+" created")
		a.expose(t.place, t.path(name))
	})
}

// moved keeps open in the tree what has another place now.
func (a *Area) moved(root, from, to string) { a.movedAll(root, []transfer.Moved{{From: from, To: to}}) }

func (a *Area) movedAll(root string, moved []transfer.Moved) {
	if p := a.at; p.root == root {
		p.reopen(moved)
	}
}

func (a *Area) delete(msg deleteMsg) {
	t := msg.t
	p := t.place
	a.markNeighbor(p, t)
	at := api.FilesAt{Root: t.root, Path: t.path(t.name)}
	act(a, p, "Delete", at, api.MethodFilesRemove, func(sudo bool) any {
		return api.FilesRemove{FilesAt: at, All: msg.whole, Sudo: sudo}
	}, func(res api.FileRemoved) {
		if res.Status == api.FileNotEmpty {
			a.countAndAsk(t) // it was filled meanwhile
		}
	})
}

// markNeighbor moves the mark off the entry that is about to go.
func (a *Area) markNeighbor(p *place, t target) {
	if !p.browsing() || !t.holds(p.markedPath()) {
		return
	}
	last := ""
	for marked := p.markedRow(); marked != last; marked = p.markedRow() {
		if path := p.markedPath(); path != "" && !t.holds(path) {
			return
		}
		last = marked
		p.browser.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	p.markRow(p.rowOf(t.path(t.name)))
	p.browser.Update(tea.KeyPressMsg{Code: tea.KeyUp})
}

// isOp reports that msg asks for the action id. f2 and delete are what desktop apps use, the kit keeps f2 for
// saving.
func (a *Area) isOp(msg tea.KeyPressMsg, id tui.ActionID) bool {
	desktop := map[tui.ActionID]string{tui.ActionRename: "f2", tui.ActionDelete: "delete"}[id]
	return desktop != "" && msg.Keystroke() == desktop || a.keys.Is(msg, id, tui.InputNavigation)
}

// blamable reports that the marked entry is a file whose lines the server can tell about.
func (a *Area) blamable(t target) bool {
	return t.place.browsing() && t.name != "" && t.kind == api.FileKindFile && a.client.Blames() &&
		!t.place.inArchive(t.dir)
}
