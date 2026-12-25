package git

import "github.com/castrowithcee/qatlas-crew/internal/state"

// NeedsColumn implements ui.ColumnFiller: an opened diff or the message editor takes all of it.
func (a *Area) NeedsColumn(space state.ID) bool {
	p := a.places[space]
	if p == nil || len(p.views) == 0 {
		return false
	}
	switch v := p.views[p.view].(type) {
	case *changes:
		return v.opened || v.writing != nil
	case *history:
		return v.commit != nil && v.commit.opened
	}
	return false
}
