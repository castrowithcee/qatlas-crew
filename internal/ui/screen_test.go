package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func onePane(s *state.Session) { s.NewSpace("one", "") }

// panes makes a tab with a pane on the left and two on the right.
func panes(s *state.Session) {
	sp, _ := s.FindSpace(s.NewSpace("one", ""))
	first := sp.Tabs[0].PaneIDs()[0]
	second, _ := s.SplitPane(first, state.Right, 0)
	_, _ = s.SplitPane(second, state.Down, 0)
}

// show fills a pane as its program would, which has a column less for the
// scrollbar.
func (f *fixture) show(id state.ID, change func(*proto.Screen), lines ...string) {
	f.t.Helper()
	for _, t := range f.model.tiles(f.model.layout()) {
		if t.id == id {
			s := clienttest.Screen(t.inner.Width-1, t.inner.Height, lines...)
			if change != nil {
				change(&s)
			}
			f.server.Show(id, s)
			f.settle()
			return
		}
	}
	f.t.Fatalf("pane %s is not on the screen", id)
}

func cursorAt(x, y uint16) func(*proto.Screen) {
	return func(s *proto.Screen) { s.Cursor = proto.Cursor{X: x, Y: y, Visible: true} }
}

func TestOnePaneHasNoFrame(t *testing.T) {
	f := start(t, 30, 7, onePane)
	f.show(f.client.Focused(), func(s *proto.Screen) {
		s.Cursor = proto.Cursor{X: 2, Y: 4, Visible: true, Blinking: true, Shape: proto.CursorBar}
		red := proto.Color{Kind: proto.ColorIndexed, A: 1}
		s.Cells[0].Attrs, s.Cells[0].Fg = proto.AttrBold|proto.AttrItalic, red
		s.Cells[1].Bg = proto.Color{Kind: proto.ColorRGB, A: 10, B: 20, C: 30}
		s.Cells[2].Attrs, s.Cells[2].Underline = proto.AttrUnderline, proto.UnderlineCurly
		s.Cells[2].UnderlineColor = proto.Color{Kind: proto.ColorIndexed, A: 200}
		s.Cells[3].Attrs = proto.AttrInverse | proto.AttrStrike | proto.AttrFaint
	}, "styled text", "", "$ ls", "", "$")
	f.snapshot("one_pane")
}

// Programs erase whole areas in a color.
func TestColoredAreas(t *testing.T) {
	f := start(t, 30, 7, onePane)
	f.show(f.client.Focused(), func(s *proto.Screen) {
		cols := int(s.Cols)
		for i := range s.Cells {
			switch x, y := i%cols, i/cols; {
			case y == 0:
				s.Cells[i].Bg = proto.Color{Kind: proto.ColorIndexed, A: 4}
			case y < 4 && x > 3 && x < 20:
				s.Cells[i].Bg = proto.Color{Kind: proto.ColorRGB, A: 30, B: 30, C: 46}
			}
		}
	}, " Title", "", "      a card")
	f.snapshot("colored_areas")
}

func TestSplitTab(t *testing.T) {
	f := start(t, 60, 13, panes)
	ids := f.paneIDs()
	f.server.Describe(api.Pane{ID: ids[0], Status: api.StatusRunning, Title: "vim main.go"})
	f.server.Describe(api.Pane{ID: ids[2], Status: api.StatusFailed, Error: "exec: \"nope\":\x1b[2J not\tfound\nin PATH"})
	f.show(ids[0], cursorAt(3, 1), "left", "pane")
	f.show(ids[1], cursorAt(1, 1), "upper right")
	f.snapshot("split")

	f.server.Change(func(s *state.Session) {
		if err := s.RenamePane(ids[0], "editor"); err != nil {
			t.Error(err)
		}
	})
	f.on("pane:" + string(ids[1]))
	f.server.Change(func(s *state.Session) { // as "qcrew pane zoom" does it
		if err := s.ToggleZoom(ids[1]); err != nil {
			t.Error(err)
		}
	})
	f.settle()
	f.show(ids[1], cursorAt(1, 1), "upper right, zoomed")
	f.snapshot("zoom")
}

func TestFailedPaneStartsAgain(t *testing.T) {
	f := start(t, 60, 13, panes)
	ids := f.paneIDs()
	f.server.Describe(api.Pane{ID: ids[2], Status: api.StatusFailed, Retry: true,
		Error: "the saved folder /mnt/drive\x1b[2J is not available"})
	f.settle()
	f.snapshot("failed_retry")
	f.server.Requests()

	f.send(keys("enter")...)
	f.want(`pane.key {"pane":"` + string(ids[0]) + `","key":{"code":1,"from_bytes":true}}`)
	f.on("retry:" + string(ids[2]))
	f.send(keys("enter")...)
	retry := `pane.retry {"id":"` + string(ids[2]) + `"}`
	f.want(`pane.focus {"id":"`+string(ids[2])+`"}`, retry, retry)
}

func TestLongTitle(t *testing.T) {
	f := start(t, 60, 9, panes)
	ids := f.paneIDs()
	long := strings.Repeat("長い title ", 8)
	f.server.Describe(api.Pane{ID: ids[0], Status: api.StatusRunning, Title: long})
	f.server.Describe(api.Pane{ID: ids[1], Status: api.StatusRunning, Title: "\x1b]0;evil\x07" + long})
	f.snapshot("long_title")
	f.send(tea.WindowSizeMsg{Width: 9, Height: 7})
	f.settle()
	f.snapshot("tiny")
}

// No character may move what comes after it, whatever width the terminal
// gives it.
func TestWideCharacters(t *testing.T) {
	lines := []string{"漢字|かな|", "e\u0301|n\u0303|", "👍|👩\u200d💻|", "あ" + strings.Repeat("い", 13), "ab"}
	odd := func(s *proto.Screen) {
		row := s.Cells[4*int(s.Cols):]
		row[2] = proto.Cell{Text: "\u202eab"}                  // reorders
		row[3] = proto.Cell{Text: "\x1b"}                      // would act
		row[4] = proto.Cell{Text: "漢"}                         // wider than the server says
		row[5] = proto.Cell{Text: "x", Attrs: proto.AttrWide}  // narrower
		row[7] = proto.Cell{Text: "\u200b"}                    // nothing to see
		row[8] = proto.Cell{Text: "🇩"}                         // half of
		row[9] = proto.Cell{Text: "🇪", Attrs: proto.AttrWide}  // a flag
		row[11] = proto.Cell{Text: "|"}                        //
		row[26] = proto.Cell{Text: "尾", Attrs: proto.AttrWide} // cut off
	}
	f := start(t, 28, 7, onePane)
	f.show(f.client.Focused(), odd, lines...)
	f.snapshot("wide_wc")
	f.send(tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset})
	f.snapshot("wide_grapheme")

	f = start(t, 28, 11, panes)
	f.show(f.paneIDs()[0], nil, lines...)
	f.snapshot("wide_split")
}

func TestScrollbarAndSelection(t *testing.T) {
	f := start(t, 40, 13, panes)
	ids := f.paneIDs()
	scrolled := func(offset uint32) func(*proto.Screen) {
		return func(s *proto.Screen) { s.Scroll = proto.Scroll{Offset: offset, Total: 40} }
	}
	f.show(ids[0], scrolled(10), "focused")
	f.show(ids[1], scrolled(0), "other")
	f.snapshot("scrollbar")

	f.show(ids[0], func(s *proto.Screen) {
		s.Selection = proto.Selection{Active: true, StartX: 6, StartY: 0, EndX: 4, EndY: 2}
	}, "first line", "second", "third line", "fourth")
	f.snapshot("selection")
}

func TestScreenOfAnotherSize(t *testing.T) {
	f := start(t, 20, 7, panes)
	id := f.paneIDs()[0]
	f.server.Show(id, clienttest.Screen(40, 12, strings.Repeat("0123456789", 4), "漢漢漢漢漢漢漢漢"))
	f.settle()
	f.snapshot("larger")
	f.server.Show(id, clienttest.Screen(3, 1, "abc"))
	f.settle()
	f.snapshot("smaller")
}
