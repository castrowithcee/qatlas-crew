package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// text is the screen without styles.
func (f *fixture) text() string { return ansi.Strip(f.model.View().Content) }

func (f *fixture) shows(want bool, parts ...string) {
	f.t.Helper()
	f.settle()
	for _, p := range parts {
		if strings.Contains(f.text(), p) != want {
			f.t.Errorf("%q shows: %t\n%s", p, !want, f.text())
		}
	}
}

// Each tab holds one list at full height. New is only there for spaces, and no
// agent is told by a word for its status.
func TestSidebarTabs(t *testing.T) {
	f := start(t, 100, 20, spacesNamed("api", "web"))
	pane := f.agent(f.space("web").Tabs[0], "codex", api.AgentBlocked)
	f.shows(true, "Spaces 2", "Agents 1", "+ New", "Menu", "« Hide sidebar")
	f.mustHave(false, "sort", "split", "agent:"+string(pane))
	f.on("agentstab")
	f.mustHave(true, "sort", "agent:"+string(pane))
	f.mustHave(false, "newspace", "space:"+string(f.space("web").ID))
	f.shows(true, "web · 1", "codex", "by space ▾", "Menu")
	f.shows(false, "+ New", "blocked")
	f.on("sort")
	f.shows(true, "by urgency ▾")
}

// The keys for spaces and agents choose their tab.
func TestSidebarKeysChooseTheTab(t *testing.T) {
	f := start(t, 100, 20, spacesNamed("api", "web"))
	for _, c := range []struct {
		action string
		agents bool
	}{{"next_agent", true}, {"next_workspace", false}, {"previous_agent", true}, {"workspace_picker", false}} {
		f.model.do(c.action)
		f.settle()
		if f.model.side.Agents != c.agents {
			t.Errorf("%s: agents %t", c.action, f.model.side.Agents)
		}
	}
}

// Numbers, arrows and the branch stay readable at every width.
func TestSidebarWidths(t *testing.T) {
	f := start(t, 100, 20, grouped)
	app := f.space("app")
	f.server.SetGit(app.ID, api.Git{Branch: "feature/a-rather-long-branch-name", Files: 14, Ahead: 2, Behind: 1})
	f.server.SetFolder(f.space("docs").ID, api.GitFolder{Repos: 12, Files: 31})
	for name, width := range map[string]int{"side_width_18": sideLeast, "side_width_26": sideDefault, "side_width_36": sideMost} {
		f.model.side.Width = width
		f.send(wakeMsg{})
		f.shows(true, "14 ↑2 ↓1", "feat", "12 repos 31")
		f.snapshot(name)
	}
}

// Every cell of the last row hides the sidebar, and every cell of the button of
// three rows brings it back.
func TestSidebarToggleAreas(t *testing.T) {
	f := start(t, 100, 20, onePane)
	for x := range sideDefault {
		f.tap(x, 19)
		if !f.model.side.Hidden {
			t.Fatalf("column %d does not hide", x)
		}
		f.tap(x%sideStrip, 17+x%3)
		if f.model.side.Hidden {
			t.Fatalf("column %d does not show", x%sideStrip)
		}
		f.clock.advance(DoubleClickWindow)
	}
}

// A sidebar set to vanish leaves a button in the tab row.
func TestSidebarGone(t *testing.T) {
	side := &Sidebar{file: filepath.Join(t.TempDir(), "client.json"), Settings: func() config.SidebarSettings {
		return config.SidebarSettings{Content: config.SidebarTabs, WhenHidden: config.SidebarGone}
	}}
	side.Narrow = func() int { return 0 }
	f := startSide(t, 100, 20, side, onePane)
	f.on("sidetoggle")
	f.want(resize(100, 19))
	f.shows(true, showLabel, "≡")
	f.snapshot("side_gone")
	f.on("sidetoggle")
	f.want(resize(100-sideDefault, 19))
	f.shows(false, showLabel)
	f.send(keys("ctrl+b", "b")...)
	f.send(keys("ctrl+b", "b")...)
	f.want(resize(100, 19), resize(100-sideDefault, 19))
	f.send(tea.WindowSizeMsg{Width: 100, Height: 3})
	f.model.View()
}
