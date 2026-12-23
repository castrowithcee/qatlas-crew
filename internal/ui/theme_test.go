package ui

import (
	"image/color"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

func TestThemeFollowsSettingAndTerminal(t *testing.T) {
	name := "auto"
	f := startSide(t, wide, 24, &Sidebar{Narrow: func() int { return 0 }, Theme: func() string { return name }}, nil)
	t.Cleanup(func() { look.Use(look.Resolve("terminal", tui.ProfileANSI16, f.model.colors.terminal)) })
	f.model.colors.profile = tui.ProfileTrueColor
	f.send(tea.BackgroundColorMsg{Color: color.Black})
	dark := f.model.View().Content
	f.send(tea.BackgroundColorMsg{Color: color.White})
	light := f.model.View().Content
	name = "dracula"
	f.model.restyle()
	if set := f.model.View().Content; dark == light || light == set {
		t.Error("the screen kept its colors")
	}
}

func TestClearedCellsKeepTheGround(t *testing.T) {
	ground := look.Resolve("dracula", tui.ProfileTrueColor, appearance.State{}).Ground
	c := newCanvas(4, 2, ansi.WcWidth)
	c.paint(ground)
	c.ClearArea(uv.Rect(0, 0, 4, 2))
	if got := c.CellAt(1, 1).Style.Bg; got != ground.Bg {
		t.Errorf("a cleared cell has the background %v, want %v", got, ground.Bg)
	}
}
