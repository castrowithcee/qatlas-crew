package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

var menuBarIDs = []string{"menu", "newspace", "files", "actions", "full"}

// A program gets its size once, at its start, and that is all the room the frame leaves.
func TestPanesStartInTheirSize(t *testing.T) {
	noMouse := config.DefaultMouse()
	noMouse.Capture = false
	top := *dockOf("files")
	top.Side = DockTop
	for name, side := range map[string]*Sidebar{
		"plain": {}, "collapsed": {Hidden: true}, "no status line": {StatusLine: func() bool { return false }},
		"no mouse": {Mouse: func() config.Mouse { return noMouse }}, "dock": {Dock: *dockOf("files")}, "dock at the top": {Dock: top},
	} {
		f := startSide(t, 160, 30, side, onePane)
		f.offer(&testArea{title: "Files"})
		for _, width := range []int{40, 65, 160} {
			for height := 1; height <= 30; height++ {
				f.send(tea.WindowSizeMsg{Width: width, Height: height})
				if room := PaneRoom(width, height, side); f.model.room != room {
					t.Errorf("%s in %dx%d: %+v at the start, then %+v", name, width, height, room, f.model.room)
				}
			}
		}
	}
}

func TestMenuBarButtons(t *testing.T) {
	gone := config.DefaultSidebar()
	gone.WhenHidden = config.SidebarGone
	for name, side := range map[string]*Sidebar{
		"shown": {}, "collapsed": {Hidden: true}, "gone": {Hidden: true, Settings: func() config.SidebarSettings { return gone }},
	} {
		t.Run(name, func(t *testing.T) {
			f := startSide(t, 120, 16, side, onePane)
			f.want() // the size of the start stays
			x := -1
			for _, id := range menuBarIDs[:2] {
				if at := f.docked(id); at.Y != 0 || at.X <= x {
					t.Errorf("%s is at %+v", id, at)
				} else {
					x = at.X
				}
			}
			if at := f.docked("full"); at.Y != 0 || at.X+at.Width != 120 || f.docked("actions").X >= at.X {
				t.Errorf("the right end is at %+v", at)
			}
			f.on("menu")
			if len(f.entries()) == 0 {
				t.Error("no menu")
			}
			f.press("esc")
			f.on("newspace")
			if f.model.picker == nil {
				t.Error("no folder to pick")
			}
			f.press("esc")
			f.on("actions")
			if list, ok := f.model.pop.(*searchList); !ok || list.title != actionsTitle {
				t.Error("no actions")
			}
			f.press("esc")
			f.server.Requests()
			f.on("full")
			f.want(resize(120, 15))
			f.mustHave(false, menuBarIDs...)
			f.on(statusUnfull)
			f.mustHave(true, menuBarIDs...)
			ids := map[string]bool{}
			for _, s := range f.model.router.surfaces {
				if ids[s.ID] {
					t.Errorf("two surfaces are %s", s.ID)
				}
				ids[s.ID] = true
			}
			f.shows(false, " Menu ", "≡ ≡")
		})
	}
}

func TestMenuBarInLowWindows(t *testing.T) {
	f := start(t, 80, 12, onePane)
	for height, want := range map[int]struct {
		menu, status bool
		rows         int
	}{12: {true, true, 9}, 4: {true, true, 1}, 3: {true, false, 1}, 2: {false, false, 1}, 1: {false, false, 1}} {
		f.send(tea.WindowSizeMsg{Width: 80, Height: height})
		f.settle()
		f.mustHave(want.menu, menuBarIDs...)
		if got := f.model.layout().status.Height > 0; got != want.status || f.model.room.Rows != want.rows {
			t.Errorf("%d rows: a status line %t, %d rows for the terminal", height, got, f.model.room.Rows)
		}
	}
}

// In little width no button is lost, only names are.
func TestMenuBarInLittleWidth(t *testing.T) {
	f := start(t, 60, 12, onePane)
	for width, want := range map[int]string{
		60: " ≡ Qatlas Crew ▾   + New space   ▱ Files  … ↯ Actions   ⤢ ",
		50: " ≡ Qatlas Crew ▾   + New space   ▱ Files  … ↯   ⤢ ",
		45: " ≡ Qatlas Crew ▾   +   ▱  … ↯ Actions   ⤢ ",
		34: " ≡ Qatlas Crew ▾   +   ▱  … ↯   ⤢ ",
		20: " ≡   +   ▱  … ↯   ⤢ ",
	} {
		f.send(tea.WindowSizeMsg{Width: width, Height: 12})
		f.settle()
		f.mustHave(true, menuBarIDs...)
		row, _, _ := strings.Cut(f.text(), "\n")
		start, end, _ := strings.Cut(want, "…")
		if !strings.HasPrefix(row, start) || !strings.HasSuffix(row, end) {
			t.Errorf("%d columns: %q", width, row)
		}
	}
	f.send(tea.WindowSizeMsg{Width: 20, Height: 12})
	f.rest("newspace")
	f.wantTip("│ New space      │", true)
	f.wantTip("│ ctrl+b shift+n │", true)
	f.move(f.find("full"))
	f.wantTip("│ Full screen │", true)
	f.wantTip("│ ctrl+b f    │", true)
	for width := range 20 {
		f.send(tea.WindowSizeMsg{Width: width, Height: 12})
		for _, s := range f.model.router.surfaces {
			if s.Rect.X+s.Rect.Width > width && slices.Contains(menuBarIDs, s.ID) {
				t.Errorf("%d columns: %s is at %+v", width, s.ID, s.Rect)
			}
		}
	}
}

func TestMenuBarWithoutMouse(t *testing.T) {
	f := start(t, wide, 12, onePane)
	f.server.Requests()
	withMouse(f, func(m *config.Mouse) { m.Capture = false })
	f.want() // the row stays, and so do the sizes
	f.mustHave(false, menuBarIDs...)
	if row, _, _ := strings.Cut(f.text(), "\n"); strings.TrimSpace(row) != appName {
		t.Errorf("the row reads %q", row)
	}
	f.press("ctrl+space")
	f.send(tea.PasteMsg{Content: "looks, keys"})
	f.shows(true, "Settings  ")
}

func TestNoMenuBarInTheNarrowView(t *testing.T) {
	f := startNarrow(t, 50, 12, onePane)
	f.mustHave(false, menuBarIDs...)
	if at := f.model.layout().panes; at.Y != 0 || at.Height != 10 {
		t.Errorf("the terminal is at %+v", at)
	}
}

// Without its machine only what needs none reacts.
func TestMenuBarWhileTheMachineIsAway(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.refuse[""] = errors.New("it does not run")
		f.servers[""].Close()
		f.pass(time.Minute)
		if !f.model.away() {
			t.Fatal("the machine still answers")
		}
		f.mustHave(true, "menu", "actions", "full")
		f.mustHave(false, "newspace")
		f.on("menu")
		if len(f.entries()) == 0 {
			t.Error("no menu")
		}
		f.send(keys("esc")...)
		f.on("actions")
		if _, ok := f.model.pop.(*searchList); !ok {
			t.Error("no actions")
		}
	})
}

// The buttons without a fill light up like the others, in every theme.
func TestMenuBarHover(t *testing.T) {
	for _, c := range hoverThemes {
		t.Run(c.name, func(t *testing.T) {
			f := hoverScreen(t, c.theme, c.profile, c.ground)
			for _, id := range menuBarIDs {
				x, y := f.find(id)
				f.pointAt(-1, -1)
				before := f.frame().CellAt(x, y).Style.String()
				f.pointAt(x, y)
				if after := f.frame().CellAt(x, y).Style.String(); after == before {
					t.Errorf("%s stays %q", id, before)
				}
			}
		})
	}
}
