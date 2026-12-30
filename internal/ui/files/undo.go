package files

import (
	"fmt"
	"path"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// undoMsg is the choice "Undo" of a menu.
type undoMsg struct{}

// offerUndo shows the hint that takes back the change id, which the connection c has made. An older server names none.
func (a *base) offerUndo(c *client.Client, id, said string) {
	if id != "" && c.Can(proto.CapFilesUndo) {
		a.host.OfferUndo(c, ui.UndoOffer{ID: id, Said: said})
	}
}

// movedSaid says what a move has done on the file system. What went to another one is not part of its undo.
func movedSaid(entries []api.EntryMoved, into string, replace bool) string {
	var names []string
	for _, e := range entries {
		if e.Status == api.FileMoved {
			names = append(names, path.Base(e.Path))
		}
	}
	said := fmt.Sprintf("%d entries moved", len(names))
	if len(names) == 1 {
		said = names[0] + " moved"
	}
	if into != "" {
		said += " to " + into
	} else {
		said += " to the top folder"
	}
	if replace {
		said += ", replaced files stay gone"
	}
	return said
}
