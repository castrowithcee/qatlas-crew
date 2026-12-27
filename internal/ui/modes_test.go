package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func copyStep(f *fixture, do string) string {
	return fmt.Sprintf(`pane.copy_mode {"pane":%q,"do":%q}`, f.client.Focused(), do)
}

func TestCopyModeKeys(t *testing.T) {
	f := start(t, wide, 25, onePane)
	f.press("ctrl+b", "[")
	f.want(copyStep(f, "start"))
	f.press("j", "shift+g", "w", "ctrl+u", "v")
	f.want(copyStep(f, "down"), copyStep(f, "bottom"), copyStep(f, "next_word"), copyStep(f, "half_page_up"),
		copyStep(f, "select"))
	f.press("esc") // drops the selection, the second one leaves
	f.want(copyStep(f, "unselect"))
	f.press("esc", "z")
	f.want(copyStep(f, "stop"), typed(f.client.Focused(), "z"))
}

func TestCopyModeCopiesAndSearches(t *testing.T) {
	f := start(t, wide, 25, onePane)
	f.server.Answer(api.MethodPaneCopyMode, func(params json.RawMessage) (any, string) {
		var in api.PaneCopy
		_ = json.Unmarshal(params, &in)
		if in.Do == api.CopyYank {
			return api.CopyResult{Text: "copied"}, ""
		}
		return api.CopyResult{}, ""
	})
	f.press("ctrl+b", "[", "/", "a", "b", "backspace", "enter")
	pane := f.client.Focused()
	f.want(copyStep(f, "start"), fmt.Sprintf(`pane.copy_mode {"pane":%q,"do":"search","text":"a"}`, pane))
	if !f.model.mode.missed {
		t.Error("a failed search does not show")
	}
	f.press("shift+n")
	f.want(fmt.Sprintf(`pane.copy_mode {"pane":%q,"do":"search","text":"a","backward":true}`, pane))
	f.press("y")
	f.want(copyStep(f, "copy"))
	if f.model.mode.kind != noMode || len(f.copies) != 1 || f.copies[0] != "copied" {
		t.Errorf("mode %v, copies %q", f.model.mode.kind, f.copies)
	}
}

func TestCopyModeTakesThePrefix(t *testing.T) {
	f := start(t, wide, 25, onePane)
	pane := f.client.Focused()
	f.press("ctrl+b", "[")
	f.requests()
	f.press("ctrl+b", "v") // a split
	if got := f.requests(); len(got) == 0 || !strings.Contains(strings.Join(got, " "), "stack.split") {
		t.Errorf("prefix in copy mode: %v", got)
	}
	f.press("ctrl+b", "[")
	f.requests()
	pane = f.client.Focused()
	f.press("ctrl+b", "?", "esc", "j") // help, then the mode goes on
	f.want(copyStep(f, "down"))
	f.press("ctrl+b", "ctrl+b") // twice sends it to the program
	f.want(fmt.Sprintf(`pane.key {"pane":%q,"key":{"rune":98,"mods":2,"from_bytes":true}}`, pane))
	f.press("ctrl+b", "esc", "pgup")
	f.want(copyStep(f, "page_up"))
	f.press("/", "ctrl+b", "c", "enter") // typed, the prefix is none
	if got := f.requests(); len(got) != 1 || !strings.Contains(got[0], `"text":"c"`) {
		t.Errorf("prefix while typing a search: %v", got)
	}
}

func TestCopyModeCountsMatches(t *testing.T) {
	f := start(t, wide, 25, onePane)
	index := 0
	f.server.Answer(api.MethodPaneCopyMode, func(params json.RawMessage) (any, string) {
		var in api.PaneCopy
		_ = json.Unmarshal(params, &in)
		switch {
		case in.Do != api.CopyFind || in.Text == "":
			return api.CopyResult{}, ""
		case in.Text == "z":
			return api.CopyResult{}, ""
		case in.Backward:
			index--
		default:
			index++
		}
		return api.CopyResult{Found: true, Index: index, Total: 12}, ""
	})
	label := func(want string) {
		t.Helper()
		f.settle()
		if got := f.model.modeLabel(); !strings.Contains(got, want) {
			t.Errorf("label %q, want %q", got, want)
		}
	}
	f.press("ctrl+b", "[", "/", "a", "enter")
	label("1/12")
	f.press("n", "n")
	label("3/12")
	f.press("shift+n")
	label("2/12")
	f.press("j")
	label("2/12")
	f.press("esc") // ends the search, not the mode
	f.requests()
	if f.model.mode.kind != copyModeOn || strings.Contains(f.model.modeLabel(), "/12") {
		t.Errorf("after esc: %q", f.model.modeLabel())
	}
	f.press("n")
	f.want()
	f.press("/", "z", "enter")
	label("not found 0/0")
}

func TestCopyWaitsForTheSearch(t *testing.T) {
	f := start(t, wide, 25, onePane)
	f.press("ctrl+b", "[")
	f.model.mode.asked = 1
	f.requests()
	f.press("y")
	f.want()
	if !f.model.mode.yanking {
		t.Error("the copy does not wait")
	}
}

func TestModesAreLeftWithTheMouse(t *testing.T) {
	f := start(t, wide, 25, panes)
	for _, enter := range []string{"[", "r"} {
		f.press("ctrl+b", enter)
		if f.model.modeLabel() == "" {
			t.Fatalf("%s: nothing says that the mode runs", enter)
		}
		x, y := f.find("mode")
		f.tap(x, y)
		f.settle()
		if f.model.mode.kind != noMode {
			t.Errorf("%s: still in the mode", enter)
		}
	}
	f.requests()
	f.press("ctrl+b", "[")
	f.requests()
	other := f.paneIDs()[1]
	x, y := f.find("pane:" + string(other))
	f.tap(x+1, y+1) // the mode ends with the focus
	f.settle()
	if f.model.mode.kind != noMode {
		t.Error("copy mode outlived its focus")
	}
}

func TestResizeMode(t *testing.T) {
	f := start(t, wide, 25, inGroups("2"))
	left := f.stacks()[0]
	width := func() int { f.settle(); return f.model.space().Stacks()[0].Rect.W }
	asked := func(want int) {
		t.Helper()
		start := fmt.Sprintf(`stack.resize {"stack":%q,"side":"right","ratio":`, left)
		got := f.requests()
		if len(got) != want || slices.ContainsFunc(got, func(r string) bool { return !strings.HasPrefix(r, start) }) {
			t.Errorf("asked for %q", got)
		}
	}
	even := width()
	f.press("ctrl+b", "r", "l")
	asked(1)
	wider := width()
	f.press("h", "h")
	asked(2)
	if narrower := width(); wider <= even || narrower >= even {
		t.Errorf("widths %d, %d, %d", even, wider, narrower)
	}
	f.press("j", "x", "enter") // no border below, and other keys do nothing
	asked(0)
	if f.model.mode.kind != noMode {
		t.Error("enter does not leave")
	}
}

func ownKeys(t *testing.T, f *fixture, text string) {
	t.Helper()
	f.readKeys("format: 1\nkeys:\n" + text)
}

func TestOwnKeysAndReload(t *testing.T) {
	f := start(t, wide, 25, func(s *state.Session) {
		twoTabs(s)
		_, _ = s.SplitStack(s.Spaces[0].Stacks()[0].ID, state.Down, 0, "", "")
	})
	sp := f.client.Spaces()[0]
	ownKeys(t, f, "  prefix: ctrl+a\n  zoom: [ctrl+alt+z, prefix+y]\n  switch_tab: alt+1..9\n")
	zoom := zoomed(f)
	f.press("ctrl+a", "y")
	f.want(zoom)
	f.send(altCtrl('z'))
	f.want(zoom)
	f.send(alt('2'))
	f.want(fmt.Sprintf(`tab.select {"id":%q}`, sp.Tabs[1].ID))
	f.press("ctrl+b") // no prefix any more
	if f.model.pop != nil {
		t.Error("ctrl+b is still the prefix")
	}
	f.requests()
	// New keys apply as soon as the settings give them, without a restart.
	ownKeys(t, f, "  new_tab: prefix+t\n")
	f.press("ctrl+b", "t")
	f.press("enter")
	f.want(fmt.Sprintf(`tab.create {"space":%q,"focus":true,"stack":%q}`, sp.ID, f.client.Stack()))
}

func TestActionsWithoutDefault(t *testing.T) {
	f := start(t, wide, 25, spacesNamed("api", "web"))
	ownKeys(t, f, "  next_workspace: prefix+m\n  switch_workspace: prefix+alt+1..9\n  resize_pane_left: prefix+y\n")
	web := fmt.Sprintf(`space.select {"id":%q}`, f.space("web").ID)
	f.press("ctrl+b", "m")
	f.want(web)
}

func alt(r rune) tea.Msg { return tea.KeyPressMsg{Code: r, Mod: tea.ModAlt} }

func altCtrl(r rune) tea.Msg { return tea.KeyPressMsg{Code: r, Mod: tea.ModAlt | tea.ModCtrl} }

func TestClearingLeavesCopyModeOfThatPane(t *testing.T) {
	f := start(t, wide, 25, panes)
	ids := f.paneIDs()
	f.press("ctrl+b", "[")
	f.requests()
	cleared := func(id state.ID) {
		f.server.Change(func(s *state.Session) {
			if err := s.NotePane(id, state.EvPaneCleared, 0); err != nil {
				t.Error(err)
			}
		})
		f.settle()
	}
	cleared(ids[1])
	if f.model.mode.kind != copyModeOn {
		t.Fatal("another pane ended copy mode")
	}
	cleared(ids[0])
	if f.model.mode.kind != noMode {
		t.Error("still in copy mode")
	}
	f.want() // the server has ended it already
}

func TestSearchMatchesScreens(t *testing.T) {
	for name, width := range map[string]int{"search_wide": wide, "search_narrow": 52} {
		begin := start
		if width < wide {
			begin = startNarrow
		}
		f := begin(t, width, 12, onePane)
		f.server.Answer(api.MethodPaneCopyMode, func(params json.RawMessage) (any, string) {
			var in api.PaneCopy
			_ = json.Unmarshal(params, &in)
			if in.Do != api.CopyFind {
				return api.CopyResult{}, ""
			}
			return api.CopyResult{Found: true, Index: 2, Total: 10000, More: true}, ""
		})
		f.press("ctrl+b", "[", "/", "a", "enter")
		f.show(f.client.Focused(), func(s *proto.Screen) {
			s.Cells[0].Attrs |= proto.AttrMatch
			s.Cells[int(s.Cols)].Attrs |= proto.AttrCurrentMatch
			s.Cells[int(s.Cols)+1].Attrs |= proto.AttrCurrentMatch
		}, "a match", "ab the current one")
		f.snapshot(name)
	}
}
