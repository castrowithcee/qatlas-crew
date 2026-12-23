package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestCellSizeGoesToTheServer(t *testing.T) {
	f := start(t, 100, 30, nil)
	sent := func(cell string) {
		t.Helper()
		got := f.requests()
		if len(got) != 1 || !strings.HasPrefix(got[0], api.MethodClientResize) || !strings.Contains(got[0], cell) {
			t.Errorf("requests %q, want one resize with %s", got, cell)
		}
	}

	// A terminal that has to be asked answers after the change of the window.
	f.model.cell.query = true
	f.raws = nil
	f.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	if len(f.raws) != 1 || f.raws[0] != "\x1b[16t\x1b[14t" {
		t.Fatalf("asked %q", f.raws)
	}
	f.send(uv.PixelSizeEvent{Width: 900, Height: 600})
	sent(`"cell":{"width":9,"height":20}`)
	f.send(uv.CellSizeEvent{Width: 10, Height: 21})
	sent(`"cell":{"width":10,"height":21}`)
	f.send(uv.PixelSizeEvent{Width: 900, Height: 600})
	if got := f.requests(); len(got) != 0 {
		t.Errorf("requests %q, the named cell size counts", got)
	}

	// What the system knows goes along with the new grid in one request.
	f.model.cell.window = func() (int, int) { return 1100, 640 }
	f.send(tea.WindowSizeMsg{Width: 110, Height: 32})
	sent(`"cell":{"width":10,"height":20}`)
}
