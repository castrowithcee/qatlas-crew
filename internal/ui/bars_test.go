package ui

import (
	"fmt"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

// textOf is what the screen shows in the surface.
func (f *fixture) textOf(id string) string {
	screen, id := f.frame(), f.ownSurface(id)
	for _, s := range f.model.router.surfaces {
		if s.ID != id {
			continue
		}
		var out strings.Builder
		for x := s.Rect.X; x < s.Rect.X+s.Rect.Width; x++ {
			out.WriteString(screen.CellAt(x, s.Rect.Y).Content)
		}
		return out.String()
	}
	f.t.Fatalf("no surface %s in\n%s", id, f.screen())
	return ""
}

// The buttons of the tab row, the sidebar and the status line carry their names alone, never a key, and show as
// buttons in a dark and a light theme and without colors.
func TestBarButtonsInEveryTheme(t *testing.T) {
	want := map[string]string{
		"area:1": " ▱ Files ", "splitpane": " ◫ Split ", "full": " ⤢ ", "actions": " ↯ Actions ",
		"newspace": " + New space ", "menu": " ≡ Menu ↑ ", "status:update": " Update 1.0.0 → 1.1.0 ",
	}
	for _, c := range hoverThemes {
		t.Run(c.name, func(t *testing.T) {
			f := hoverScreen(t, c.theme, c.profile, c.ground)
			f.model.side.Updates = &Updates{Running: "v1.0.0", newer: "v1.1.0"}
			f.stand(statusStands["dirty"])
			screen := f.frame()
			for id, text := range want {
				if got := f.textOf(id); got != text {
					t.Errorf("%s reads %q, want %q", id, got, text)
				}
				x, y := f.find(id)
				if s := screen.CellAt(x, y).Style; id != "status:update" && s.Bg == nil && s.Attrs&uv.AttrReverse == 0 {
					t.Errorf("%s has no fill", id)
				}
			}
			if got := f.textOf("status:repo"); !strings.HasPrefix(got, "⎇ main") || !strings.HasSuffix(got, "shop-api") {
				t.Errorf("the stand is a target of %q", got)
			}
			f.everySurface("bars") // each lights as a whole, the blanks between them never
		})
	}
}

func TestBarsInLittleWidth(t *testing.T) {
	for _, width := range []int{65, 80, 100, 130} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			f := start(t, width, 6, threeTabs)
			f.model.side.Updates = &Updates{Running: "1.0.0"}
			f.model.areas.list = []Area{
				&testArea{title: "Overview", available: true}, &testArea{title: "Files", available: true},
				&testArea{title: "Git", available: true},
			}
			f.send(wakeMsg{})
			if got := f.textOf("actions"); got != " ↯ Actions " {
				t.Errorf("got %q", got)
			}
			if !strings.Contains(f.statusRow(), " 1.0.0") {
				t.Errorf("no version in %q", f.statusRow())
			}
			f.snapshot(fmt.Sprintf("bars_%d", width))
		})
	}
}

func TestStatusLineVersionAndUpdate(t *testing.T) {
	f, _, _ := startStatus(t, 100)
	u := &Updates{Running: "1.0.0", Look: func() (string, bool, error) { return "1.1.0", true, nil },
		Installable: func() error { return nil }}
	f.model.side.Updates = u
	f.stand(statusStands["dirty"])
	f.mustHave(false, "status:"+statusUpdate) // the version is no button
	u.newer = "1.1.0"
	f.model.relayout()
	f.settle()
	f.on("status:" + statusUpdate)
	f.shows(true, "Update now")
}

// The sidebar gives the toolbar a second line rather than cut a name.
func TestSidebarToolbarWraps(t *testing.T) {
	f := start(t, 100, 12, onePane)
	f.model.side.Width = sideLeast
	f.model.relayout()
	f.settle()
	for id, want := range map[string]string{"newspace": " + New space ", "menu": " ≡ Menu "} {
		if got := f.textOf(id); got != want {
			t.Errorf("%s reads %q, want %q", id, got, want)
		}
	}
}
