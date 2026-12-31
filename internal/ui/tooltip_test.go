package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look/looktest"
)

// ticks runs cmd and returns the ticks of the tooltip it brings.
func ticks(cmd tea.Cmd) (out []tea.Msg) {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			out = append(out, ticks(c)...)
		}
	case tui.TooltipTick:
		out = append(out, msg)
	}
	return out
}

// move brings the pointer to x, y and returns the ticks that wait.
func (f *fixture) move(x, y int) []tea.Msg {
	_, cmd := f.model.Update(tea.MouseMotionMsg{X: x, Y: y})
	return ticks(cmd)
}

// rest lets the pointer lie on the surface id until the delay is over.
func (f *fixture) rest(id string) {
	f.t.Helper()
	x, y := f.find(id)
	for _, msg := range f.move(x, y) {
		f.model.Update(msg)
	}
}

func (f *fixture) overlaid() string { return ansi.Strip(f.model.View().Content) }

func (f *fixture) wantTip(text string, shows bool) {
	f.t.Helper()
	if got := f.overlaid(); strings.Contains(got, text) != shows {
		f.t.Errorf("tooltip %q shows %t:\n%s", text, !shows, got)
	}
}

func TestTooltipShowsAndEnds(t *testing.T) {
	for name, msg := range map[string]tea.Msg{
		"click": tea.MouseClickMsg{Button: tea.MouseRight, X: 1, Y: 0},
		"key":   tea.KeyPressMsg{Code: 'a', Text: "a"},
		"wheel": tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 1, Y: 0},
		"size":  tea.WindowSizeMsg{Width: wide, Height: 20},
	} {
		t.Run(name, func(t *testing.T) {
			f := start(t, wide, 24, twoTabs)
			x, y := f.find("new")
			waiting := f.move(x, y)
			f.wantTip("New tab  ctrl+b c", false)
			if len(waiting) != 1 {
				t.Fatalf("%d ticks wait", len(waiting))
			}
			f.model.Update(waiting[0])
			f.wantTip("New tab  ctrl+b c", true)
			f.model.Update(msg)
			f.wantTip("New tab  ctrl+b c", false)
		})
	}
}

func TestTooltipNeighborAndEdge(t *testing.T) {
	f := start(t, wide, 24, twoTabs)
	f.rest("menu")
	f.wantTip("everything about Crew", true)
	f.move(f.find("newspace")) // at once, without a tick
	f.wantTip("ctrl+b shift+n", true)
	f.wantTip("everything about Crew", false)
	f.move(f.find("actions")) // the right end of the screen
	f.wantTip("ctrl+space", true)
	for _, line := range strings.Split(f.overlaid(), "\n") {
		if w := ansi.StringWidth(line); w > wide {
			t.Errorf("a line of %d cells: %q", w, line)
		}
	}
}

func TestTooltipLeavesTerminalsAlone(t *testing.T) {
	f := start(t, wide, 24, onePane)
	pane := "pane:" + string(f.paneIDs()[0])
	x, y := f.find(pane)
	f.move(x, y)
	f.model.View()
	for dx := range 3 {
		if waiting := f.move(x+dx, y); len(waiting) != 0 {
			t.Fatalf("a timer over the terminal")
		}
		if f.model.dirty {
			t.Errorf("a new frame for the motion over the terminal")
		}
	}
}

func TestTooltipNamesTheBoundKey(t *testing.T) {
	for _, c := range hoverThemes {
		t.Run(c.name, func(t *testing.T) {
			f := hoverScreen(t, c.theme, c.profile, c.ground)
			for bound, shown := range map[string]string{"alt+9": "alt+9", "prefix+9": "ctrl+b 9"} {
				f.readKeys("format: 1\nkeys:\n  new_tab: [\"" + bound + "\"]\n")
				f.move(0, f.model.height-1)
				x, y := f.find("new")
				looktest.WantKeyTipAt(t, f.model, x, y, shown)
			}
		})
	}
}

func TestTooltipsOfWindowsAndThePromptEditorNameTheirKeys(t *testing.T) {
	f, _ := startSettings(t, wide, 30, "format: 1\n")
	f.model.openSettings()
	f.settle()
	x, y := f.find("popupclose")
	looktest.WantKeyTipAt(t, f.model, x, y, "esc")

	f, _ = claude(t, wide, 24)
	x, y = f.find("status:prompt")
	looktest.WantKeyTipAt(t, f.model, x, y, "ctrl+e") // below its sentence, which leaves no room beside it
	f.move(0, 0)
	f.model.openPrompt(f.paneIDs()[0], nil)
	f.settle()
	looktest.WantKeyTip(t, f.model, "Send", "ctrl+enter")
}

func TestTooltipShowsACutName(t *testing.T) {
	const long = "a-space-with-a-rather-long-name-of-its-own"
	f := start(t, wide, 24, func(s *state.Session) {
		sp, _ := s.FindSpace(s.NewSpace("one", ""))
		sp.Name = long
	})
	i := slices.IndexFunc(f.model.router.surfaces, func(s Surface) bool { return strings.HasPrefix(s.ID, "space:") })
	f.rest(f.model.router.surfaces[i].ID)
	f.wantTip(long, true)
}

func TestTooltipsOff(t *testing.T) {
	side := &Sidebar{Narrow: func() int { return 0 }, Tooltips: func() bool { return false }}
	f := startSide(t, wide, 24, side, twoTabs)
	x, y := f.find("new")
	if waiting := f.move(x, y); len(waiting) != 0 {
		t.Error("a timer although tooltips are off")
	}
}

// noButton reports surfaces without a tooltip on purpose.
func noButton(id string, t target) bool {
	switch t.kind {
	case onTab, onSpace, onAgent, onHost: // entries of lists, which show a cut name only
		return true
	case onBar, onSpaceBar, onAgentBar, onPlacesBar, onEdge, onSplit: // dragged, no buttons
		return true
	case onRename, onPick, onModeKey, onSwitch, onBack, onSwitchItem: // a field, rows, and the narrow view
		return true
	case onPicker:
		return t.action == actField
	case onPopup: // a window and its scroll bars
		return true
	case onOutside:
		return id == "outside"
	case onAway:
		return id == "away"
	case onItem: // rows of lists and menus, fields, links: a button of a window carries its tip
		return slices.Contains([]string{"row", "choice", "shut", "section", actField, actLink, partPreview}, t.action) ||
			id == "sources" || strings.HasPrefix(id, "tree:") || strings.HasPrefix(id, "transferline:") ||
			strings.HasPrefix(id, "item:") || strings.HasPrefix(id, "form:") || strings.HasPrefix(id, "fill:")
	}
	return false
}

// stateTip reports a surface that is no button: its tooltip says how something stands, or heads or picks.
func stateTip(id string, t target, sentence string) bool {
	if id == "pickmachine" || strings.HasPrefix(id, "secret:") { // a picker, and the choices of a window
		return true
	}
	switch t.kind {
	case onStatus:
		return t.action == statusRepo || t.action == statusFolder
	case onFilesTab, onPlace, onPinned, onGroups, onHost, onSort, onNotice, onToast, onRetry:
		return true
	case onMode:
		return t.action == actSpaceList
	case onItem: // switches, lists and values of the settings show how they stand
		return t.action == "pick" || t.action == "sources" || t.action == "control" &&
			(strings.HasPrefix(sentence, "Switch ") || strings.HasPrefix(sentence, "Choose ") ||
				strings.HasPrefix(sentence, "Change "))
	}
	return false
}

// untipped lists the buttons of the frame on screen that have no tooltip or no name for the rule.
func (f *fixture) untipped() (out []string) {
	m := f.model
	for _, s := range m.router.surfaces {
		t := m.targets[s.ID]
		if !m.clickable(s.ID, t) && t.kind != onPopup && t.kind != onOutside || noButton(s.ID, t) ||
			t.kind == onAreaBody || t.kind == onPrompt {
			continue
		}
		if at, _ := m.router.at(s.Rect.X, s.Rect.Y); at.ID == s.ID {
			what := fmt.Sprintf("surface %s (kind %d, action %q)", s.ID, t.kind, t.action)
			tip, name, _ := m.ButtonAt(s.Rect.X, s.Rect.Y)
			out = append(out, unnamed(what, name, tip, stateTip(s.ID, t, tip.Tip))...)
		}
	}
	for _, w := range m.prompts {
		for _, b := range w.targets {
			if _, button := look.Clicked(tui.MouseResult{Item: b.Item}); button {
				tip, name, _ := promptTip(w, b.Rect.X, b.Rect.Y)
				out = append(out, unnamed("button "+b.Item+" of the prompt editor", name, tip, false)...)
			}
		}
	}
	return out
}

// unnamed says what the button what lacks for the rule, with the tooltip at and its name.
func unnamed(what, name string, at tui.Target, state bool) []string {
	switch {
	case at.Tip == "" && at.TipKey == "":
		return []string{what + " has no tooltip"}
	case name == "" && !state:
		return []string{fmt.Sprintf("%s has no name for the tooltip %q", what, at.Tip)}
	}
	return nil
}

// boundKeys gives the actions behind buttons of the frame a key, as a user would.
const boundKeys = `format: 1
keys:
  new_tab: ["alt+1"]
  close_tab: ["alt+2"]
  toggle_sidebar: ["alt+3"]
  toggle_second_sidebar: ["alt+4"]
  new_workspace: ["alt+5"]
  full_width: ["alt+6"]
  all_files: ["alt+7"]
`

// measure checks every button on the screen of f against the rule and counts their kinds in seen.
func (f *fixture) measure(seen map[looktest.Case]int) {
	f.t.Helper()
	f.settle()
	f.model.View()
	for _, problem := range f.untipped() {
		f.t.Error(problem)
	}
	looktest.WantRule(f.t, f.model, seen)
}

// measureFrame measures the frame with each sidebar, and panes, with the keys of file.
func measureFrame(t *testing.T, seen map[looktest.Case]int, keys, file string) {
	for _, width := range []int{wide, 62} { // in the second, names give way to icons
		t.Run(fmt.Sprintf("frame %d, %s", width, keys), func(t *testing.T) {
			f, _, _ := withAreas(t, width, 24)
			f.readKeys(file)
			f.measure(seen)
			f.model.side.Agents = true
			f.model.relayout()
			f.measure(seen)
			f.model.side.Hidden = true
			f.model.relayout()
			f.measure(seen)
		})
	}
	t.Run("panes, "+keys, func(t *testing.T) {
		f := start(t, wide, 24, panes)
		f.readKeys(file)
		f.measure(seen)
	})
}

func TestEveryButtonHasATooltip(t *testing.T) {
	seen := map[looktest.Case]int{}
	measureFrame(t, seen, "own keys", boundKeys)
	measureFrame(t, seen, "default keys", "format: 1\n")
	t.Run("settings", func(t *testing.T) {
		f, _ := startSettings(t, wide, 30, "format: 1\n")
		for i := range settingsSections {
			f.model.openSettingsAt(i)
			f.measure(seen)
		}
	})
	t.Run("windows", func(t *testing.T) {
		f := start(t, wide, 24, onePane)
		f.model.showActions()
		f.measure(seen)
		f.model.pop = nil
		f.model.showSnippets(f.paneIDs()[0])
		f.model.relayout()
		f.measure(seen)
	})
	t.Run("tour", func(t *testing.T) {
		f := toured(t, wide, 24)
		f.model.startTour()
		f.model.tourGo(1)
		f.measure(seen)
	})
	for _, width := range []int{wide, 62} {
		t.Run(fmt.Sprintf("prompt %d", width), func(t *testing.T) {
			f, _ := claude(t, width, 24)
			f.model.openPrompt(f.paneIDs()[0], nil)
			f.measure(seen)
			if f.model.prompt() == nil {
				t.Fatal("no prompt editor")
			}
		})
	}
	for _, c := range []looktest.Case{{Labeled: true}, {Labeled: true, Keyed: true}, {Keyed: true}, {}} {
		if seen[c] == 0 {
			t.Errorf("no button of the kind %+v was measured", c)
		}
	}
}
