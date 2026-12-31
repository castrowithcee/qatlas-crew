package ui

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// startNarrow is a user interface with the default limit of the narrow view.
func startNarrow(t *testing.T, width, height int, setup func(*state.Session)) *fixture {
	t.Helper()
	return startSide(t, width, height, &Sidebar{}, setup)
}

// wheelTo turns the wheel until a surface shows.
func (f *fixture) wheelTo(id string) {
	f.t.Helper()
	for range 100 {
		if f.has(id) {
			return
		}
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 5, Y: f.model.height / 2})
		f.settle()
	}
	f.t.Fatalf("no surface %s", id)
}

// line taps a line of the switcher, which it opens first.
func (f *fixture) line(id string) {
	f.t.Helper()
	f.on("switch")
	f.settle()
	if strings.HasPrefix(id, "agent:") {
		f.on("agentstab")
		f.settle()
	}
	f.wheelTo("sw:" + id)
	f.on("sw:" + id)
	f.settle()
}

// sub taps a line of a submenu of the switcher.
func (f *fixture) sub(menu, label string) {
	f.t.Helper()
	f.line("menu:" + menu)
	i := slices.Index(f.entries(), label)
	if i < 0 {
		f.t.Fatalf("no entry %q in %q", label, f.entries())
	}
	f.wheelTo("item:" + strconv.Itoa(i))
	f.on("item:" + strconv.Itoa(i))
	f.settle()
}

func (f *fixture) longPress(id string) {
	x, y := f.find(id)
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.clock.advance(LongPressDelay)
	f.send(longMsg{})
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
}

// crowded makes the space "one" with three tabs in a group and the space "two".
func crowded(s *state.Session) {
	onePane(s)
	sp, _ := s.FindSpace(s.Spaces[0].ID)
	_, _ = s.NewTab(sp.ID, "", "")
	_, _ = s.NewTab(sp.ID, "", "")
	s.NewSpace("two", "")
}

// tapped starts the narrow view over crowded with the first tab in view, an agent
// in the third one and a group on every side of theirs.
func tapped(t *testing.T) (*fixture, state.ID) {
	t.Helper()
	f := startNarrow(t, 40, 30, crowded)
	f.server.Change(func(s *state.Session) {
		middle := s.Spaces[0].Stacks()[0].ID
		for _, d := range []state.Direction{state.Right, state.Left, state.Up, state.Down} {
			_, _ = s.SplitStack(middle, d, 0, "", "")
		}
	})
	f.settle()
	agent := f.agent(f.model.space().Tabs[2], "claude", api.AgentBlocked)
	f.requests()
	return f, agent
}

// sends checks that a request with these pieces went out.
func (f *fixture) sends(pieces ...string) {
	f.t.Helper()
	got := f.requests()
	if !slices.ContainsFunc(got, func(r string) bool {
		return !slices.ContainsFunc(pieces, func(p string) bool { return !strings.Contains(r, p) })
	}) {
		f.t.Errorf("no request with %q in %q", pieces, got)
	}
}

func (f *fixture) asks(title string) {
	f.t.Helper()
	if got := f.title(); got != title {
		f.t.Errorf("dialog %q, want %q", got, title)
	}
}

func (f *fixture) secondTab() state.ID { return f.model.space().Tabs[1].ID }

type way func(f *fixture, agent state.ID)

func paneEntry(menu, label string, pieces ...string) way {
	return func(f *fixture, _ state.ID) {
		f.sub(menu, label)
		f.sends(pieces...)
	}
}

func moving(label, method string) way {
	return paneEntry("Group", label, method+" ")
}

func dialogEntry(menu, label, title string) way {
	return func(f *fixture, _ state.ID) {
		f.sub(menu, label)
		f.asks(title)
	}
}

func modeWay(menu, label string, kind modeKind, method string, taps ...string) way {
	return func(f *fixture, _ state.ID) {
		f.sub(menu, label)
		if f.model.mode.kind != kind {
			f.t.Fatalf("mode %v, want %v", f.model.mode.kind, kind)
		}
		f.requests()
		for _, key := range taps {
			f.on("mode:" + key)
			f.settle()
		}
		f.sends(method)
	}
}

func agentWay(label string) way {
	return func(f *fixture, agent state.ID) {
		f.line("do:" + label)
		f.sends(api.MethodPaneFocus+" ", string(agent))
	}
}

// ways reaches every action by tapping only: clicks, long presses and wheel.
var ways = map[string]way{
	"split_vertical":      paneEntry("Pane", "Split right", api.MethodStackSplit, `"direction":"right"`),
	"split_horizontal":    paneEntry("Pane", "Split down", api.MethodStackSplit, `"direction":"down"`),
	"split_left":          paneEntry("Pane", "Split left", api.MethodStackSplit, `"direction":"left"`),
	"split_up":            paneEntry("Pane", "Split up", api.MethodStackSplit, `"direction":"up"`),
	"focus_pane_left":     moving("Focus left", api.MethodStackFocus),
	"focus_pane_down":     moving("Focus down", api.MethodStackFocus),
	"focus_pane_up":       moving("Focus up", api.MethodStackFocus),
	"focus_pane_right":    moving("Focus right", api.MethodStackFocus),
	"cycle_pane_next":     paneEntry("Group", "Next group", api.MethodStackFocus+" "),
	"cycle_pane_previous": paneEntry("Group", "Previous group", api.MethodStackFocus+" "),
	"last_pane":           paneEntry("Group", "Last group", api.MethodStackFocusLast),
	"swap_pane_left":      moving("Swap left", api.MethodStackSwap),
	"swap_pane_down":      moving("Swap down", api.MethodStackSwap),
	"swap_pane_up":        moving("Swap up", api.MethodStackSwap),
	"swap_pane_right":     moving("Swap right", api.MethodStackSwap),
	"zoom":                paneEntry("Pane", "Zoom", api.MethodStackZoom),
	"even_panes":          paneEntry("Group", "Even out the row", api.MethodStackEven),
	"copy_mode": modeWay("Pane", "Copy mode", copyModeOn, api.MethodPaneCopyMode,
		"down", "up", "left", "right", "pgup", "pgdown", "home", "end", "v", "V", "y"),
	"edit_scrollback": paneEntry("Pane", "Output in editor", api.MethodPaneEditScrollback),
	"clear_pane":      paneEntry("Pane", "Clear screen", api.MethodPaneClear),
	"put_in_terminal": func(f *fixture, _ state.ID) {
		text := "ls"
		f.model.mark = marking{pane: f.client.Focused(), text: &text}
		f.sub("Pane", putLabel)
		f.sends(api.MethodPanePaste + " ")
	},
	"save_snippet": dialogEntry("Pane", "Save as snippet", "Snippets"), // no folder for them here
	"rename_pane":  dialogEntry("Pane", "Rename pane", "Rename pane"),
	"close_pane":   paneEntry("Pane", "Close pane", api.MethodPaneClose),
	"new_agent": func(f *fixture, _ state.ID) {
		f.line("newagent")
		f.asks(newAgentTitle)
	},
	"new_tab": func(f *fixture, _ state.ID) {
		f.line("newtab")
		f.press("enter")
		f.sends(api.MethodTabCreate)
	},
	"next_tab":     paneEntry("Tab", "Next tab", api.MethodTabSelect),
	"previous_tab": paneEntry("Tab", "Previous tab", api.MethodTabSelect),
	"switch_tab": func(f *fixture, _ state.ID) {
		id := f.secondTab()
		f.line("tab:" + string(id))
		f.sends(api.MethodTabSelect, string(id))
	},
	"rename_tab": dialogEntry("Tab", "Rename tab", "Rename tab"),
	"move_tab_previous": func(f *fixture, _ state.ID) {
		f.line("tab:" + string(f.secondTab()))
		f.requests()
		f.sub("Tab", "Move to front")
		f.sends(api.MethodTabMove)
	},
	"move_tab_next": paneEntry("Tab", "Move to back", api.MethodTabMove),
	"close_tab":     paneEntry("Tab", "Close tab", api.MethodTabClose),
	"new_workspace": func(f *fixture, _ state.ID) {
		f.line("newspace")
		if f.model.picker == nil {
			f.t.Error("no picker")
		}
	},
	"workspace_picker": func(f *fixture, _ state.ID) {
		f.sub("Space", "Choose a space")
		f.on("mode:" + actSpaceList)
		f.wantEntries("one", "two")
	},
	"previous_workspace": paneEntry("Space", "Previous space", "select"),
	"next_workspace":     paneEntry("Space", "Next space", "select"),
	"switch_workspace": func(f *fixture, _ state.ID) {
		f.line("space:" + string(f.space("two").ID))
		f.sends("select")
	},
	"rename_workspace": dialogEntry("Space", "Rename space", "Rename space"),
	"close_workspace":  dialogEntry("Space", "Close space", "Close space?"),
	"new_worktree":     paneEntry("Space", "New worktree...", api.MethodGitRepos),
	"open_worktree":    paneEntry("Space", "Open worktree...", api.MethodGitRepos),
	"remove_worktree":  dialogEntry("Space", "Delete worktree checkout...", "Worktrees"),
	"previous_agent":   agentWay("previous_agent"),
	"next_agent":       agentWay("next_agent"),
	"focus_agent": func(f *fixture, agent state.ID) {
		f.line("agent:" + string(agent))
		f.sends(api.MethodPaneFocus+" ", string(agent))
	},
	"open_notification_target": func(f *fixture, agent state.ID) {
		f.model.alerts.toasts.Add(f.clock.now(), notify.Toast{Pane: string(agent), Title: "done"})
		f.line("do:open_notification_target")
		f.sends(api.MethodPaneFocus+" ", string(agent))
	},
	"fullscreen": func(f *fixture, _ state.ID) {
		f.line("do:fullscreen")
		if !f.model.full {
			f.t.Fatal("not full")
		}
		f.on("unfull")
		if f.model.full {
			f.t.Error("no way back")
		}
	},
	"reload_config": func(f *fixture, _ state.ID) {
		f.line("do:reload_config")
		f.sends(api.MethodConfigReload)
	},
	"tour": func(f *fixture, _ state.ID) {
		f.line("do:tour")
		if !f.model.tour.on {
			f.t.Error("no tour")
		}
	},
	"settings": func(f *fixture, _ state.ID) {
		f.line("do:settings")
		f.asks("Settings") // there is no file here
	},
	"help": func(f *fixture, _ state.ID) {
		f.line("do:help")
		f.asks("Keys")
	},
	"all_files": func(f *fixture, _ state.ID) {
		f.offer(&testKeeper{testArea: testArea{title: "Files"}})
		f.line("do:all_files")
		if !f.model.inFiles() {
			f.t.Error("no window")
		}
	},
	"goto": func(f *fixture, agent state.ID) {
		f.line("do:goto")
		f.asks("Go to")
		f.on("row:p:" + string(agent))
		f.sends(api.MethodPaneFocus+" ", string(agent))
	},
	"snippets": func(f *fixture, _ state.ID) {
		f.line("do:snippets")
		f.asks("Snippets")
	},
	"transfers": func(f *fixture, _ state.ID) {
		f.line("do:transfers")
		if !f.model.transfersShow() {
			f.t.Error("no window")
		}
	},
	"clone_repository": func(f *fixture, _ state.ID) {
		f.line("do:clone_repository")
		if _, ok := f.model.pop.(*cloneForm); !ok {
			f.t.Error("no window")
		}
	},
	"clones": func(f *fixture, _ state.ID) {
		f.line("do:clones")
		if got := f.model.hint.said(); got != "No repository is being cloned" {
			f.t.Errorf("hint %q", got)
		}
	},
	"doctor": func(f *fixture, _ state.ID) {
		withSetup(f)
		f.line("do:doctor")
		f.finds([]string{"0 errors, 0 warnings"})
	},
	"leftovers": func(f *fixture, _ state.ID) {
		f.line("do:leftovers")
		f.asks(leftoversTitle)
	},
	"trash": func(f *fixture, _ state.ID) {
		f.line("do:trash")
		f.asks(trashTitle)
	},
	"session": func(f *fixture, _ state.ID) {
		withSessions(f)
		f.line("do:session")
		f.asks("Sessions")
	},
	"update": func(f *fixture, _ state.ID) {
		updating(f, "v1.1.0")
		f.line("do:update")
		f.asks(updateWindow)
	},
	"detach": func(f *fixture, _ state.ID) {
		f.on("switch")
		f.wheelTo("sw:do:detach")
		f.on("sw:do:detach")
		if !f.model.done {
			f.t.Error("still attached")
		}
	},
}

const oneGroup = "one group shows alone, so there is no border to move"

// senseless are the actions the narrow view has nothing for.
var senseless = map[string]string{
	"toggle_sidebar":        "there is no sidebar",
	"toggle_second_sidebar": "views show one at a time, in place of the terminal",
	"cycle_area":            "the switcher lists the areas by name",
	"full_width":            "a view fills the screen",
	"resize_mode":           oneGroup, "resize_pane_left": oneGroup, "resize_pane_down": oneGroup,
	"resize_pane_up": oneGroup, "resize_pane_right": oneGroup,
}

func TestEveryActionByTapping(t *testing.T) {
	for _, a := range config.Actions {
		if a.Navigate || senseless[a.Name] != "" {
			continue
		}
		t.Run(a.Name, func(t *testing.T) {
			walk, ok := ways[a.Name]
			if !ok {
				t.Fatalf("no way to %s by tapping", a.Name)
			}
			f, agent := tapped(t)
			walk(f, agent)
		})
	}
}

func TestOwnCommandsAndAreasByTapping(t *testing.T) {
	cfg, probs := config.Parse("config.yaml", []byte("format: 1\ncommands:\n  - key: prefix+i\n    command: run it\n"))
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	f, _ := tapped(t)
	f.model.side.Prompts = &Prompts{Keys: cfg.Keymap}
	f.line("menu:Commands")
	f.wantEntries("run it")
	f.choose("run it")
	f.sends(api.MethodCommandRun)

	files := &testArea{title: "Files"}
	f.offer(files)
	f.line("area:files")
	f.settle()
	f.took(files, "shown")
	l := f.model.layout()
	if at := l.dock[0].at; at != (Rect{0, 0, f.model.width, l.foot.Y}) {
		t.Errorf("the files do not fill the screen: %+v", at)
	}
	f.on("back")
	f.settle()
	if f.shownKind() != state.KindTerminal {
		t.Error("no way back to the terminal")
	}
}

func TestLongPressInTheNarrowView(t *testing.T) {
	f, _ := tapped(t)
	f.on("switch")
	f.longPress("sw:space:" + string(f.space("two").ID))
	f.wantEntries("Copy path", "Insert path into shell", "Pin to top", "Rename", "Open beside", "New agent", "Close")
	f.press("esc")
	f.on("switch")
	f.longPress("sw:tab:" + string(f.secondTab()))
	f.wantEntries("New tab", "Rename", "Copy path", "Close")
	f.press("esc")
	f.longPress("pane:" + string(f.client.Focused()))
	if !slices.Contains(f.entries(), "Split right") {
		t.Errorf("pane menu %q", f.entries())
	}
}

func TestNoMoreThanTwoRowsBesideTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{20, 8}, {40, 20}, {52, 12}, {64, 30}} {
		f := startNarrow(t, size[0], size[1], crowded)
		f.agent(f.model.space().Tabs[0], "claude", api.AgentWorking)
		check := func(when string) {
			t.Helper()
			l := f.model.layout()
			if l.panes.Y != 0 || size[1]-l.panes.Height > 2 || l.side.Width != 0 || l.row.Height != 0 {
				t.Errorf("%s at %v: %+v", when, size, l)
			}
			if r, _ := f.model.modeBox(l.panes); r.Height > 0 {
				t.Errorf("%s at %v: a badge covers the terminal", when, size)
			}
		}
		check("plain")
		f.send(keys("ctrl+b", "[")...)
		f.settle()
		check("copy mode")
		f.send(keys("esc", "ctrl+b", "r")...)
		f.settle()
		check("resize mode")
		f.send(keys("esc")...)
		check("after the modes")
	}
}

func TestTurningThePhone(t *testing.T) {
	f := start(t, 100, 20, crowded)
	f.model.side.Narrow = nil
	f.send(wakeMsg{})
	tab := f.model.space().Tabs[0].ID
	f.press("ctrl+b", "T")
	f.typeText("x")
	f.send(tea.WindowSizeMsg{Width: 40, Height: 30})
	f.settle()
	f.asks("Rename tab")
	f.send(tea.WindowSizeMsg{Width: 100, Height: 20})
	f.settle()
	f.asks("Rename tab")
	f.requests()
	f.press("enter")
	f.sends(api.MethodTabRename, string(tab), `x"`)

	f.send(tea.WindowSizeMsg{Width: 40, Height: 30})
	f.settle()
	f.on("switch")
	f.send(tea.WindowSizeMsg{Width: 100, Height: 20})
	f.settle()
	if f.model.pop != nil {
		t.Error("the switcher stays in the wide view")
	}
}

func TestNarrowScreens(t *testing.T) {
	for _, width := range []int{40, 52, 64, 65} {
		name := "narrow_" + strconv.Itoa(width) + "_"
		f := startNarrow(t, width, 16, panes)
		ids := f.paneIDs()
		f.server.Describe(api.Pane{ID: ids[0], Status: api.StatusRunning, Title: "vim main.go", Agent: "claude",
			AgentStatus: api.AgentBlocked, Program: "claude"})
		f.server.SetAgents(f.model.space().Tabs[0].ID, api.AgentBlocked)
		files := &testArea{title: "Files"}
		f.offer(files)
		f.settle()
		f.show(ids[0], cursorAt(3, 1), "left", "pane")
		f.snapshot(name + "terminal")
		if width > config.DefaultNarrowWidth {
			continue
		}
		f.on("switch")
		f.snapshot(name + "switcher")
		f.on("agentstab")
		f.snapshot(name + "agents")
		f.on("spacestab")
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 5, Y: 8})
		f.press("esc")
		f.send(keys("ctrl+b", "a")...)
		f.send(loadedMsg{"Files loaded"})
		f.snapshot(name + "area")
		f.on("back")
		f.send(keys("ctrl+b", "?")...)
		f.snapshot(name + "dialog")
		f.press("esc")
		f.send(keys("ctrl+b", "D")...)
		f.snapshot(name + "close")
		f.press("esc")
		f.send(keys("ctrl+b", "[")...)
		f.snapshot(name + "copy")
		f.send(keys("esc", "ctrl+b", "r")...)
		f.snapshot(name + "resize")
	}
}
