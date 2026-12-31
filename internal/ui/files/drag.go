package files

import (
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// row is what the list has at a place: an entry, the note of an open folder, the way up, or nothing of these.
type row struct {
	at   ui.Rect
	path []string // below the root, of the entry or the folder with the note
	kind rowKind
}

type rowKind int

const (
	noRow rowKind = iota
	entryRow
	folderNote
	wayUp
)

func (p *place) rowOfItem(item string, at tui.Rect) row {
	r := row{at: ui.Rect(at)}
	switch {
	case item == upRow:
		r.kind = wayUp
		return r
	case strings.HasPrefix(item, noteRow):
		r.kind, item = folderNote, strings.TrimPrefix(item, noteRow)
	case strings.HasPrefix(item, `"`):
		r.kind = entryRow
	default:
		return r
	}
	r.path = p.browser.Dir()
	for item != "" {
		quoted, err := strconv.QuotedPrefix(item)
		if err != nil {
			return row{}
		}
		name, _ := strconv.Unquote(quoted)
		r.path, item = append(r.path, name), strings.TrimPrefix(item[len(quoted):], "/")
	}
	return r
}

// rowAt is the row at x, y, also where its arrow or box is.
func (a *Area) rowAt(p *place, x, y int) row {
	r := a.mouseMap().Hit(x, y)
	item := strings.TrimPrefix(strings.TrimPrefix(r.Item, foldTarget), boxTarget)
	return p.rowOfItem(item, tui.Rect{})
}

// drags has the pointer take the entry along where the drag begins, or all selected ones if it is among them, and
// reports whether it did.
func (a *Area) drags(p *place, g ui.Gesture) bool {
	if g.Kind != ui.DragStart || g.Button != ui.Left || !p.browsing() || p.choosing() {
		return false
	}
	x, y := g.Origin()
	r := a.rowAt(p, x, y)
	if r.kind != entryRow {
		return false
	}
	last := len(r.path) - 1
	b := batch{place: p, root: p.root, dir: r.path[:last]}
	if slices.ContainsFunc(p.browser.Selection(), func(path []string) bool { return slices.Equal(path, r.path) }) {
		b = p.selected()
	} else if e, ok := p.listing(b.dir).find(r.path[last]); ok {
		b.entries = []batched{{e.Name, e.Kind}}
	}
	stays := ""
	if p.holdsArchived(b) {
		stays = "An archive is read only"
	}
	if a.usable(b) {
		a.host.DragFiles(b.at(), stays, g)
	}
	return true
}

// FilesDropAt implements ui.FilesDropper: the folder at x, y, for anything else in an open folder that one, and beside
// the rows the shown folder.
func (a *Area) FilesDropAt(x, y int) ui.FilesDrop {
	p := a.at
	if !p.browsing() || p.choosing() {
		return ui.FilesDrop{Refused: "No folder shows here"}
	}
	t := target{place: p, root: p.root, dir: p.browser.Dir()}
	switch r := a.rowAt(p, x, y); r.kind {
	case wayUp:
		return a.dropAbove(p)
	case folderNote:
		t.dir = r.path
	case entryRow:
		last := len(r.path) - 1
		t.dir = r.path[:last]
		if e, ok := p.listing(t.dir).find(r.path[last]); ok {
			t.name, t.kind = e.Name, e.Kind
		}
	}
	if p.archivedInto(t) {
		return ui.FilesDrop{Refused: "An archive is read only"}
	}
	in := api.FilesAt{Root: p.root, Path: t.folder()}
	return ui.FilesDrop{In: in, At: a.rowsOf(p, in.Path)}
}

// dropAbove is the folder above the shown one.
func (a *Area) dropAbove(p *place) ui.FilesDrop {
	in, dir := api.FilesAt{Root: p.root}, p.browser.Dir()
	if len(dir) > 0 {
		in.Path = keyOf(dir[:len(dir)-1])
	} else {
		in.Root = a.above(p)
	}
	switch {
	case in.Root == "" || in.Root == api.DirDrives && a.client.ServerOS() == "windows":
		return ui.FilesDrop{Refused: "There is no folder above"}
	case p.inArchive(partsOf(in.Path)) && len(dir) > 0:
		return ui.FilesDrop{Refused: "An archive is read only"}
	}
	return ui.FilesDrop{In: in, At: a.rowsWhere(p, func(r row) bool { return r.kind == wayUp })}
}

// rowsOf is where the folder of a path shows: its row with all that is open below it, or the whole list.
func (a *Area) rowsOf(p *place, folder string) ui.Rect {
	if folder != keyOf(p.browser.Dir()) {
		return a.rowsWhere(p, func(r row) bool {
			path := keyOf(r.path)
			return r.kind != wayUp && (path == folder || below(path, folder))
		})
	}
	i := slices.IndexFunc(a.targets, func(t tui.Target) bool { return t.Item == "" && t.Action == "" })
	if i < 0 {
		return ui.Rect{Width: a.width, Height: a.height}
	}
	return ui.Rect(a.targets[i].Rect)
}

// rowsWhere is the part of the list with the rows that are so, which follow each other.
func (a *Area) rowsWhere(p *place, so func(row) bool) (out ui.Rect) {
	for _, t := range a.targets {
		r := p.rowOfItem(t.Item, t.Rect)
		switch {
		case r.kind == noRow || !so(r):
		case out.Height == 0:
			out = r.at
		default:
			out.Height = max(out.Height, r.at.Y+r.at.Height-out.Y)
		}
	}
	return out
}
