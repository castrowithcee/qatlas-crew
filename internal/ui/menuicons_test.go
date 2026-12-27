package ui

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// wantTableIcons checks that every entry of the open menu has the icon of its action in the table.
func (f *fixture) wantTableIcons() {
	f.t.Helper()
	c, ok := f.model.pop.(*contextMenu)
	if !ok {
		f.t.Fatal("no menu")
	}
	styles := f.model.iconStyles()
	for i, e := range c.entries {
		name := look.ActionIcon(cmp.Or(e.as, e.label))
		if name == "" || c.menu.Icons[i] != styles.Icon(name) {
			f.t.Errorf("%q has the icon %q", e.label, c.menu.Icons[i])
		}
	}
}

func TestEveryEntryCarriesTheIconOfTheTable(t *testing.T) {
	f := start(t, wide, 40, threeTabs)
	sp, tabs := f.client.Spaces()[0], f.tabIDs()
	for _, open := range []func(){
		func() { f.model.spaceMenu(sp.ID, 1, 1) },
		func() { f.model.tabMenu(tabs[0], 1, 1) },
		func() { f.model.paneMenu(f.client.Focused(), 1, 1) },
		func() { f.model.agentMenu(f.client.Focused(), 1, 1) },
		func() { f.model.globalMenu(1, 1) },
		func() { f.model.listsMenu(1, 1) },
		func() { f.model.hostMenu("", 1, 1) },
	} {
		f.model.pop = nil
		open()
		if f.model.pop != nil {
			f.wantTableIcons()
		}
	}
	for _, menu := range narrowMenus {
		f.model.pop = nil
		f.model.openSubmenu(menu)
		f.wantTableIcons()
	}
}

func TestClickOnALineDoesNothing(t *testing.T) {
	f := start(t, wide, 24, threeTabs)
	f.rightClick("tab:" + string(f.tabIDs()[0]))
	c := f.model.pop.(*contextMenu)
	box := c.menu.Box(f.model.width, f.model.height)
	x, y := box.X+2, box.Y+2 // below the frame and the first entry
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
	if f.model.pop != c {
		t.Error("the menu closed")
	}
	f.want()
	if !strings.Contains(f.screen(), "├") {
		t.Error("no line")
	}
	f.press("down")
	if c.menu.At != 1 {
		t.Errorf("at %d", c.menu.At)
	}
}

func TestMenuShowsTheKeyBoundWhenItOpens(t *testing.T) {
	f := start(t, wide, 24, threeTabs)
	tab := f.tabIDs()[0]
	keys := func() []string {
		f.model.pop = nil
		f.model.tabMenu(tab, 1, 1)
		return f.model.pop.(*contextMenu).menu.Keys
	}
	if got := keys(); slices.Contains(got, "f7") {
		t.Fatalf("keys %q", got)
	}
	cfg, problems := config.Parse("config.yaml", []byte("format: 1\nkeys:\n  rename_tab: f7\n"))
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	f.model.side.Prompts = &Prompts{Keys: cfg.Keymap}
	if got := keys(); got[1] != "f7" {
		t.Errorf("keys %q", got)
	}
}
