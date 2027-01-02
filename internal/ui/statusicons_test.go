package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
)

// Bubble Tea leaves out a Sixel picture on the last row of the screen, which is the row of the status line.
func TestStatusLineIconsShowWithEveryProtocol(t *testing.T) {
	for _, protocol := range []tea.ImageProtocol{
		tea.ImageProtocolHalfBlocks, tea.ImageProtocolKitty, tea.ImageProtocolITerm2, tea.ImageProtocolSixel,
	} {
		f := startSyncStatus(t, 160)
		f.agent(f.client.Spaces()[0].Tabs[0], "claude", api.AgentIdle)
		f.send(tea.ImageSupportMsg{Protocol: protocol, CellWidth: 10, CellHeight: 20})
		f.model.takeStands(sourceAt(snippetsource.StateUpToDate, "", f.clock.now()))
		f.startingPreview("")
		f.model.relayout()
		f.settle()
		pictures := protocol == tea.ImageProtocolKitty || protocol == tea.ImageProtocolITerm2
		ids := []string{"status:mouse", "status:sync", "status:snippets", "status:prompt", "status:preview"}
		width := f.model.statusMousePart().at.Width
		f.wantStatusIcons(protocol, pictures, ids...)
		f.passRight(f.client.Focused(), api.RightClickPane)
		f.wantStatusIcons(protocol, pictures, ids...)
		if got := f.model.statusMousePart().at.Width; got != width {
			t.Errorf("%v: the mouse is %d cells wide, then %d", protocol, width, got)
		}
		f.model.do("fullscreen")
		f.settle()
		f.wantStatusIcons(protocol, pictures, append(ids, statusUnfull)...)
	}
}

// wantStatusIcons checks that the icon of each of ids shows, as a picture or else as a glyph.
func (f *fixture) wantStatusIcons(protocol tea.ImageProtocol, pictures bool, ids ...string) {
	f.t.Helper()
	f.settle()
	images := f.model.View().Images
	for _, id := range ids {
		x, y := f.find(id)
		drawn := false
		for _, im := range images {
			drawn = drawn || im.Key == "" && im.X == x+1 && im.Y == y
		}
		glyph := strings.TrimSpace(f.frame().CellAt(x+1, y).Content)
		if drawn != pictures || (glyph == "") != pictures {
			f.t.Errorf("%v, %s: picture %t, glyph %q\n%s", protocol, id, drawn, glyph, f.statusRow())
		}
	}
}
