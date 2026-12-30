package files

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// An area of the Files window belongs to no space and goes through all folders of its machine. Its requests always name
// a root, which is never the folder of a space.

// drivesTitle heads the list of drives.
const drivesTitle = "Drives"

// drives are those of a Windows machine, which no folder holds.
type drives struct {
	dirs []api.Dir
	list *tui.List
}

// ShowFolder implements ui.FolderShower.
func (a *Area) ShowFolder(at api.FilesAt) {
	p := a.at
	p.roams = true
	a.endCompare(p)
	a.note()
	a.goTo(p, at.Root, partsOf(at.Path))
	a.note()
}

// Folder implements ui.FolderShower.
func (a *Area) Folder() api.FilesAt {
	p := a.at
	return api.FilesAt{Root: cmp.Or(p.root, p.outside), Path: keyOf(p.dir())}
}

// atDrives reports that the root is no folder but stands for the drives.
func (a *Area) atDrives(p *place) bool {
	return p.roams && p.outside == api.DirDrives && a.client.ServerOS() == "windows"
}

// unrooted reports that there is no folder to read: its root is being looked up or could not be, or the drives show.
func (p *place) unrooted() bool { return p.drives != nil || p.roams && p.outside == "" }

// looksUp asks for the home folder where no root is named, or for the drives, and reports whether it does.
func (a *Area) looksUp(p *place) bool {
	root := p.outside
	if !p.roams || root != "" && !a.atDrives(p) {
		return false
	}
	p.list.seq++
	p.list.loading = true
	seq := p.list.seq
	ask(a, api.MethodDirList, api.DirList{Path: root}, func(res api.Dirs, err error) {
		switch {
		case p.list.seq != seq || p.outside != root:
		case err == nil && root == "" && res.Path == "":
			a.showFailed(p, nil, errors.New("the home folder is not known"))
		case err != nil:
			a.showFailed(p, nil, err)
		case root == "":
			p.outside = res.Path
			a.open(p, p.list.want)
		default:
			p.list.loading, p.list.failed = false, ""
			p.drives = a.newDrives(res.Dirs)
		}
	})
	return true
}

// above is the folder above the root, "" for none. That of a drive are the drives.
func (a *Area) above(p *place) string {
	root := cmp.Or(p.root, p.outside)
	if up := parentOf(root); up != "" || !p.roams || root == "" || strings.HasPrefix(root, "/") || a.client.ServerOS() != "windows" {
		return up
	}
	return api.DirDrives
}

func (p *place) typing() bool {
	return p.browser != nil && (p.browser.Input() == tui.InputText || p.choosing())
}

// isFolder reports that t is about an entry that opens like a folder.
func (p *place) isFolder(t target) bool {
	e, ok := p.listing(t.dir).find(t.name)
	return ok && (e.Kind == api.FileKindDir || e.OpenDir || expandable(e))
}

// enter shows the marked folder in place of the shown one, and reports whether a folder is marked.
func (a *Area) enter(p *place) bool {
	if !p.browsing() {
		return false
	}
	t := p.marked()
	if !p.isFolder(t) {
		return false
	}
	if !p.reveal() {
		a.open(p, append(slices.Clone(t.dir), t.name))
	}
	return true
}

func (a *Area) enterKey(p *place, msg tea.KeyPressMsg) bool {
	return p.roams && a.keys.Is(msg, keyEnter, tui.InputNavigation) && !p.typing() && a.enter(p)
}

// placeClick is a click that only the Files window has a meaning for, and reports whether it was one.
func (a *Area) placeClick(p *place, r tui.MouseResult) bool {
	switch {
	case a.suggestClick(p, r.Item):
		return true
	case p.path != nil && r.Item == fieldTarget:
		return true
	}
	p.path = nil // a click elsewhere leaves it
	if a.crumbClick(p, r.Item) {
		return true
	}
	if p.drives == nil {
		return p.roams && r.Double && a.enterAt(p, r)
	}
	if open, _ := p.drives.list.Click(r); open != "" {
		a.openDrive(p, open)
	}
	return true
}

// enterAt is enter for the row that was double-clicked. The arrow before a folder only opens it in the tree.
func (a *Area) enterAt(p *place, r tui.MouseResult) bool {
	if !p.browsing() || !strings.HasPrefix(r.Item, `"`) {
		return false
	}
	p.markRow(r.Item)
	return a.enter(p)
}

func (a *Area) newDrives(dirs []api.Dir) *drives {
	list, err := tui.NewList(tui.ListSpec{
		Columns: []tui.Column{{Title: tui.TextFileColName}},
		// Nobody has the key of keyReveal, so there is no filter.
		Keys: tui.ListKeys{
			Up: keyUp, Down: keyDown, PageUp: keyPageUp, PageDown: keyPageDown, First: keyFirst, Last: keyLast,
			Left: keyLeft, Right: keyRight, Enter: keyEnter, Search: keyReveal, Back: tui.ActionBack,
		},
		Empty: textNoMatch,
	}, a.keys, a.text)
	if err != nil {
		panic("the list of drives: " + err.Error())
	}
	list.SetFocused(true)
	items := make([]tui.ListItem, len(dirs))
	for i, d := range dirs {
		items[i] = tui.ListItem{ID: tui.ItemID(strconv.Itoa(i)), Cells: []string{d.Name}}
	}
	_ = list.SetItems(items)
	return &drives{dirs, list}
}

func (a *Area) driveKey(p *place, msg tea.KeyPressMsg) {
	if open, _ := p.drives.list.Update(msg); open != "" {
		a.openDrive(p, open)
	}
}

func (a *Area) openDrive(p *place, id tui.ItemID) {
	if i, err := strconv.Atoi(string(id)); err == nil && i < len(p.drives.dirs) {
		a.leave(p, p.drives.dirs[i].Path)
	}
}

func (a *Area) viewDrives(g *page, d *drives) {
	a.pathBar(g, a.at)
	g.lines = append(g.lines, look.Divider(g.width)...)
	view, targets := d.list.View(a.iconStyles(), g.width, g.room())
	g.body(view, targets)
}
