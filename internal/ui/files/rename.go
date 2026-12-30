package files

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// renaming are the selected entries that get other names: also those in a selected folder, but none that is only seen
// through a selected link.
func (p *place) renaming() batch {
	b := p.picked()
	all := b.entries
	b.entries = nil
	var links []string
	for _, e := range all { // a folder comes right before what it holds
		if slices.ContainsFunc(links, func(l string) bool { return below(e.name, l) }) {
			b.linked++
			continue
		}
		if e.kind == api.FileKindLink {
			links = append(links, e.name)
		}
		b.entries = append(b.entries, e)
	}
	return b
}

// lineable reports whether a line of the editor holds name as it is.
func lineable(name string) bool {
	return utf8.ValidString(name) && !strings.ContainsFunc(name, unicode.IsControl) && tui.Escape(name) == name
}

// renameSelected asks for the names of the selected entries, one as for the marked entry.
func (a *Area) renameSelected(p *place) {
	b := p.renaming()
	if !a.usable(b) {
		return
	}
	if len(b.entries) == 1 {
		e := b.entries[0]
		dir := partsOf(path.Dir(b.path(e.name)))
		a.operate(opMsg{target{place: p, root: b.root, dir: dir, name: path.Base(e.name), kind: e.kind}, opRename})
		return
	}
	if !a.client.Can(proto.CapFilesRenameMany) {
		a.host.Outdated("Renaming several entries at once")
		return
	}
	names := make([]string, len(b.entries))
	for i, e := range b.entries {
		if names[i] = path.Base(e.name); !lineable(names[i]) {
			a.tell(p, "A line cannot hold the name "+tui.Escape(names[i])+". Rename that entry by itself.")
			return
		}
	}
	a.tell(p, b.leftOut())
	c := a.client
	a.host.RenameMany(names, func(typed []string, done func(string) bool) {
		if slices.Equal(typed, names) {
			done("")
			return
		}
		req := api.FilesRenameMany{FilesAt: api.FilesAt{Root: b.root}}
		for i, path := range b.paths() {
			req.Entries = append(req.Entries, api.EntryName{Path: path, Name: typed[i]})
		}
		c.Call(api.MethodFilesRenameMany, req, func(raw json.RawMessage, err error) {
			var res api.FilesRenamed
			if err == nil {
				err = json.Unmarshal(raw, &res)
			}
			if err != nil {
				if !done(manyFailure(err) + ".") {
					a.tell(p, "Could not do that: "+manyFailure(err)+".")
				}
				return
			}
			done("")
			p.unselect()
			a.renamedMany(p, res)
			a.offerUndo(c, res.Undo, renamedSaid(res))
			a.refresh(p)
		})
	})
}

func renamedSaid(res api.FilesRenamed) string {
	n := 0
	for _, e := range res.Entries {
		if path.Base(e.To) != path.Base(e.Path) {
			n++
		}
	}
	if n == 1 {
		return "1 entry renamed"
	}
	return fmt.Sprintf("%d entries renamed", n)
}

// renamedMany keeps open what has another path now and names every entry that does not have its new name.
func (a *Area) renamedMany(p *place, res api.FilesRenamed) {
	var moved []transfer.Moved
	var failed []string
	for _, e := range res.Entries {
		if e.To != e.Path {
			moved = append(moved, transfer.Moved{From: e.Path, To: e.To})
		}
		if e.Status != api.FileDoneRenaming {
			failed = append(failed, e.Path+": "+e.Reason)
		}
	}
	a.movedAll(res.Root, moved)
	a.tell(p, "")
	if len(failed) > 0 {
		a.report(p, "Not renamed", failed)
	}
}
