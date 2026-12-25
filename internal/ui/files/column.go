package files

import "github.com/castrowithcee/qatlas-crew/internal/state"

// NeedsColumn implements ui.ColumnFiller: an open file or editor takes all of it.
func (a *Area) NeedsColumn(space state.ID) bool {
	p := a.places[space]
	return p != nil && (p.file != nil || p.edit != nil)
}
