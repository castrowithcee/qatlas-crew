package files

import (
	"path"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// What a server lists of an archive can only be read, and no method that changes files takes a path in one.

// archiveNote says why a change in an archive is not tried.
const archiveNote = "An archive is read only. Unpack it to change something."

// archiveSize marks an archive for iconOf and the drawing: the browser shows no size of a folder.
const archiveSize = -1

// expandable makes the entry of the browser for an archive one that opens like a folder.
func expandable(e api.FileEntry) bool { return e.Archive && (e.Kind != api.FileKindLink || !e.OpenDir) }

// inArchive reports that the folder dir below the root is an archive or lies in one.
func (p *place) inArchive(dir []string) bool {
	if p.browser == nil {
		return false
	}
	if p.list.readOnly {
		return true
	}
	for i := len(p.browser.Dir()); i < len(dir); i++ {
		if e, ok := p.listing(dir[:i]).find(dir[i]); ok && expandable(e) {
			return true
		}
	}
	return false
}

// openArchive reports that the entry of t is an archive that is open, so what goes into it would go into the archive.
func (p *place) openArchive(t target) bool {
	if t.name == "" || !p.open[t.path(t.name)] {
		return false
	}
	e, ok := p.listing(t.dir).find(t.name)
	return ok && expandable(e)
}

// holdsArchived reports that an entry of b lies in an archive.
func (p *place) holdsArchived(b batch) bool {
	for _, e := range b.entries {
		if dir := path.Dir(b.path(e.name)); dir != "." && p.inArchive(partsOf(dir)) {
			return true
		}
	}
	return false
}

// refused says why nothing happens if that is so.
func (a *Area) refused(p *place, inArchive bool) bool {
	if inArchive {
		a.tell(p, archiveNote)
	}
	return inArchive
}

// refusedInto is refused for what puts new entries beside t or into it.
func (a *Area) refusedInto(t target) bool {
	p := t.place
	if p.unsure && !a.filtered(p) {
		a.apply(p) // only that tells whether the archive is still open
	}
	return a.refused(p, p.archivedInto(t))
}

// archivedInto reports that what is put beside t or into it would go into an archive.
func (p *place) archivedInto(t target) bool {
	return p.inArchive(partsOf(t.folder())) || p.openArchive(t)
}

// archiveChoices are those of the menu for an entry in an archive, or for the note of an open one.
func (a *Area) archiveChoices(t target) []ui.Choice {
	var out []ui.Choice
	if t.name != "" {
		out = append(out, ui.Choice{Label: "Open", Msg: opMsg{t, opOpen}, As: "Open entry"}, ui.Choice{},
			ui.Choice{Label: "Copy", Msg: opMsg{t, opCopy}})
		if a.host.CanSend() {
			out = append(out, ui.Choice{Label: "Send to", Msg: opMsg{t, opSend}})
		}
		if a.host.Elsewhere() != "" {
			out = append(out, ui.Choice{Label: "Download", Msg: opMsg{t, opDownload}})
		}
		// Only the first of these, a terminal cannot go to a path in an archive.
		copyPath := a.host.PathChoices(t.at())[0]
		copyPath.Msg = opMsg{t, opCopyPath}
		out = append(out, ui.Choice{}, copyPath, ui.Choice{})
	}
	for _, c := range a.viewChoices(t) {
		if m, ok := c.Msg.(opMsg); !ok || m.what != opUsage {
			out = append(out, c)
		}
	}
	return out
}
