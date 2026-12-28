package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/client"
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
	"h": asks(`stack.focus {"id":"$left"}`),
	"j": asks(`stack.focus {"id":"$down"}`),
	"k": asks(`stack.focus {"id":"$up"}`),
	"l": asks(`stack.focus {"id":"$right"}`),

	"left":  asks(`stack.focus {"id":"$left"}`),
	"down":  asks(`stack.focus {"id":"$down"}`),
	"up":    asks(`stack.focus {"id":"$up"}`),
	"right": asks(`stack.focus {"id":"$right"}`),

	"shift+h": asks(`stack.swap {"stack":"$stack","with":"$left"}`),
	"shift+j": asks(`stack.swap {"stack":"$stack","with":"$down"}`),
	"shift+k": asks(`stack.swap {"stack":"$stack","with":"$up"}`),
	"shift+l": asks(`stack.swap {"stack":"$stack","with":"$right"}`),

	"tab":       asks(`stack.focus {"id":"$next"}`),
	"shift+tab": asks(`stack.focus {"id":"$prev"}`),
	"v":         asks(`stack.split {"stack":"$stack","direction":"right","focus":true}`),
	"-":         asks(`stack.split {"stack":"$stack","direction":"down","focus":true}`),
	"x":         asks(`pane.close {"id":"$1"}`),
	"z":         asks(`stack.zoom {"space":"$space"}`),
	"c":         dialogTitled("New tab"),
	"n":         asks(`tab.select {"id":"$tab2"}`),
	"p":         asks(`tab.select {"id":"$tab2"}`),
	"shift+g":   asks(`git.repos {"space":"$space"}`),
	"shift+x":   asks(`tab.close {"id":"$tab1"}`),
	"f":         asks(`client.resize {"cols":106,"rows":24}`),
	"b":         asks(`client.resize {"cols":101,"rows":23}`),
	"shift+n":   asks(`dir.list {}`),
	"shift+r":   asks(`config.reload`),
	"e":         asks(`pane.edit_scrollback {"pane":"$1","focus":true}`),
	"[":         asks(`pane.copy_mode {"pane":"$1","do":"start"}`),
	"r":         shows(func(f *fixture) bool { return f.model.mode.kind == resizeModeOn }),
	"w":         shows(func(f *fixture) bool { return f.model.mode.kind == navigateOn }),
	"o": {want: `pane.focus {"id":"$2"}`, before: func(f *fixture) {
		f.model.alerts.toasts.Add(f.model.now(), notify.Toast{Pane: string(f.model.space().Tabs[1].Pane.ID), Title: "done"})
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
	"a": {want: resize(50, 23), show: func(f *fixture) bool { return f.shownKind() == state.KindFiles }, before: func(f *fixture) {
		f.model.areas.make = func(*client.Client, *state.Tab) Area { return &testArea{title: "Files"} }
	}},
	// Tab 1 is open.
	"1": shows(func(f *fixture) bool { _, tab := f.client.Tab(); return tab.ID == f.client.Spaces()[0].Tabs[0].ID }),
	"2": asks(`tab.select {"id":"$tab2"}`),
	"3": {}, "4": {}, "5": {}, "6": {}, "7": {}, "8": {}, "9": {},
}

// twoTabs makes a group with two tabs.
func twoTabs(s *state.Session) {
	onePane(s)
	_, _ = s.NewTab(s.Spaces[0].ID, "", "")
}

// inGroupsAround puts a group on every side of the one in view if want is about
// groups, and names them in it.
func (f *fixture) inGroupsAround(want string) string {
	if !strings.HasPrefix(want, "stack.") {
		return want
	}
	f.server.Change(func(s *state.Session) {
		middle := s.Spaces[0].Stacks()[0].ID
		for _, d := range []state.Direction{state.Right, state.Left, state.Up, state.Down} {
			_, _ = s.SplitStack(middle, d, 0, "", "")
		}
	})
	f.settle()
	sp, middle := f.model.space(), f.client.Stack()
	all := sp.Stacks()
	i := slices.IndexFunc(all, func(st state.Stack) bool { return st.ID == middle })
	names := []string{"$stack", string(middle), "$space", string(sp.ID),
		"$next", string(all[(i+1)%len(all)].ID), "$prev", string(all[(i+len(all)-1)%len(all)].ID)}
	for name, d := range map[string]state.Direction{
		"$left": state.Left, "$right": state.Right, "$up": state.Up, "$down": state.Down,
	} {
		id, _ := sp.Neighbor(middle, d)
		names = append(names, name, string(id))
	}
	return strings.NewReplacer(names...).Replace(want)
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
			c.want = f.inGroupsAround(c.want)
			sp := f.client.Spaces()[0]
			want := strings.NewReplacer(
				"$1", string(sp.Tabs[0].Pane.ID), "$2", string(sp.Tabs[1].Pane.ID), "$space", string(sp.ID),
				"$tab1", string(sp.Tabs[0].ID), "$tab2", string(sp.Tabs[1].ID),
				"$stack", string(f.client.Stack()),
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
