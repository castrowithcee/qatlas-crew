package ui

import (
	"cmp"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

// The same screen with a selection in the sidebar, tabs, an area and a dialog
// whose keyboard is on the second button.
func TestThemeScreens(t *testing.T) {
	for _, c := range []struct {
		snapshot, theme string
		profile         tui.ColorProfile
		ground          color.Color
	}{
		{"theme_dark", "auto", tui.ProfileTrueColor, color.Black},
		{"theme_light", "auto", tui.ProfileTrueColor, color.White},
		{"theme_qatlas_dark", "qatlas dark", tui.ProfileTrueColor, color.Black},
		{"theme_qatlas_pastel", "qatlas pastel", tui.ProfileTrueColor, color.Black},
		{"theme_qatlas_light", "qatlas light", tui.ProfileTrueColor, color.White},
		{"theme_16", "terminal", tui.ProfileANSI16, color.Black},
		{"theme_no_color", "auto", tui.ProfileMono, color.Black},
	} {
		f := startSide(t, wide, 16, &Sidebar{Theme: func() string { return c.theme }}, grouped)
		t.Cleanup(func() { look.Use(look.Resolve("terminal", tui.ProfileANSI16, appearance.State{})) })
		f.offer(&testArea{title: "Files"}, &testArea{title: "Git"})
		f.model.colors.profile = c.profile
		f.send(tea.BackgroundColorMsg{Color: c.ground}, wakeMsg{})
		f.on("area:files")
		f.settle()
		f.send(keys("ctrl+b", "shift+d", "tab")...)
		f.snapshot(c.snapshot)
	}
}

// Colors come from the theme: beside package look only the colors of programs
// are turned into colors, in canvas.go.
func TestNoFixedColorBesideTheTheme(t *testing.T) {
	fixed := regexp.MustCompile(`ansi\.(Bright)?(Black|Red|Green|Yellow|Blue|Magenta|Cyan|White)\b|` +
		`ansi\.(BasicColor|IndexedColor)\(|lipgloss\.Color\(|color\.N?RGBA(64)?\{`)
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil || d.IsDir() && path == "look":
			return cmp.Or(err, filepath.SkipDir)
		case d.IsDir() || path == "canvas.go" || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go"):
			return nil
		}
		source, err := os.ReadFile(path)
		if found := fixed.Find(source); found != nil {
			t.Errorf("%s sets the color %s", path, found)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
