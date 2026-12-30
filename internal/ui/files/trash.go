package files

import (
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// deleteEntries puts the entries of b into the trash of their machine, or asks before it deletes them on one whose server
// is too old for that.
func (a *Area) deleteEntries(b batch) {
	switch {
	case !a.client.Can(proto.CapFilesTrash):
		a.askRemoveMany(b)
	case len(b.entries) == 0:
		a.tell(b.place, "These names cannot be used.")
	default:
		a.toTrash(b)
	}
}

// deleteEntry is deleteEntries for one entry.
func (a *Area) deleteEntry(t target) {
	switch lines := []string{"Delete " + t.path(t.name) + "?"}; {
	case a.client.Can(proto.CapFilesTrash):
		a.toTrash(batch{place: t.place, root: t.root, dir: t.dir, entries: []batched{{t.name, t.kind}}})
	case t.kind == api.FileKindDir:
		a.countAndAsk(t)
	case t.kind == api.FileKindLink:
		a.confirmDelete(t, append(lines, "Only the link is removed."), false)
	default:
		a.confirmDelete(t, lines, false)
	}
}

// toTrash ignores a second press before the first is answered, which would be about an entry that is gone.
func (a *Area) toTrash(b batch) {
	if a.binning {
		return
	}
	a.binning = true
	if b.place.count() > 0 {
		b.place.unselect()
	}
	c := a.client
	req := api.FilesTrash{FilesAt: api.FilesAt{Root: b.root}, Paths: b.paths()}
	direct(a, api.MethodFilesTrash, req, func(res api.FilesTrashed, err error) {
		a.binning = false
		if err != nil {
			a.tell(b.place, "Could not do that: "+reason(err)+".")
			return
		}
		a.tell(b.place, b.leftOut())
		a.trashed(c, b, res)
		a.refresh(b.place)
	})
}

// trashed offers to take back what went into the trash, and asks about what no trash takes.
func (a *Area) trashed(c *client.Client, b batch, res api.FilesTrashed) {
	var went, stays []batched
	var why, failed []string
	for i, e := range res.Entries[:min(len(res.Entries), len(b.entries))] {
		switch e.Status {
		case api.FileTrashed:
			went = append(went, b.entries[i])
			a.markNeighbor(b.place, target{place: b.place, root: b.root, dir: b.dir, name: b.entries[i].name})
		case api.FileNoTrash:
			stays = append(stays, b.entries[i])
			if !slices.Contains(why, e.Reason) {
				why = append(why, e.Reason)
			}
		default:
			failed = append(failed, e.Path+": "+e.Reason)
		}
	}
	if len(went) > 0 {
		a.offerUndo(c, res.Undo, entriesOf(went)+" moved to the trash")
	}
	switch {
	case len(stays) > 0 && a.shown:
		rest := b
		rest.entries, rest.unnamed, rest.linked = stays, 0, 0
		rest.noTrash, rest.failed = strings.Join(why, ", "), failed
		a.askRemoveMany(rest)
	case len(stays)+len(failed) > 0:
		for _, e := range stays {
			failed = append(failed, b.path(e.name)+": no trash takes it")
		}
		a.report(b.place, "Not deleted", failed)
	}
}

// entriesOf names one entry, or counts several.
func entriesOf(all []batched) string {
	if len(all) == 1 {
		return all[0].name
	}
	return fmt.Sprintf("%d entries", len(all))
}

// forGood are the first lines of the question about entries that no trash takes.
func (b batch) forGood() []string {
	it := "it"
	if len(b.entries) > 1 {
		it = "them"
	}
	return []string{"No trash takes " + entriesOf(b.entries) + ": " + b.noTrash + ".", "Delete " + it + " for good?"}
}
