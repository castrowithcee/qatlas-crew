// The cases follow herdr (src/client/shell/input.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// threeSpaces is panes in the space "one", followed by "web" and "db".
func threeSpaces(s *state.Session) {
	twoTabs(s)
	s.NewSpace("web", "")
	s.NewSpace("db", "")
}

// navCase is what a key does in navigate mode on the first of three spaces: the
// request, whether the mode goes on and the index of the previewed space then.
type navCase struct {
	key     string
	want    string
	stays   bool
	preview int
}

var navCases = []navCase{
	{key: "esc"},
	{key: "ctrl+b", stays: true}, // below the list of actions
	{key: "ctrl+["},
	{key: "up", stays: true, preview: 2},
	{key: "down", stays: true, preview: 1},
	{key: "enter", want: ""},
	{key: "1"},
	{key: "2", want: `space.select {"id":"$web"}`},
	{key: "3", want: `space.select {"id":"$db"}`},
	{key: "4", stays: true},
	{key: "9", stays: true},
	{key: "tab", want: `pane.focus {"id":"$2"}`},
	{key: "shift+tab", want: `pane.focus {"id":"$3"}`},
	{key: "left", want: `pane.focus_direction {"pane":"$1","direction":"left"}`, stays: true},
	{key: "right", want: `pane.focus_direction {"pane":"$1","direction":"right"}`, stays: true},
	{key: "h", want: `pane.focus_direction {"pane":"$1","direction":"left"}`, stays: true},
	{key: "j", want: `pane.focus_direction {"pane":"$1","direction":"down"}`, stays: true},
	{key: "k", want: `pane.focus_direction {"pane":"$1","direction":"up"}`, stays: true},
	{key: "l", want: `pane.focus_direction {"pane":"$1","direction":"right"}`, stays: true},
	// Other keys do what they do after the prefix and leave the mode.
	{key: "v", want: `pane.split {"pane":"$1","direction":"right","focus":true}`},
	{key: "x", want: `pane.close {"id":"$1"}`},
	{key: "n", want: `tab.select {"id":"$tab2"}`},
	{key: "w"},
	// Keys without a meaning are swallowed.
	{key: "u", stays: true},
	{key: "ctrl+a", stays: true},
}

func TestNavigateModeKeys(t *testing.T) {
	for _, c := range navCases {
		t.Run(c.key, func(t *testing.T) {
			f := start(t, wide, 25, threeSpaces)
			sp, ids := f.client.Spaces()[0], f.paneIDs()
			want := strings.NewReplacer("$1", string(ids[0]), "$2", string(ids[1]), "$3", string(ids[2]),
				"$web", string(f.space("web").ID), "$db", string(f.space("db").ID), "$tab2", string(sp.Tabs[1].ID),
			).Replace(c.want)
			f.press("ctrl+b", "w")
			f.requests()
			f.press(c.key)
			if want == "" {
				f.want()
			} else {
				f.want(want)
			}
			if on := f.model.mode.kind == navigateOn; on != c.stays {
				t.Errorf("mode on: %t", on)
			}
			if c.stays && f.model.mode.preview != f.client.Spaces()[c.preview].ID {
				t.Errorf("preview %s", f.model.mode.preview)
			}
		})
	}
}

func TestNavigateModeAcceptsThePreview(t *testing.T) {
	f := start(t, wide, 25, threeSpaces)
	f.press("ctrl+b", "w", "down", "down")
	f.want()
	f.press("enter")
	f.want(`space.select {"id":"` + string(f.space("db").ID) + `"}`)
	if f.model.mode.kind != noMode {
		t.Error("still navigating")
	}
}

func TestNavigateModeOwnKeys(t *testing.T) {
	cfg, problems := config.Parse("config.yaml", []byte("format: "+strconv.Itoa(config.Format)+"\nkeys:\n  navigate_pane_left: a\n  navigate_workspace_down: [s, tab]\n"))
	if len(problems) != 1 {
		t.Fatalf("problems %q", problems)
	}
	if t1, ok := cfg.Keys.InNavigate("a"); !ok || t1.Action != "navigate_pane_left" {
		t.Errorf("a: %v", t1)
	}
	if _, ok := cfg.Keys.InNavigate("h"); ok {
		t.Error("the default stays beside the own key")
	}
	if t1, ok := cfg.Keys.InNavigate("s"); !ok || t1.Action != "navigate_workspace_down" {
		t.Errorf("s: %v", t1)
	}
}

func TestNavigateModeByMouse(t *testing.T) {
	f := start(t, wide, 25, threeSpaces)
	f.press("ctrl+b", "w")
	x, y := f.find("mode")
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 2, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x + 2, Y: y})
	f.settle()
	if f.model.mode.kind != noMode || f.model.pop == nil {
		t.Fatal("the badge does not open the list")
	}
	f.press("esc", "ctrl+b", "w")
	f.requests()
	f.on("space:" + string(f.space("web").ID))
	f.want(`space.select {"id":"` + string(f.space("web").ID) + `"}`)
	if f.model.mode.kind != noMode {
		t.Error("a click elsewhere keeps the mode")
	}
}

func TestNavigateModeScreens(t *testing.T) {
	f := start(t, wide, 12, threeSpaces)
	f.press("ctrl+b", "w", "down")
	f.snapshot("navigate")
	f = startSide(t, 40, 12, &Sidebar{}, threeSpaces)
	f.press("ctrl+b", "w", "down")
	f.snapshot("navigate_narrow")
}
