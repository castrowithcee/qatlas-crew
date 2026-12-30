package ui

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const passOff, passOn = " ◖ ", " ◖ " + passText + " "

func (f *fixture) wantMouse(want string) {
	f.t.Helper()
	f.settle()
	if got := f.textOf("status:mouse"); got != want {
		f.t.Errorf("mouse %q, want %q\n%s", got, want, f.statusRow())
	}
}

func (f *fixture) passRight(pane state.ID, to string) {
	f.client.Send(api.MethodPaneInputSet, api.PaneInputSet{Pane: pane, RightClick: to})
	f.settle()
}

func TestStatusLineSaysWhereRightClicksGo(t *testing.T) {
	f := start(t, wide, 12, twoTabs)
	tabs := f.tabIDs()
	f.wantMouse(passOff)
	first := f.client.Focused()
	f.on("status:mouse")
	f.want(fmt.Sprintf(`pane.input.set {"pane":%q,"right_click":"pane"}`, first))
	f.wantMouse(passOn)

	for _, tab := range tabs { // the other terminal has a stand of its own
		if _, now := f.client.Tab(); now.ID != tab {
			f.on("tab:" + string(tab))
			break
		}
	}
	f.wantMouse(passOff)
	f.passRight(f.client.Focused(), api.RightClickPane) // by a script or another window
	f.wantMouse(passOn)
	f.on("status:mouse")
	f.wantMouse(passOff)
	if !f.client.Pane(first).PassRight {
		t.Error("the click switched the other terminal too")
	}
}

func TestStatusLineHasNoMouseWithoutATerminal(t *testing.T) {
	f, _, _ := withAreas(t, wide, 12)
	f.mustHave(true, "status:mouse")
	f.on("area:git")
	f.settle()
	f.mustHave(true, "status:mouse")
	f.model.do("full_width")
	f.settle()
	f.mustHave(false, "status:mouse")

	f, _, _ = withAreas(t, 60, 12) // no room for both
	f.mustHave(true, "status:mouse")
	f.on("area:git")
	f.settle()
	f.mustHave(false, "status:mouse")
}

func TestMouseOfTheStatusLineOnAPhone(t *testing.T) {
	f := startSide(t, 40, 8, &Sidebar{}, onePane)
	f.model.do("fullscreen")
	f.settle()
	f.on("status:mouse")
	f.settle()
	if !f.model.full || !f.client.Pane(f.client.Focused()).PassRight {
		t.Errorf("full screen %v, right-clicks to the program %v", f.model.full, f.client.Pane(f.client.Focused()).PassRight)
	}
	f.tap(39, 7)
	f.settle()
	if f.model.full {
		t.Errorf("the rest of the line does not lead back\n%s", f.screen())
	}
}

func TestMouseOfTheStatusLineInFullScreenAndLittleRoom(t *testing.T) {
	f, _, _ := startStatus(t, 160)
	f.stand(statusStands["dirty"])
	f.passRight(f.client.Focused(), api.RightClickPane)
	f.model.do("fullscreen")
	f.settle()
	f.wantMouse(passOn)
	_, after, _ := strings.Cut(f.statusRow(), "Exit full screen")
	if icon, rest, ok := strings.Cut(after, passText); !ok || ansi.StringWidth(icon) != 4 || !strings.HasPrefix(rest, "  ⎇ main") {
		t.Errorf("full screen %q", after)
	}
	for width, want := range map[int]string{160: passOn, 70: passOff} {
		f, _, _ := startStatus(t, width)
		f.stand(statusStands["dirty"])
		f.passRight(f.client.Focused(), api.RightClickPane)
		f.wantMouse(want)
		if row := f.statusRow(); !strings.Contains(row, "to pull") {
			t.Errorf("%d: %q", width, row)
		}
	}
}

func TestMouseOfTheStatusLineShowsWithAndWithoutColors(t *testing.T) {
	for _, c := range []struct {
		profile tui.ColorProfile
		width   int
	}{{tui.ProfileTrueColor, 160}, {tui.ProfileMono, 160}, {tui.ProfileMono, 70}} {
		f, _, _ := startStatus(t, c.width)
		t.Cleanup(func() { look.Use(look.Resolve("terminal", tui.ProfileANSI16, f.model.colors.terminal)) })
		f.stand(statusStands["dirty"])
		f.model.colors.profile = c.profile
		f.model.restyle()
		f.settle()
		icon := func() uv.Style {
			x, y := f.find("status:mouse")
			return f.frame().CellAt(x+1, y).Style
		}
		off := icon()
		f.passRight(f.client.Focused(), api.RightClickPane)
		on := icon()
		if on == off {
			t.Errorf("%+v: the icon stays %+v", c, on)
		}
		if violet := look.Current().Element(tui.ElementViolet).Fg; c.profile == tui.ProfileTrueColor && !sameColor(on.Fg, violet) {
			t.Errorf("the icon is %v, want %v", on.Fg, violet)
		}
	}
}

func sameColor(a, b color.Color) bool {
	return a != nil && b != nil && color.RGBAModel.Convert(a) == color.RGBAModel.Convert(b)
}

func TestMouseOfTheStatusLineNamesAKeyThatOpensTheMenu(t *testing.T) {
	for bound, want := range map[string]string{"": "ctrl", "alt": "ctrl", "ctrl+alt": "ctrl", "ctrl": "alt"} {
		f := start(t, 160, 12, onePane)
		withMouse(f, func(m *config.Mouse) { m.RightClickModifier = bound })
		for _, to := range []string{api.RightClickMenu, api.RightClickPane} {
			f.passRight(f.client.Focused(), to)
			tip := f.model.mouseTip()
			if !strings.Contains(tip, "With "+want+" held") || !strings.Contains(tip, "in this terminal only") {
				t.Errorf("%q, right-clicks to %s: %q", bound, to, tip)
			}
		}
	}
}
