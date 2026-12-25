package ui

import (
	"image/color"
	"slices"
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// frame is the screen as the terminal shows it.
func (f *fixture) frame() uv.ScreenBuffer {
	screen := uv.NewScreenBuffer(f.model.width, f.model.height)
	screen.Method = f.model.method
	uv.NewStyledString(f.model.View().Content).Draw(screen, screen.Bounds())
	return screen
}

func (f *fixture) pointAt(x, y int) { f.send(tea.MouseMotionMsg{X: x, Y: y}) }

// lit are the cells whose style differs from that in base.
func (f *fixture) lit(base uv.ScreenBuffer) (out []point) {
	now := f.frame()
	for y := range f.model.height {
		for x := range f.model.width {
			if a, b := base.CellAt(x, y), now.CellAt(x, y); a.Style != b.Style && b.Width > 0 {
				out = append(out, point{x, y})
			}
		}
	}
	return out
}

// owned are the cells of r in which the surface lies on top.
func (f *fixture) owned(surface string, r Rect) (out []point) {
	screen := f.frame()
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			if s, ok := f.model.router.at(x, y); ok && s.ID == surface && screen.CellAt(x, y).Width > 0 {
				out = append(out, point{x, y})
			}
		}
	}
	return out
}

// everySurface points at every surface of the screen: what a click acts on changes as a whole, the rest never.
func (f *fixture) everySurface(where string) (clickable int) {
	f.t.Helper()
	f.pointAt(-1, -1)
	base := f.frame()
	surfaces := slices.Clone(f.model.router.surfaces)
	for _, s := range surfaces {
		cells := f.owned(s.ID, s.Rect)
		if len(cells) == 0 {
			continue
		}
		at := cells[len(cells)/2]
		target := f.model.targets[s.ID]
		f.pointAt(at.x, at.y)
		var want []point
		if target.kind != onAreaBody && target.kind != onPrompt && f.model.clickable(s.ID, target) {
			want = cells
			clickable++
			if s.Rect.Width == f.model.width && s.Rect.Height == f.model.height {
				f.t.Errorf("%s: %s would light the whole screen", where, s.ID)
			}
		}
		if got := f.lit(base); !slices.Equal(got, want) {
			f.t.Errorf("%s: %s lights %v, want %v", where, s.ID, got, want)
		}
		f.pointAt(-1, -1)
		f.send(tea.KeyPressMsg{Code: tea.KeyLeftShift}) // nothing follows the pointer but the pointer
	}
	return clickable
}

var hoverThemes = []struct {
	name, theme string
	profile     tui.ColorProfile
	ground      color.Color
}{
	{"dark", "auto", tui.ProfileTrueColor, color.Black},
	{"light", "auto", tui.ProfileTrueColor, color.White},
	{"256 colors", "auto", tui.ProfileANSI256, color.Black},
	{"16 colors", "terminal", tui.ProfileANSI16, color.Black},
	{"no color", "auto", tui.ProfileMono, color.Black},
}

func hoverScreen(t *testing.T, theme string, profile tui.ColorProfile, ground color.Color) *fixture {
	t.Helper()
	f := startSide(t, wide, 16, &Sidebar{Theme: func() string { return theme }}, grouped)
	t.Cleanup(func() { look.Use(look.Resolve("terminal", tui.ProfileANSI16, appearance.State{})) })
	f.model.areas.list = []Area{&testArea{title: "Files", available: true}}
	f.model.colors.profile = profile
	f.send(tea.BackgroundColorMsg{Color: ground}, wakeMsg{})
	return f
}

func TestHoverFrame(t *testing.T) {
	for _, c := range hoverThemes {
		t.Run(c.name, func(t *testing.T) {
			f := hoverScreen(t, c.theme, c.profile, c.ground)
			if n := f.everySurface("frame"); n < 8 {
				t.Errorf("only %d targets of the frame", n)
			}
			f.send(keys("ctrl+b", "shift+d")...)
			if f.model.pop == nil {
				t.Fatal("no dialog")
			}
			if n := f.everySurface("dialog"); n != 3 {
				t.Errorf("%d targets of the dialog, want two buttons and the close sign", n)
			}
		})
	}
}

func TestHoverSettingsList(t *testing.T) {
	f, _ := startSettings(t, wide, 24, settingsFile)
	f.press("ctrl+b", "s")
	f.on("setting:0")
	if !f.list().open() {
		t.Fatal("no list")
	}
	f.everySurface("list of the settings")
}

// Fills get lighter in a dark theme and darker in a light one, also those of the active tab and the selected entry.
func TestHoverDirection(t *testing.T) {
	sum := func(c color.Color) int {
		r, g, b, _ := c.RGBA()
		return int(r + g + b)
	}
	for _, c := range hoverThemes[:3] {
		f := hoverScreen(t, c.theme, c.profile, c.ground)
		f.pointAt(-1, -1)
		base := f.frame()
		for _, id := range []string{"tab:" + string(f.tabIDs()[0]), "spacestab", "agentstab", "sidetoggle"} {
			x, y := f.find(id)
			f.pointAt(x, y)
			before, after := base.CellAt(x, y).Style.Bg, f.frame().CellAt(x, y).Style.Bg
			if before == nil || after == nil || (c.name != "light") != (sum(after) > sum(before)) || sum(after) == sum(before) {
				t.Errorf("%s %s: %v became %v", c.name, id, before, after)
			}
		}
	}
}

func TestHoverDrawsOnlyOnAnotherTarget(t *testing.T) {
	f := hoverScreen(t, "auto", tui.ProfileTrueColor, color.Black)
	x, y := f.find("sidetoggle")
	f.pointAt(-1, -1)
	base := f.frame()

	f.pointAt(x, y)
	if !f.model.dirty {
		t.Fatal("reaching a target drew nothing")
	}
	shown := f.model.View().Content
	f.pointAt(x+1, y)
	f.send(tea.MouseMotionMsg{X: x + 2, Y: y})
	if f.model.dirty || f.model.View().Content != shown {
		t.Error("moving within a target drew the screen again")
	}

	other, row := f.find("spacestab")
	f.pointAt(other, row)
	if got, want := f.lit(base), f.owned("spacestab", f.model.hot.at); !slices.Equal(got, want) {
		t.Errorf("after another target %v, want %v", got, want)
	}

	f.pointAt(f.model.width-2, 5) // into the pane
	if got := f.lit(base); len(got) > 0 {
		t.Errorf("leaving left %v lit", got)
	}
	f.pointAt(f.model.width-3, 6)
	if f.model.dirty {
		t.Error("moving over a pane drew the screen")
	}

	f.pointAt(x, y)
	f.send(tea.BlurMsg{})
	if got := f.lit(base); len(got) > 0 && f.model.hot != (hot{}) {
		t.Errorf("without the focus %v stays lit", got)
	}
}

// A window that opens or closes under the resting pointer leaves nothing stale.
func TestHoverFollowsWhatLiesUnderThePointer(t *testing.T) {
	f := hoverScreen(t, "auto", tui.ProfileTrueColor, color.Black)
	x, y := f.find("sidetoggle")
	f.pointAt(x, y)
	f.send(keys("ctrl+b", "shift+d")...)
	f.model.View()
	if f.model.hot != (hot{}) {
		t.Errorf("under a window %v is lit", f.model.hot)
	}
	f.send(keys("esc")...)
	f.model.View()
	if f.model.hot.surface != "sidetoggle" {
		t.Errorf("after the window closed %q is lit", f.model.hot.surface)
	}
}

type hoverArea struct{ testArea }

func (*hoverArea) HoverAt(x, y int) (Rect, bool) {
	r := Rect{X: 2, Y: 1, Width: 4, Height: 1}
	return r, r.contains(x, y)
}

func TestHoverInAnArea(t *testing.T) {
	f := hoverScreen(t, "auto", tui.ProfileTrueColor, color.Black)
	f.model.areas.list = []Area{&hoverArea{testArea{title: "Files", available: true}}}
	f.send(wakeMsg{})
	f.on("area:1")
	f.pointAt(-1, -1)
	base, area := f.frame(), f.model.layout().area

	f.pointAt(area.X+3, area.Y+1)
	var want []point
	for i := range 4 {
		want = append(want, point{area.X + 2 + i, area.Y + 1})
	}
	if got := f.lit(base); !slices.Equal(got, want) {
		t.Errorf("lit %v, want %v", got, want)
	}
	shown := f.model.View().Content
	f.pointAt(area.X+4, area.Y+1)
	if f.model.dirty || f.model.View().Content != shown {
		t.Error("moving within a target of an area drew the screen again")
	}
	f.pointAt(area.X+10, area.Y+1)
	if got := f.lit(base); len(got) > 0 {
		t.Errorf("leaving left %v lit", got)
	}
}

func TestHoverTarget(t *testing.T) {
	targets := []tui.Target{
		{Rect: tui.Rect{Width: 10, Height: 5}},
		{Rect: tui.Rect{Y: 1, Width: 10, Height: 1}, Item: "row"},
		{Rect: tui.Rect{X: 2, Y: 1, Width: 3, Height: 1}, Item: "box"},
	}
	bars := []Bar{{X: 9, Y: 0, Scrollbar: look.Scrollbar{Total: 9, Height: 3}}}
	for i, c := range []struct {
		x, y, width int
		ok          bool
	}{{0, 0, 0, false}, {0, 1, 10, true}, {3, 1, 3, true}, {9, 1, 1, true}} {
		r, ok := HoverTarget(targets, bars, c.x, c.y)
		if ok != c.ok || r.Width != c.width {
			t.Errorf("%s: %v %v", strconv.Itoa(i), r, ok)
		}
	}
}
