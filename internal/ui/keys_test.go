package ui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// keyCase is what a key after the prefix does in a session whose first tab has
// the panes 1, 2 and 3, 1 focused, and which has a second tab. want is the
// request, "" for none, and show then says what happened instead.
type keyCase struct {
	want   string
	show   func(f *fixture) bool
	before func(f *fixture)
}

func asks(want string) keyCase { return keyCase{want: want} }

func shows(show func(f *fixture) bool) keyCase { return keyCase{show: show} }

func dialogTitled(title string) keyCase {
	return shows(func(f *fixture) bool { return f.title() == title })
}

var prefixCases = map[string]keyCase{
	"h": asks(`pane.focus_direction {"pane":"$1","direction":"left"}`),
	"j": asks(`pane.focus_direction {"pane":"$1","direction":"down"}`),
	"k": asks(`pane.focus_direction {"pane":"$1","direction":"up"}`),
	"l": asks(`pane.focus_direction {"pane":"$1","direction":"right"}`),

	"left":  asks(`pane.focus_direction {"pane":"$1","direction":"left"}`),
	"down":  asks(`pane.focus_direction {"pane":"$1","direction":"down"}`),
	"up":    asks(`pane.focus_direction {"pane":"$1","direction":"up"}`),
	"right": asks(`pane.focus_direction {"pane":"$1","direction":"right"}`),

	"shift+h": asks(`pane.swap {"pane":"$1","direction":"left"}`),
	"shift+j": asks(`pane.swap {"pane":"$1","direction":"down"}`),
	"shift+k": asks(`pane.swap {"pane":"$1","direction":"up"}`),
	"shift+l": asks(`pane.swap {"pane":"$1","direction":"right"}`),

	"tab":       asks(`pane.focus {"id":"$2"}`),
	"shift+tab": asks(`pane.focus {"id":"$3"}`),
	"v":         asks(`pane.split {"pane":"$1","direction":"right","focus":true}`),
	"-":         asks(`pane.split {"pane":"$1","direction":"down","focus":true}`),
	"x":         asks(`pane.close {"id":"$1"}`),
	"z":         asks(`pane.zoom {"id":"$1"}`),
	"c":         dialogTitled("New tab"),
	"n":         asks(`tab.select {"id":"$tab2"}`),
	"p":         asks(`tab.select {"id":"$tab2"}`),
	"shift+g":   asks(`git.repos {"space":"$space"}`),
	"shift+x":   asks(`tab.close {"id":"$tab1"}`),
	"f":         asks(`client.resize {"cols":106,"rows":25}`),
	"b":         asks(`client.resize {"cols":101,"rows":23}`),
	"shift+n":   asks(`dir.list {}`),
	"shift+r":   asks(`config.reload`),
	"e":         asks(`pane.edit_scrollback {"pane":"$1","focus":true}`),
	"[":         asks(`pane.copy_mode {"pane":"$1","do":"start"}`),
	"r":         shows(func(f *fixture) bool { return f.model.mode.kind == resizeModeOn }),
	"w":         shows(func(f *fixture) bool { return f.model.mode.kind == navigateOn }),
	"o": {want: `pane.focus {"id":"$2"}`, before: func(f *fixture) {
		f.model.alerts.toasts.Add(f.model.now(), notify.Toast{Pane: string(f.paneIDs()[1]), Title: "done"})
	}},
	"q":       shows(func(f *fixture) bool { return f.model.done }),
	"shift+w": dialogTitled("Rename space"),
	"shift+d": dialogTitled("Close space?"),
	"shift+p": dialogTitled("Rename pane"),
	"?":       dialogTitled("Keys"),
	"s":       dialogTitled("Settings"), // there is no file here
	"g":       dialogTitled("Go to"),
	"&":       dialogTitled("Snippets"),
	"shift+t": shows(func(f *fixture) bool { return f.model.rename != nil }),
	// There is no area here, area_test has them.
	"a": shows(func(f *fixture) bool { return f.model.shownArea() == nil }),
	"d": shows(func(f *fixture) bool { return f.model.shownArea() == nil }),
	// Tab 1 is open.
	"1": shows(func(f *fixture) bool { _, tab := f.client.Tab(); return tab.ID == f.client.Spaces()[0].Tabs[0].ID }),
	"2": asks(`tab.select {"id":"$tab2"}`),
	"3": {}, "4": {}, "5": {}, "6": {}, "7": {}, "8": {}, "9": {},
}

func twoTabs(s *state.Session) {
	panes(s)
	_, _ = s.NewTab(s.Spaces[0].ID, "", "")
}

// Every action of the frame that a user can have on a key after the prefix is
// done by it, the first one in the list of actions.
func TestKeysAfterThePrefix(t *testing.T) {
	bound := start(t, wide, 25, twoTabs).model.keymap().Bound
	if len(prefixCases) != len(bound) {
		t.Errorf("%d cases for %d keys", len(prefixCases), len(bound))
	}
	for _, b := range bound {
		t.Run(b.Key, func(t *testing.T) {
			c, ok := prefixCases[b.Key]
			if !ok || !b.Prefix {
				t.Fatalf("no case, or no prefix: %+v", b)
			}
			f := start(t, wide, 25, twoTabs)
			ids, sp := f.paneIDs(), f.client.Spaces()[0]
			want := strings.NewReplacer(
				"$1", string(ids[0]), "$2", string(ids[1]), "$3", string(ids[2]), "$space", string(sp.ID),
				"$tab1", string(sp.Tabs[0].ID), "$tab2", string(sp.Tabs[1].ID),
			).Replace(c.want)
			if c.before != nil {
				c.before(f)
			}
			f.send(keys("ctrl+b", b.Key)...)
			if want == "" {
				f.want()
			} else {
				f.want(want)
			}
			if c.show != nil && !c.show(f) {
				t.Errorf("%s did not happen", b.Action)
			}
		})
	}
}
