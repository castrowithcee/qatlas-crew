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

func (f *fixture) framed() *fixture {
	f.t.Helper()
	f.server.Frame(state.Framing{Borders: state.FrameAlways})
	testutil.WaitFor(f.t, deadline, "the framing", func() bool { f.settle(); return f.client.Framing().Framed() })
	return f
}

func TestPanesWithoutScrollbars(t *testing.T) {
	f := start(t, wide, 25, panes).framed()
	for _, tile := range f.model.tiles(f.model.layout()) { // text up to the right edge
		s := clienttest.Screen(tile.inner.Width, tile.inner.Height, strings.Repeat("x", tile.inner.Width))
		s.Scroll.Total = 200
		f.server.Show(tile.id, s)
	}
	f.settle()
	for _, tile := range f.model.tiles(f.model.layout()) {
		if tile.screen == nil || tile.bar.Width != 0 {
			t.Errorf("%s has a scrollbar", tile.id)
		}
	}
	f.snapshot("panes_no_scrollbars")
}

func TestAgentLabelsOnBorders(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.framed()
	id := f.paneIDs()[0]
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: "claude", Title: "the task", Dir: "/w/site"})
	f.settle()
	upper := func() string { return strings.Split(f.model.View().Content, "\n")[2] }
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
