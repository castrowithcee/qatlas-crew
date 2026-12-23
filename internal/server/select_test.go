package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestDraggedSelectionEndsWithItsClient(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	other := s.connect()
	term.print(t, "\x1b[?1049h\x1b[Htime 10:00")
	c.waitScreen(pane, "10:00")
	text := func() string {
		var out api.SelectionText
		other.must(api.MethodPaneSelection, api.Target{ID: pane}, &out)
		return out.Text
	}
	at := func(col int) api.PaneCell { return api.PaneCell{Pane: pane, Col: col} }
	c.must(api.MethodPaneSelectWord, api.PaneSelectWord{PaneCell: at(0), Drag: true}, nil)
	c.must(api.MethodPaneSelectExtend, at(9), nil)
	term.print(t, "\x1b[Htime 10:01")
	c.waitScreen(pane, "10:01")
	if got := text(); got != "time 10:01" {
		t.Errorf("selection %q", got)
	}
	c.conn.Close()
	testutil.WaitFor(t, deadline, "the end of the selection", func() bool { return text() == "" })
}
