package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// The mouse helpers take coordinates of the panes in a wide terminal, which
// start below the tab row and beside the sidebar.
func press(x, y int) tea.Msg { return tea.MouseClickMsg{Button: tea.MouseLeft, X: left + x, Y: y + 1} }
func release(x, y int) tea.Msg {
	return tea.MouseReleaseMsg{Button: tea.MouseLeft, X: left + x, Y: y + 1}
}
func move(x, y int) tea.Msg  { return tea.MouseMotionMsg{Button: tea.MouseLeft, X: left + x, Y: y + 1} }
func hover(x, y int) tea.Msg { return tea.MouseMotionMsg{Button: tea.MouseNone, X: left + x, Y: y + 1} }
func wheel(b tea.MouseButton, x, y int) tea.Msg {
	return tea.MouseWheelMsg{Button: b, X: left + x, Y: y + 1}
}

func (f *fixture) click(x, y int) { f.send(press(x, y), release(x, y)) }

func TestSameButtonNumbers(t *testing.T) {
	for b, want := range map[Button]api.MouseButton{
		None: api.ButtonNone, Left: api.ButtonLeft, Middle: api.ButtonMiddle, Right: api.ButtonRight,
	} {
		if api.MouseButton(b) != want {
			t.Errorf("button %d is %d", b, want)
		}
	}
}

// The screen of these tests: pane 1 has columns 0 to 39, panes 2 and 3 have 40
// to 79, one above the other with the border at row 12.
func TestClickFocuses(t *testing.T) {
	f := start(t, wide, 25, panes)
	ids := f.paneIDs()
	focus := func(id state.ID) string { return fmt.Sprintf(`pane.focus {"id":%q}`, id) }
	f.click(50, 5)
	f.want(focus(ids[1]))
	f.click(50, 6)
	f.want()
	f.click(60, 22) // the frame
	f.want(focus(ids[2]))
	f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: left + 5, Y: 6}, tea.MouseReleaseMsg{Button: tea.MouseRight, X: left + 5, Y: 6})
	f.want() // it only opens the menu
	f.send(keys("esc")...)
	f.send(press(5, 5))
	f.want(focus(ids[0])) // not only on release
}

func TestFrameButtons(t *testing.T) {
	f := start(t, wide, 25, panes)
	ids := f.paneIDs()
	at := func(action string) (x, y int) {
		for _, tile := range f.model.tiles(f.model.layout().panes) {
			for _, s := range tile.buttons() {
				if s.ID == "button:"+action {
					return s.Rect.X - left, s.Rect.Y - 1
				}
			}
		}
		t.Fatalf("no button %s", action)
		return 0, 0
	}
	f.click(at(actZoom))
	f.want(fmt.Sprintf(`pane.zoom {"id":%q}`, ids[0]))
	f.click(at(actZoom))
	f.want(fmt.Sprintf(`pane.zoom {"id":%q}`, ids[0]))
	f.click(at(actClosePane))
	f.want(fmt.Sprintf(`pane.close {"id":%q}`, ids[0]))
	f.click(at(actSplitRight))
	f.want(fmt.Sprintf(`pane.split {"pane":%q,"direction":"right","focus":true}`, f.paneIDs()[0]))
	f.click(at(actSplitDown))
	if got := f.requests(); len(got) != 1 || !strings.Contains(got[0], `"direction":"down"`) {
		t.Errorf("got %v", got)
	}
	x, y := at(actClosePane)
	f.send(press(x, y), move(x-20, y+5), release(x-20, y+5)) // changed one's mind
	f.want()
}

func TestDragBorder(t *testing.T) {
	f := start(t, wide, 25, panes)
	ids := f.paneIDs()
	ratio := func(id state.ID, side, r string) string {
		return fmt.Sprintf(`pane.ratio {"pane":%q,"side":%q,"ratio":%s}`, id, side, r)
	}
	f.send(press(39, 5), move(41, 5)) // the left of its two columns
	f.want(ratio(ids[0], "right", "0.525"))
	f.send(move(44, 5), move(46, 5), move(47, 5))
	f.want() // too soon
	f.clock.advance(ratioInterval)
	f.send(ratioMsg{})
	f.want(ratio(ids[0], "right", "0.6")) // the last one
	f.send(move(50, 5), release(51, 5))
	f.want(ratio(ids[0], "right", "0.65")) // the end counts at once
	f.clock.advance(ratioInterval)
	f.send(ratioMsg{})
	f.want()

	f.send(press(70, 12), move(70, 0))
	f.want(ratio(ids[1], "down", "0")) // stays within the tab
	f.send(release(70, 0))
	f.want()
}

func TestDoubleClickBorderEvensRow(t *testing.T) {
	f := start(t, wide, 25, panes)
	f.click(39, 5)
	f.click(39, 5)
	f.want(fmt.Sprintf(`pane.even {"pane":%q,"side":"right"}`, f.paneIDs()[0]))
}

func TestScrollbarGestures(t *testing.T) {
	f := start(t, wide, 25, panes)
	id := f.paneIDs()[0]
	scrollTo := func(offset int) string { return fmt.Sprintf(`pane.scroll_to {"pane":%q,"offset":%d}`, id, offset) }
	f.show(id, func(s *proto.Screen) { s.Scroll = proto.Scroll{Total: 220} }) // 21 rows, the thumb has 2
	const bar = 38
	f.click(bar, 1)
	f.want(scrollTo(199))
	f.click(bar, 21) // on the thumb
	f.want()
	f.send(press(bar, 21), move(bar, 20), move(bar+5, 11))
	f.want(scrollTo(10), scrollTo(105))
	f.send(move(bar, 10), release(bar, 0))
	f.want(scrollTo(115), scrollTo(199))
}

func TestScrollbar(t *testing.T) {
	for _, total := range []int{0, 24, 25, 100, 100000} {
		for _, track := range []int{0, 1, 2, 24} {
			s := &proto.Screen{Rows: 24, Status: proto.Status{Scroll: proto.Scroll{Total: uint32(total)}}}
			end := newScrollbar(tile{screen: s}, track)
			s.Scroll.Offset = uint32(end.hidden)
			begin := newScrollbar(tile{screen: s}, track)
			if end.hidden == 0 || track == 0 {
				continue
			}
			if begin.top != 0 || end.top+end.length != track || end.length < 1 {
				t.Errorf("%d rows on %d: thumb from %+v to %+v", total, track, begin, end)
			}
			if track > end.length && (end.offsetAt(0) != end.hidden || end.offsetAt(track) != 0) {
				t.Errorf("%d rows on %d: ends at %d and %d", total, track, end.offsetAt(0), end.offsetAt(track))
			}
		}
	}
}

func TestMouseGoesToTheProgram(t *testing.T) {
	f := start(t, wide, 25, onePane)
	id := f.client.Focused()
	event := func(rest string) string { return fmt.Sprintf(`pane.mouse {"pane":%q,%s}`, id, rest) }
	f.show(id, nil)
	f.click(3, 4)
	f.want() // the program does not want it
	f.send(wheel(tea.MouseWheelUp, 3, 4), wheel(tea.MouseWheelRight, 3, 4))
	f.want(event(`"button":4,"col":3,"row":4`), event(`"button":7,"col":3,"row":4`)) // the server decides

	mode := func(m proto.MouseMode) {
		f.show(id, func(s *proto.Screen) { s.Mouse = m })
	}
	mode(proto.MouseButtons)
	f.send(hover(1, 1), press(3, 4), move(90, 30), release(90, 30))
	f.want(event(`"button":1,"col":3,"row":4`), event(`"action":2,"button":1,"col":78,"row":22`),
		event(`"action":1,"button":1,"col":78,"row":22`))
	mode(proto.MouseMotion)
	f.send(hover(1, 1))
	f.want(event(`"action":2,"col":1,"row":1`))
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: left + 1, Y: 2, Mod: tea.ModCtrl})
	// Without a link under the pointer the program gets Ctrl+click as well.
	got := f.requests()
	if len(got) != 2 || !strings.HasPrefix(got[0], api.MethodPaneLink) || got[1] != event(`"button":1,"mods":2,"col":1,"row":1`) {
		t.Errorf("got %v", got)
	}
}

func TestWheelFocuses(t *testing.T) {
	f := start(t, wide, 25, panes)
	id := f.paneIDs()[1]
	f.server.Show(id, clienttest.Screen(37, 10))
	f.settle()
	f.send(wheel(tea.MouseWheelDown, 50, 5))
	f.want(fmt.Sprintf(`pane.focus {"id":%q}`, id), fmt.Sprintf(`pane.mouse {"pane":%q,"button":5,"col":9,"row":4}`, id))
}

// A click right after a request that changes the layout means the new layout.
func TestClickAfterSplitMeansTheNewLayout(t *testing.T) {
	f := start(t, wide, 25, onePane)
	first := f.client.Focused()
	f.send(keys("ctrl+b", "v")...)
	f.click(5, 5)
	f.want(fmt.Sprintf(`pane.split {"pane":%q,"direction":"right","focus":true}`, first), fmt.Sprintf(`pane.focus {"id":%q}`, first))
}
