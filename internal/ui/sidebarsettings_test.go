package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// reload writes the settings file anew and has the client read it.
func (f *fixture) reload(path, lines string) {
	f.t.Helper()
	if err := os.WriteFile(path, []byte(settingsFile+lines), 0o600); err != nil {
		f.t.Fatal(err)
	}
	f.model.reloadConfig()
	f.settle()
	f.model.pop = nil // what the reload says
	f.model.relayout()
}

func TestSidebarWidthSettings(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	if got := f.model.sideWidth(); got != 26 {
		t.Fatalf("by default %d", got)
	}
	for _, c := range []struct {
		lines           string
		dragged, expect int
	}{
		{"sidebar_width: 30\n", 0, 30},
		{"sidebar_width: 90\n", 0, 36},
		{"sidebar_width: 30\n", 22, 22}, // what was dragged goes first
		{"sidebar_min_width: 30\n", 22, 30},
		{"sidebar_max_width: 20\n", 0, 20},
		{"sidebar_width: 500\nsidebar_max_width: 500\n", 0, wide - 1},
		{"sidebar_width: 1\nsidebar_min_width: 1\n", 0, 1},
		{"sidebar_min_width: 40\n", 0, 26}, // wrong, so the defaults
	} {
		f.model.side.Width = c.dragged
		f.reload(path, c.lines)
		if got := f.model.sideWidth(); got != c.expect {
			t.Errorf("%q dragged %d: %d, want %d", c.lines, c.dragged, got, c.expect)
		}
		f.model.View()
		f.reload(path, c.lines+"sidebar_content: stacked\n")
		f.model.View()
	}
}

func TestSidebarDragKeepsItsBounds(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.reload(path, "sidebar_max_width: 50\nsidebar_width: 40\n")
	f.drag(39, 5, [2]int{47, 5})
	if got := f.model.sideWidth(); got != 48 {
		t.Errorf("dragged to %d", got)
	}
	f.drag(47, 5, [2]int{70, 5})
	if got := f.model.sideWidth(); got != 50 {
		t.Errorf("dragged beyond to %d", got)
	}
}

func TestSidebarStartsCollapsed(t *testing.T) {
	set := config.DefaultSidebar()
	set.StartCollapsed = true
	settings := func() config.SidebarSettings { return set }
	file := filepath.Join(t.TempDir(), "client.json")
	for _, c := range []struct {
		name   string
		side   *Sidebar
		hidden bool
	}{
		{"by default", &Sidebar{}, false},
		{"set", &Sidebar{file: file, Settings: settings}, true},
	} {
		c.side.Narrow = func() int { return 0 }
		f := startSide(t, 100, 21, c.side, onePane)
		if f.model.side.Hidden != c.hidden {
			t.Errorf("%s: hidden %t", c.name, f.model.side.Hidden)
		}
		c.side.save()
	}
	// Saving did not make it a choice of the user, showing it does.
	side, err := LoadSidebar(file)
	if err != nil || side.Folded != nil {
		t.Fatalf("%+v, %v", side, err)
	}
	side.Settings, side.Narrow = settings, func() int { return 0 }
	f := startSide(t, 100, 21, side, onePane)
	f.on("sidetoggle")
	side, err = LoadSidebar(file)
	if err != nil {
		t.Fatal(err)
	}
	side.Settings, side.Narrow = settings, func() int { return 0 }
	if f := startSide(t, 100, 21, side, onePane); f.model.side.Hidden {
		t.Error("what the user chose does not count")
	}
}

func TestStartCollapsedLeavesARunningClient(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.reload(path, "sidebar_start_collapsed: true\n")
	if f.model.side.Hidden || !f.model.side.settings().StartCollapsed {
		t.Errorf("hidden %t", f.model.side.Hidden)
	}
}

func TestStatusSymbols(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.server.SetAgents(f.model.space().Tabs[0].ID, api.AgentBlocked)
	f.settle()
	dot := func(status string) string { s, _ := AgentDot(status); return s }
	if got := dot(api.AgentBlocked) + dot(api.AgentWorking) + dot(api.AgentDone) + dot(api.AgentIdle); got != "●●●○" {
		t.Errorf("by default %s", got)
	}
	f.reload(path, "status_indicators: symbols\n")
	if got := dot(api.AgentBlocked) + dot(api.AgentWorking) + dot(api.AgentDone) + dot(api.AgentIdle) + dot(""); got != "×◐✓○·" {
		t.Errorf("symbols %s", got)
	}
	f.reload(path, "")
	if dot(api.AgentBlocked) != "●" {
		t.Error("the symbols stayed")
	}
}

func TestStatusSymbolScreen(t *testing.T) {
	set := config.DefaultSidebar()
	set.Indicators = config.IndicatorSymbols
	side := &Sidebar{Agents: true, Narrow: func() int { return 0 }, Settings: func() config.SidebarSettings { return set }}
	f := startSide(t, 80, 24, side, spacesNamed("waits", "works", "done", "idle", "shell"))
	for name, status := range map[string]string{"waits": api.AgentBlocked, "works": api.AgentWorking,
		"done": api.AgentDone, "idle": api.AgentIdle} {
		f.agent(f.space(name).Tabs[0], "claude", status)
	}
	f.snapshot("side_status_symbols")
	indicators = config.IndicatorDots
}

func TestRedrawOnFocusGained(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	redraws := func() bool {
		_, cmd := f.model.Update(tea.FocusMsg{})
		return clears(cmd)
	}
	if !redraws() {
		t.Error("by default nothing is drawn again")
	}
	f.reload(path, "redraw_on_focus_gained: false\n")
	if redraws() {
		t.Error("drawn again although switched off")
	}
}

func clears(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		return slices.ContainsFunc(batch, clears)
	}
	return msg == tea.ClearScreen()
}

func TestNewSpaceAsksForItsName(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	pick := func() {
		f.server.SetDirs(folders("/work", "/", "alpha"))
		f.on("newspace")
		f.settle()
		f.server.Requests()
		f.press("enter")
	}
	pick()
	f.want(created("work", "/work"))
	f.reload(path, "prompt_new_workspace_name: true\n")
	f.server.Requests()
	pick()
	f.asks("New space")
	f.want()
	f.press("a", "p", "i", "enter")
	f.want(`space.create {"name":"api","focus":true,"dir":"/work"}`) // a given name stays
	pick()
	f.press("backspace", "enter") // an empty name is that of the folder
	f.want(created("work", "/work"))
	pick()
	f.press("esc")
	f.want()
}

func TestClosingASpaceWithoutAsking(t *testing.T) {
	f, path := startSettings(t, wide, 24, settingsFile)
	f.server.Change(spacesNamed("two", "three"))
	f.settle()
	f.server.Requests()
	f.model.askCloseSpace(f.space("two").ID)
	f.asks("Close space?")
	f.model.pop = nil
	f.reload(path, "confirm_close: never\n")
	f.server.Requests()
	two := f.space("two").ID
	f.model.askCloseSpace(two)
	f.want(target2(api.MethodSpaceClose, two))
	f.offer(&keptArea{testArea{title: "Files"}, WorkAtRisk})
	f.model.client.Act(api.MethodSpaceSelect, api.Target{ID: f.space("three").ID})
	f.settle()
	f.on("area:files")
	f.requests()
	f.model.askCloseSpace(f.space("three").ID)
	f.asks("Close space?")
	f.want()
	f.model.pop = nil
	f.model.closeView("files") // else the other space has them too
	f.model.client.Act(api.MethodSpaceSelect, api.Target{ID: f.space("one").ID})
	f.requests()
	last := f.model.space().Tabs[0] // the last one of its space
	f.model.closeTabID(last.ID)
	f.want(target2(api.MethodTabClose, last.ID))
}
