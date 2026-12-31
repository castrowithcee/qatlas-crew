package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// shown starts with the panes of panes in frames, all of them with a screen. Pane 1
// has its cells from column 1 and row 1 on, 37 by 22.
func shown(t *testing.T, edit func(*proto.Screen)) (*fixture, []state.ID) {
	t.Helper()
	f := start(t, wide, 26, panes).framed()
	ids := f.paneIDs()
	for _, id := range ids {
		s := clienttest.Screen(37, 22, "see https://example.invalid/x")
		if edit != nil {
			edit(&s)
		}
		f.server.Show(id, s)
	}
	testutil.WaitFor(t, deadline, "the screens", func() bool {
		f.send(wakeMsg{})
		return !slices.ContainsFunc(ids, func(id state.ID) bool { return f.client.Screen(id) == nil })
	})
	f.settle()
	f.server.Requests()
	return f, ids
}

func begin(id state.ID, col, row int) string {
	return fmt.Sprintf(`pane.select_begin {"pane":%q,"col":%d,"row":%d,"drag":true}`, id, col, row)
}

func extend(id state.ID, col, row int) string {
	return fmt.Sprintf(`pane.select_extend {"pane":%q,"col":%d,"row":%d}`, id, col, row)
}

func target2(method string, id state.ID) string { return fmt.Sprintf(`%s {"id":%q}`, method, id) }

func scrolled(id state.ID, lines int) string {
	return fmt.Sprintf(`pane.scroll {"pane":%q,"lines":%d}`, id, lines)
}

func (f *fixture) wantCopies(want ...string) {
	f.t.Helper()
	f.settle()
	if !slices.Equal(f.copies, want) {
		f.t.Errorf("copied %q, want %q", f.copies, want)
	}
	if !slices.Equal(f.local, want) {
		f.t.Errorf("copied %q on this machine, want %q", f.local, want)
	}
	f.copies, f.local = nil, nil
}

func TestDragSelectsAndCopies(t *testing.T) {
	f, ids := shown(t, nil)
	f.server.Selected("see https")
	f.send(press(1, 1))
	f.want()
	f.send(move(5, 1))
	f.want(begin(ids[0], 0, 0), extend(ids[0], 4, 0))
	f.send(release(9, 2))
	f.want(extend(ids[0], 8, 1), target2(api.MethodPaneSelection, ids[0]))
	f.wantCopies("see https")
	// It stays marked until a click, which alone selects and copies nothing.
	f.click(5, 5)
	f.want(target2(api.MethodPaneSelectClear, ids[0]))
	f.clock.advance(2 * DoubleClickWindow)
	f.click(5, 5)
	f.want()
	f.wantCopies()
}

func TestDoubleClickSelectsTheWord(t *testing.T) {
	f, ids := shown(t, nil)
	f.server.Selected("see")
	word := fmt.Sprintf(`pane.select_word {"pane":%q,"col":1,"row":0,"drag":true}`, ids[0])
	f.click(2, 1)
	f.want()
	f.click(2, 1)
	f.want(word, target2(api.MethodPaneSelection, ids[0]))
	f.wantCopies("see")
	f.clock.advance(time.Second)
	f.want()
	f.press("ctrl+c") // copied already, so the key is for the program
	if got := f.requests(); len(got) < 2 || got[0] != target2(api.MethodPaneSelectClear, ids[0]) ||
		!strings.HasPrefix(got[1], api.MethodPaneKey) {
		t.Errorf("ctrl+c after copying: %v", got)
	}
}

func TestDoubleClickHeldDragsByWords(t *testing.T) {
	f, ids := shown(t, nil)
	f.server.Selected("see https")
	f.click(2, 1)
	f.send(press(2, 1), move(6, 1))
	word := fmt.Sprintf(`pane.select_word {"pane":%q,"col":1,"row":0,"drag":true}`, ids[0])
	f.want(word, extend(ids[0], 5, 0))
	f.send(release(6, 1))
	f.want(extend(ids[0], 5, 0), target2(api.MethodPaneSelection, ids[0]))
	f.wantCopies("see https")
}

func TestDragWithoutReleaseIsDropped(t *testing.T) {
	f, ids := shown(t, nil)
	f.send(press(1, 1), move(3, 1))
	f.requests()
	f.send(tea.BlurMsg{})
	if got := f.requests(); !slices.Contains(got, target2(api.MethodPaneSelectClear, ids[0])) || f.model.mark.dragging {
		t.Errorf("focus loss keeps the drag: %v", got)
	}
}

func TestInputDropsTheSelection(t *testing.T) {
	f, ids := shown(t, nil)
	clear := target2(api.MethodPaneSelectClear, ids[0])
	for name, input := range map[string]tea.Msg{
		"key": tea.KeyPressMsg{Code: 'a', Text: "a"}, "paste": tea.PasteMsg{Content: "a"}, "click": press(50, 3),
	} {
		f.send(press(1, 1), move(3, 1))
		f.requests()
		f.send(input)
		if got := f.requests(); !slices.Contains(got, clear) {
			t.Errorf("%s keeps the selection: %v", name, got)
		}
		f.send(release(3, 1))
		f.requests()
		f.send(release(50, 3))
		f.requests()
		f.click(1, 1) // back to the first pane
		f.requests()
		f.clock.advance(2 * DoubleClickWindow)
	}
}

func TestSelectionScrollsAtTheEdges(t *testing.T) {
	f, ids := shown(t, func(s *proto.Screen) { s.Scroll = proto.Scroll{Offset: 5, Total: 100} })
	f.send(press(3, 5), move(3, 0))
	f.want(begin(ids[0], 2, 4), scrolled(ids[0], 3), extend(ids[0], 2, 0))
	for range 2 { // it goes on while the mouse rests
		f.send(autoscrollMsg{})
		f.want(scrolled(ids[0], 1), extend(ids[0], 2, 0))
	}
	f.send(move(3, 22))
	f.want(scrolled(ids[0], -3), extend(ids[0], 2, 20))
	f.send(autoscrollMsg{})
	f.want(scrolled(ids[0], -1), extend(ids[0], 2, 20))
	f.send(move(3, 10), autoscrollMsg{})
	f.want(extend(ids[0], 2, 9))
	f.send(wheel(tea.MouseWheelUp, 3, 10))
	if got := f.requests(); len(got) != 2 || got[1] != extend(ids[0], 2, 9) {
		t.Errorf("the wheel while selecting: %v", got)
	}
}

func TestShiftDragGoesToTheProgram(t *testing.T) {
	f, _ := shown(t, func(s *proto.Screen) { s.Mouse = proto.MouseMotion })
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, Mod: tea.ModShift, X: left + 3, Y: 5},
		tea.MouseMotionMsg{Button: tea.MouseLeft, Mod: tea.ModShift, X: left + 6, Y: 5})
	for _, r := range f.requests() {
		if len(r) < len(api.MethodPaneMouse) || r[:len(api.MethodPaneMouse)] != api.MethodPaneMouse {
			t.Errorf("got %s", r)
		}
	}
}

func TestCtrlClickOpensLinks(t *testing.T) {
	ctrl := func(x, y int) []tea.Msg {
		return []tea.Msg{
			tea.MouseClickMsg{Button: tea.MouseLeft, Mod: tea.ModCtrl, X: left + x, Y: y + 2},
			tea.MouseReleaseMsg{Button: tea.MouseLeft, Mod: tea.ModCtrl, X: left + x, Y: y + 2},
		}
	}
	for name, mouse := range map[string]proto.MouseMode{"shell": proto.MouseOff, "program with mouse": proto.MouseMotion} {
		t.Run(name, func(t *testing.T) {
			f, ids := shown(t, func(s *proto.Screen) { s.Mouse = mouse })
			var opened []string
			var fail error
			f.model.open = func(url string) error {
				opened = append(opened, url)
				return fail
			}
			link := fmt.Sprintf(`pane.link_at {"pane":%q,"col":4,"row":0}`, ids[0])

			f.server.Link("https://example.invalid/x")
			f.send(ctrl(5, 1)...)
			f.want(link) // the program gets nothing
			f.wantCopies()
			fail = errors.New("no browser")
			f.send(ctrl(5, 1)...)
			f.want(link)
			f.wantCopies("https://example.invalid/x")
			if len(opened) != 2 {
				t.Errorf("opened %q", opened)
			}

			for _, bad := range []string{"", "file:///etc/passwd", "-h"} {
				f.server.Link(bad)
				f.clock.advance(2 * DoubleClickWindow)
				f.send(ctrl(5, 1)...)
				got := f.requests()
				// Without a link the click is one like any other.
				want := 2
				if mouse != proto.MouseOff {
					want = 4
				}
				if len(got) != want || got[0] != link || !strings.HasPrefix(got[1], "pane.paths ") {
					t.Errorf("%q: got %v", bad, got)
				}
			}
			if len(opened) != 2 {
				t.Errorf("opened %q", opened)
			}
		})
	}
}

func TestProgramCopies(t *testing.T) {
	f, ids := shown(t, nil)
	f.server.Copy(ids[1], "from the program\x1b]0;x\a")
	testutil.WaitFor(t, deadline, "the clipboard", func() bool {
		f.send(wakeMsg{})
		return len(f.copies) > 0
	})
	f.wantCopies("from the program\x1b]0;x\a") // bubbletea sends it as Base64
}
