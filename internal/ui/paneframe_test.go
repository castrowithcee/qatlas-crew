package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func framedBy(t *testing.T, framing state.Framing) *fixture {
	t.Helper()
	f := start(t, wide, 25, panes)
	f.server.Frame(framing)
	testutil.WaitFor(t, deadline, "the framing", func() bool {
		f.settle()
		return f.client.Framing() == framing
	})
	return f
}

// fill shows in each pane text that reaches its right edge.
func (f *fixture) fill(column int) {
	f.t.Helper()
	for _, t := range f.model.tiles(f.model.layout().panes) {
		line := strings.Repeat("x", t.inner.Width-column)
		s := clienttest.Screen(t.inner.Width-column, t.inner.Height, line)
		s.Scroll.Total = 200
		f.server.Show(t.id, s)
	}
	testutil.WaitFor(f.t, deadline, "the screens", func() bool {
		f.settle()
		for _, t := range f.model.tiles(f.model.layout().panes) {
			if t.screen == nil || int(t.screen.Cols) != t.inner.Width-column {
				return false
			}
		}
		return true
	})
}

func TestPaneFramings(t *testing.T) {
	for name, framing := range map[string]state.Framing{
		"panes_shared_lines": {NoGaps: true},
		"panes_no_outer":     {NoOuter: true},
		"panes_inner_lines":  {NoOuter: true, NoGaps: true},
		"panes_no_borders":   {Borders: state.FrameOff},
		"panes_no_lines":     {Borders: state.FrameOff, NoGaps: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := framedBy(t, framing)
			f.fill(1)
			f.snapshot(name)
		})
	}
}

func TestPanesWithoutScrollbars(t *testing.T) {
	f := framedBy(t, state.Framing{})
	f.fill(0)
	for _, tile := range f.model.tiles(f.model.layout().panes) {
		if tile.bar.Width != 0 {
			t.Errorf("%s has a scrollbar", tile.id)
		}
	}
	f.snapshot("panes_no_scrollbars")
}

func TestBorderDragPlaces(t *testing.T) {
	area := Rect{2, 1, 20, 10}
	b := state.Border{Side: state.Right, Area: state.Rect{W: 20, H: 10}, Pos: 10}
	for framing, want := range map[state.Framing]Rect{
		{}:                                      {11, 1, 2, 10},
		{NoGaps: true}:                          {12, 1, 1, 10},
		{Borders: state.FrameOff}:               {11, 1, 1, 10},
		{Borders: state.FrameOff, NoGaps: true}: {},
	} {
		if got, ok := borderRect(area, b, framing); got != want || ok != (want.Width > 0) {
			t.Errorf("%+v: %v", framing, got)
		}
	}
}

func TestAgentLabelsOnBorders(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.server.Change(func(s *state.Session) {
		_, _ = s.SplitPane(s.Spaces[0].Tabs[0].PaneIDs()[0], state.Right, 0)
	})
	f.settle()
	id := f.paneIDs()[0]
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: "claude", Title: "the task", Dir: "/w/site"})
	f.settle()
	upper := func() string { return strings.Split(f.model.View().Content, "\n")[1] }
	if got := upper(); !strings.Contains(got, "claude · /w/site") || strings.Contains(got, "the task") {
		t.Fatalf("by default %q", got)
	}
	if err := os.WriteFile(path, []byte(settingsFile+"show_agent_labels_on_pane_borders: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.model.reloadConfig()
	f.settle()
	if got := upper(); !strings.Contains(got, "the task") || strings.Contains(got, "claude") {
		t.Errorf("after the reload %q", got)
	}
}
