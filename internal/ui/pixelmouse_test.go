package ui

import (
	"bytes"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func TestPixelReportsBecomeCells(t *testing.T) {
	f := start(t, wide, 30, nil)
	report := func(v ansi.ModeSetting) {
		f.send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: v})
	}
	f.model.cell.size = state.Cell{Width: 10, Height: 20}
	report(ansi.ModeReset) // the terminal can do it

	ev := Event{Kind: Motion, X: 7, Y: 3}
	f.model.toCells(&ev)
	if ev.X != 7 || ev.Offset.Cell.Width != 0 {
		t.Fatalf("converted before the mode is on: %+v", ev)
	}

	report(ansi.ModeSet)
	ev = Event{Kind: Motion, X: 73, Y: 65}
	f.model.toCells(&ev)
	if ev.X != 7 || ev.Y != 3 || ev.Offset.X != 3 || ev.Offset.Y != 5 || !ev.Repeat {
		t.Errorf("got %+v", ev)
	}
	ev = Event{Kind: Press, X: wide*10 + 4, Y: 30 * 20}
	f.model.toCells(&ev)
	if ev.X != wide-1 || ev.Y != 29 || ev.Offset.X != 9 || ev.Offset.Y != 19 {
		t.Errorf("past the grid: %+v", ev)
	}

	report(ansi.ModeReset)
	checkCellsAgain(t, f)
}

// checkCellsAgain expects cells after the mode is off, and the reset at the end.
func checkCellsAgain(t *testing.T, f *fixture) {
	t.Helper()
	ev := Event{Kind: Press, X: 7, Y: 3}
	f.model.toCells(&ev)
	if ev.X != 7 || ev.Y != 3 || ev.Offset.Cell.Width != 0 {
		t.Errorf("converted after the mode is off: %+v", ev)
	}

	var out bytes.Buffer
	f.model.restoreMouse(&out)
	if !strings.Contains(out.String(), "\x1b[?1016l") {
		t.Errorf("restored with %q", out.String())
	}
}

func TestPixelMouseFollowsThePane(t *testing.T) {
	f := start(t, wide, 30, nil)
	f.model.cell.size = state.Cell{Width: 10, Height: 20}
	_, tab := f.client.Tab()
	id := tab.Layout()[0].Pane
	screen := proto.Screen{Revision: 1, Cols: 80, Rows: 28, Cells: make([]proto.Cell, 80*28),
		Status: proto.Status{Mouse: proto.MouseButtons, MousePixels: true}}
	f.raws = nil
	f.send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeReset})
	f.server.Show(id, screen)
	f.settle()
	if got := strings.Join(f.raws, ""); got != "\x1b[?1016h\x1b[?1016$p" {
		t.Fatalf("switched on with %q", got)
	}
	f.send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeSet})
	f.server.Requests()
	tile := f.model.tiles(f.model.layout().panes)[0]
	x, y := (tile.inner.X+2)*10+3, (tile.inner.Y+1)*20+5
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
	want := `"col":2,"row":1,"offset":{"x":3,"y":5,"cell":{"width":10,"height":20}}`
	if got := strings.Join(f.requests(), "\n"); !strings.Contains(got, want) {
		t.Errorf("requests %q, want %s", got, want)
	}

	f.raws = nil
	screen.Revision, screen.MousePixels = 2, false
	f.server.Show(id, screen)
	f.settle()
	if got := strings.Join(f.raws, ""); got != "\x1b[?1016l\x1b[?1016$p" {
		t.Errorf("switched off with %q", got)
	}
}

func TestPixelMouseStaysOffWithoutSupport(t *testing.T) {
	f := start(t, wide, 30, nil)
	f.model.cell.size = state.Cell{Width: 10, Height: 20}
	f.raws = nil
	f.send(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeNotRecognized},
		tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgrPixel, Value: ansi.ModeSet})
	var out bytes.Buffer
	f.model.restoreMouse(&out)
	if f.model.pixels.on || len(f.raws) != 0 || out.Len() != 0 {
		t.Errorf("on %v, sent %q and %q", f.model.pixels.on, f.raws, out.String())
	}
}
