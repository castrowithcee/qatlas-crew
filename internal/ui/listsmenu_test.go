package ui

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// Two clicks change how the lists show, in either direction, and the file keeps it for the next start.
func TestListsMenuChangesTheView(t *testing.T) {
	for name, open := range map[string]func(*fixture, string){"right click": (*fixture).rightClick, "long press": (*fixture).longPress} {
		t.Run(name, func(t *testing.T) {
			f, path := startSettings(t, wide, 24, settingsFile)
			stacked := func(want bool) {
				t.Helper()
				f.mustHave(want, "spaceshead", "agentshead", "split")
				f.mustHave(!want, "spacestab", "agentstab")
				settings, _, err := config.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				if got := settings.Config().Sidebar.Content == config.SidebarStacked; got != want {
					t.Errorf("the next start has both lists: %t", got)
				}
			}
			stacked(false)
			for _, ids := range [][2]string{{"spacestab", "spaceshead"}, {"agentstab", "agentshead"}} {
				open(f, ids[0])
				f.wantEntries("Show both lists", "New space", "Sidebar settings")
				f.choose("Show both lists")
				f.settle()
				stacked(true)
				open(f, ids[1])
				f.wantEntries("Show as tabs", "New space", "Sidebar settings")
				f.choose("Show as tabs")
				f.settle()
				stacked(false)
			}
			if f.model.side.Agents {
				t.Error("opening the menu chose a tab")
			}
		})
	}
}

func TestListsMenuLeadsOn(t *testing.T) {
	f, _ := startSettings(t, wide, 24, settingsFile)
	f.rightClick("agentstab")
	f.choose("Sidebar settings")
	f.settle()
	if got := settingsSections[f.page().section].name; got != sectionSidebar {
		t.Errorf("the settings are at %q", got)
	}
	f.model.closePopup()
	f.rightClick("spacestab")
	f.choose("New space")
	f.settle()
	f.mustHave(true, "picker")
}

func TestListsMenuKeepsAFileItCannotChange(t *testing.T) {
	const broken = "theme: [\n"
	f, path := startSettings(t, wide, 24, broken)
	f.rightClick("spacestab")
	f.choose("Show both lists")
	f.settle()
	f.wantFile(path, broken)
	f.mustHave(true, "spacestab")
}

// The tabs of the switcher have no menu, and a slow tap on them stays a tap.
func TestSwitcherTabsHaveNoListsMenu(t *testing.T) {
	f := startSide(t, 40, 24, &Sidebar{}, crowded)
	f.on("switch")
	f.rightClick("agentstab")
	x, y := f.find("agentstab")
	if s, _ := f.model.router.at(x, y); f.model.waitsLong(s, Event{X: x, Y: y}) {
		t.Error("a tab of the switcher waits for a long press")
	}
	f.on("agentstab")
	f.settle()
	if _, ok := f.model.pop.(*switcher); !ok || !f.model.side.Agents {
		t.Errorf("open %T, agents %t", f.model.pop, f.model.side.Agents)
	}
}
