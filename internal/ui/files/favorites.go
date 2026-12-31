package files

import (
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// favoriteChoices add the marked entry to the favorites, or take it out.
func (a *Area) favoriteChoices(t target) []ui.Choice {
	if t.name == "" {
		return nil
	}
	e, ok := t.place.listing(t.dir).find(t.name)
	if !ok {
		return nil
	}
	return a.host.FavoriteChoices(t.at(), e.Kind == api.FileKindDir || e.OpenDir)
}

// MarkEntry implements ui.EntryMarker.
func (a *Area) MarkEntry(path string) { a.at.markName, a.at.openMarked = path, false }
