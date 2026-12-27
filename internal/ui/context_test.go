package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func (f *fixture) rightClick(id string) {
	x, y := f.find(id)
	f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: x, Y: y},
		tea.MouseReleaseMsg{Button: tea.MouseRight, X: x, Y: y})
	f.settle()
}

// entries are the lines of the open menu, none without one.
func (f *fixture) entries() []string {
	if c, ok := f.model.pop.(*contextMenu); ok {
		return c.menu.Labels
	}
	return nil
}

func (f *fixture) wantEntries(want ...string) {
	f.t.Helper()
	if got := f.entries(); !slices.Equal(got, want) {
		f.t.Errorf("menu = %q, want %q", got, want)
	}
}

// choose clicks a line of the open menu.
func (f *fixture) choose(label string) {
	f.t.Helper()
	i := slices.Index(f.entries(), label)
	if i < 0 {
		f.t.Fatalf("no entry %q in %q", label, f.entries())
	}
	f.on(fmt.Sprintf("item:%d", i))
}

func (f *fixture) title() string {
	switch d := f.model.pop.(type) {
	case *dialog:
		return d.title
	case *searchList:
		return d.title
	case *snippetFill:
		return d.use.sn.Name
	}
	return ""
}

func (f *fixture) press(key ...string) {
	f.send(keys(key...)...)
	f.settle()
}

func TestSpaceMenu(t *testing.T) {
	f := start(t, wide, 24, spacesNamed("api", "web"))
	web := f.space("web").ID
	f.rightClick("space:" + string(web))
	f.wantEntries("Copy path", "Insert path into shell", "Pin to top", "Rename", "Close")
	f.choose("Rename")
	f.typeText("2")
	f.press("enter")
	f.want(fmt.Sprintf(`space.rename {"id":%q,"name":"web2"}`, web))

	f.rightClick("space:" + string(web))
	f.choose("Close")
	if f.title() != "Close space?" {
		t.Fatalf("dialog %q", f.title())
	}
	f.want() // nothing before the answer
	f.press("esc")
	f.want()
	f.rightClick("space:" + string(web))
	f.choose("Close")
	f.on("choice:0")
	f.want(fmt.Sprintf(`space.close {"id":%q}`, web))
}

func TestSpaceMenuWithWorktrees(t *testing.T) {
	f := start(t, wide, 24, grouped)
	app := f.space("app").ID
	f.rightClick("space:" + string(app))
	f.wantEntries("Copy path", "Insert path into shell", "Pin to top", "Rename", "Close group", "New worktree...", "Open worktree...", "Collapse")
	f.choose("Collapse")
	if !f.model.collapsed(f.space("app")) {
		t.Error("not collapsed")
	}
	f.rightClick("space:" + string(app))
	f.wantEntries("Copy path", "Insert path into shell", "Pin to top", "Rename", "Close group", "New worktree...", "Open worktree...", "Expand")
	f.choose("Expand")
	f.settle()
	f.rightClick("space:" + string(f.space("app").Groups[0].ID))
	f.wantEntries("Open", "Copy path", "Insert path into shell", "Close", "Delete worktree checkout...")
}

func TestTabMenu(t *testing.T) {
	f := start(t, wide, 24, threeTabs)
	sp, ids := f.client.Spaces()[0], f.tabIDs()
	f.rightClick("tab:" + string(ids[1]))
	f.wantEntries("New tab", "Rename", "Copy path", "Close")
	f.choose("New tab")
	f.press("enter")
	f.want(fmt.Sprintf(`tab.create {"space":%q,"focus":true}`, sp.ID))

	f.rightClick("tab:" + string(ids[1]))
	f.choose("Rename")
	f.settle()
	f.typeText("x")
	f.press("enter")
	got := f.requests()
	if len(got) != 2 || !strings.HasPrefix(got[0], "tab.select") || !strings.HasPrefix(got[1], "tab.rename") {
		t.Errorf("rename asks for %q", got)
	}

	f.rightClick("tab:" + string(ids[2]))
	f.choose("Close")
	f.want(fmt.Sprintf(`tab.close {"id":%q}`, ids[2]))
}

func TestClosingTheLastOfASpaceAsks(t *testing.T) {
	for _, c := range []struct{ key, title, method string }{
		{"x", "Close pane?", api.MethodPaneClose},
		{"shift+x", "Close tab?", api.MethodTabClose},
	} {
		f := start(t, wide, 25, spacesNamed("api", "web"))
		f.press("ctrl+b", c.key)
		f.want()
		if f.title() != c.title {
			t.Fatalf("dialog %q, want %q", f.title(), c.title)
		}
		f.press("enter")
		if got := f.requests(); len(got) != 1 || !strings.HasPrefix(got[0], c.method+" ") {
			t.Errorf("%s: asks for %q", c.key, got)
		}
	}
}

func TestPaneMenu(t *testing.T) {
	f := start(t, wide, 24, panes)
	ids := f.paneIDs()
	f.rightClick("pane:" + string(ids[1]))
	f.wantEntries("Copy path", "Rename pane", "Swap with focused pane", "Move to…", "Last pane",
		"Split right", "Split down", "Zoom", "Clear screen",
		"Save as snippet", "Snippets", "Send right-clicks to pane", "Close pane")
	for label, want := range map[string]string{
		"Split right":  `pane.split {"pane":%q,"direction":"right","focus":true}`,
		"Split down":   `pane.split {"pane":%q,"direction":"down","focus":true}`,
		"Close pane":   `pane.close {"id":%q}`,
		"Zoom":         `pane.zoom {"id":%q}`,
		"Clear screen": `pane.clear {"id":%q}`,
	} {
		f := start(t, wide, 24, panes)
		id := f.paneIDs()[1]
		f.rightClick("pane:" + string(id))
		f.choose(label)
		f.want(fmt.Sprintf(want, id))
	}
}

func TestPaneMenuSwaps(t *testing.T) {
	f := start(t, wide, 24, panes)
	ids := f.paneIDs()
	f.rightClick("pane:" + string(ids[1]))
	f.choose("Swap with focused pane")
	f.want(fmt.Sprintf(`pane.swap {"pane":%q,"with":%q}`, ids[0], ids[1]))
}

func TestPaneMenuMoves(t *testing.T) {
	f := start(t, wide, 24, func(s *state.Session) {
		panes(s)
		s.NewSpace("two", "")
	})
	ids := f.paneIDs()
	two := f.space("two")
	open := func() {
		f.rightClick("pane:" + string(ids[1]))
		f.choose("Move to…")
		f.wantEntries("one · new tab", "two · 1", "two · new tab", "New space")
	}
	open()
	f.choose("two · 1")
	f.wantEntries("Right", "Down", "Left", "Up")
	f.choose("Down")
	f.want(fmt.Sprintf(`pane.move {"pane":%q,"tab":%q,"direction":"down","focus":true}`, ids[1], two.Tabs[0].ID))
	open()
	f.choose("two · new tab")
	f.want(fmt.Sprintf(`pane.move {"pane":%q,"space":%q,"focus":true}`, ids[1], two.ID))
	open()
	f.choose("New space")
	f.want(fmt.Sprintf(`pane.move {"pane":%q,"new_space":true,"focus":true}`, ids[1]))
	f.rightClick("pane:" + string(ids[1]))
	f.choose("Last pane")
	f.want("pane.focus_last")
}

func TestPaneName(t *testing.T) {
	f := start(t, wide, 24, panes)
	id := f.paneIDs()[0]
	f.rightClick("pane:" + string(id))
	f.choose("Rename pane")
	f.typeText("logs")
	f.press("enter")
	f.want(fmt.Sprintf(`pane.rename {"id":%q,"name":"logs"}`, id))
	f.rightClick("frame:" + string(id))
	f.choose("Clear pane name")
	f.want(fmt.Sprintf(`pane.rename {"id":%q,"name":""}`, id))
}

func TestRightClickPassthrough(t *testing.T) {
	f := start(t, wide, 24, onePane)
	id := f.paneIDs()[0]
	screen := clienttest.Screen(80, 23, "vim")
	screen.Mouse = proto.MouseButtons
	f.server.Show(id, screen)
	f.settle()
	pane := "pane:" + string(id)

	f.rightClick(pane)
	f.choose("Send right-clicks to pane")
	f.requests()
	f.rightClick(pane)
	f.wantEntries()
	if got := f.requests(); len(got) == 0 || !strings.HasPrefix(got[0], "pane.mouse") {
		t.Errorf("the program got %q", got)
	}
	x, y := f.find(pane)
	f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: x, Y: y, Mod: tea.ModCtrl},
		tea.MouseReleaseMsg{Button: tea.MouseRight, X: x, Y: y, Mod: tea.ModCtrl})
	f.settle()
	f.choose("Use qcrew right-click menu")
}

func TestLongPressMenus(t *testing.T) {
	f := start(t, wide, 24, spacesNamed("api"))
	hold := func(id string) {
		x, y := f.find(id)
		f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
		f.clock.advance(LongPressDelay)
		f.send(longMsg{}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
		f.settle()
	}
	pane := f.paneIDs()[0]
	hold("pane:" + string(pane))
	f.wantEntries("Copy path", "Rename pane", "Move to…", "Last pane", "Split right", "Split down",
		"Clear screen", "Save as snippet", "Snippets", "Send right-clicks to pane", "Close pane")
	f.press("esc")
	hold("space:" + string(f.space("api").ID))
	f.wantEntries("Copy path", "Insert path into shell", "Pin to top", "Rename", "Close")
	f.press("esc")

	screen := clienttest.Screen(80, 23, "vim")
	screen.Mouse = proto.MouseButtons
	f.server.Show(pane, screen)
	f.settle()
	hold("pane:" + string(pane))
	f.wantEntries() // the program has the mouse
}

func TestGlobalMenu(t *testing.T) {
	for name, c := range map[string]struct {
		width  int
		hidden bool
	}{"sidebar": {wide, false}, "strip": {wide, true}, "narrow": {60, false}} {
		f := start(t, c.width, 24, onePane)
		if c.hidden {
			f.model.toggleSide()
		}
		f.on("menu")
		if got := f.entries(); !slices.Equal(got, []string{"Settings", "Actions", "Keys", "Go to", "Snippets", "Reload config", "Doctor", "Detach"}) {
			t.Fatalf("%s: menu = %q", name, got)
		}
		f.requests()
		f.choose("Keys")
		if f.title() != "Keys" {
			t.Errorf("%s: dialog %q", name, f.title())
		}
		f.press("esc")
		f.on("menu")
		f.choose("Reload config")
		f.settle()
		f.want("config.reload")
		f.press("enter")
		f.on("menu")
		f.choose("Detach")
		if !f.model.done {
			t.Errorf("%s: still attached", name)
		}
	}
}

func TestReloadShowsProblems(t *testing.T) {
	f := start(t, wide, 24, onePane)
	f.server.Problems("config.yaml:2: broken\x1b[31m")
	f.press("ctrl+b", "shift+r")
	d, ok := f.model.pop.(*dialog)
	if !ok || !slices.Equal(d.lines, []string{"1 error in the settings", "config.yaml:2: broken[31m"}) {
		t.Errorf("dialog = %+v", f.model.pop)
	}
}

func TestEveryActionCanRun(t *testing.T) {
	runnable := 0
	for _, a := range config.Actions {
		if a.Navigate {
			continue // a key of the mode, nothing to run
		}
		runnable++
		if a.Help == "" || (actions[a.Name] == nil) == (indexed[a.Name] == nil) || a.Indexed != (indexed[a.Name] != nil) {
			t.Errorf("%s: description or handler wrong", a.Name)
		}
		if !slices.Contains(config.Groups, a.Group) {
			t.Errorf("%s: no group, so the key list leaves it out", a.Name)
		}
	}
	if n := len(actions) + len(indexed); n != runnable {
		t.Errorf("%d handlers for %d actions", n, runnable)
	}
}

func TestMenuTakesTheKeysAndCloses(t *testing.T) {
	f := start(t, wide, 24, threeTabs)
	tab := "tab:" + string(f.current())
	f.rightClick(tab)
	f.send(keys("down", "down", "down", "up")...) // to "Rename"
	f.press("esc")
	f.wantEntries()
	f.want()

	f.rightClick(tab)
	f.tap(1, 20) // beside it, over the sidebar
	f.wantEntries()
	x, y := f.find("new")
	f.rightClick(tab)
	f.tap(x, y+10)
	f.want() // nothing under the menu got the click

	f.rightClick(tab)
	f.send(keys("down", "down", "down")...)
	f.press("enter")
	if got := f.requests(); len(got) != 1 || !strings.HasPrefix(got[0], "tab.close") {
		t.Errorf("enter asks for %q", got)
	}
}

func TestMenusAndDialogsCloseWithTheirObject(t *testing.T) {
	f := start(t, wide, 24, threeTabs)
	id := f.tabIDs()[1]
	f.rightClick("tab:" + string(id))
	f.server.Change(func(s *state.Session) { _ = s.CloseTab(id) })
	f.settle()
	f.wantEntries()

	space := f.client.Spaces()[0].ID
	f.server.Change(func(s *state.Session) { s.NewSpace("two", "") })
	f.settle()
	f.press("ctrl+b", "shift+d")
	f.server.Change(func(s *state.Session) { _ = s.CloseSpace(space) })
	f.settle()
	if f.title() != "" {
		t.Errorf("dialog %q is left", f.title())
	}
	f.press("enter")
	if got := f.requests(); len(got) != 1 || !strings.HasPrefix(got[0], "pane.key") {
		t.Errorf("enter asks for %q", got)
	}
}

func TestMenuAndDialogScreens(t *testing.T) {
	f := start(t, wide, 16, panes)
	ids := f.paneIDs()
	x, y := f.find("pane:" + string(ids[2]))
	right := func(x, y int) {
		f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: x, Y: y},
			tea.MouseReleaseMsg{Button: tea.MouseRight, X: x, Y: y})
	}
	right(x+38, y+5) // the menu would leave the screen there
	f.snapshot("menu_edge")
	f.send(tea.WindowSizeMsg{Width: 20, Height: 6})
	f.snapshot("menu_tiny")
	f.press("esc")

	f.send(tea.WindowSizeMsg{Width: wide, Height: 16})
	f.press("ctrl+b", "shift+d")
	f.snapshot("dialog_close")
	f.press("esc", "ctrl+b", "shift+w")
	f.snapshot("dialog_rename")
	f.send(tea.WindowSizeMsg{Width: 20, Height: 4})
	f.snapshot("dialog_tiny")
	for w := range 8 {
		for h := range 8 {
			f.send(tea.WindowSizeMsg{Width: w, Height: h})
			f.model.View()
		}
	}
}
