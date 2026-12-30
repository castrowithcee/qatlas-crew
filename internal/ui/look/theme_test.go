package look

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
)

var terminals = []appearance.State{
	{Scheme: appearance.Dark, Foreground: color.RGBA{0xcc, 0xcc, 0xcc, 0xff}, Background: color.RGBA{0, 0, 0, 0xff}},
	{Scheme: appearance.Light, Foreground: color.RGBA{0x22, 0x22, 0x22, 0xff}, Background: color.RGBA{0xff, 0xff, 0xff, 0xff}},
}

func TestSettingOffersEveryTheme(t *testing.T) {
	got := slices.Sorted(slices.Values(append(set().Names(), config.ThemeAuto)))
	if want := slices.Sorted(slices.Values(config.Themes())); !slices.Equal(got, want) {
		t.Errorf("themes %q\nsetting %q", got, want)
	}
}

// readableStyle checks the pair a style draws, with the terminal's own color
// where it names none. A style in reverse video swaps two colors that read.
func readableStyle(t *testing.T, what string, s uv.Style, term appearance.State) {
	t.Helper()
	if s.Attrs&uv.AttrReverse != 0 {
		return
	}
	fg, bg := s.Fg, s.Bg
	if fg == nil {
		fg = term.Foreground
	}
	if bg == nil {
		t.Errorf("%s: neither filled nor reversed", what)
		return
	}
	if got := contrast(fg, bg); got < minContrast {
		t.Errorf("%s: contrast %.2f", what, got)
	}
}

func TestEveryThemeReadsOnButtonsAndSelection(t *testing.T) {
	for _, name := range config.Themes() {
		for _, profile := range []tui.ColorProfile{tui.ProfileTrueColor, tui.ProfileANSI256} {
			for _, term := range terminals {
				th := Resolve(name, profile, term)
				readableStyle(t, name+" button", th.Button, term)
				readableStyle(t, name+" accent button", th.ButtonAccent, term)
				readableStyle(t, name+" selection", th.Selected, term)
			}
		}
	}
}

// Neither the kit nor the other tests check colored and dimmed text of a theme that strictly.
func TestOwnThemesRead(t *testing.T) {
	for _, name := range []string{autoDark, "qatlas pastel", autoLight} {
		for _, profile := range []tui.ColorProfile{tui.ProfileTrueColor, tui.ProfileANSI256} {
			least := minContrast
			if profile == tui.ProfileANSI256 {
				least = 3.7 // the nearest of these colors
			}
			p := Resolve(name, profile, terminals[0]).Kit.Palette()
			texts := map[string]tui.Color{
				"text": p.Text, "quiet": p.TextDim, "accent": p.Accent, "ok": p.OK, "warn": p.Warn, "fail": p.Fail, "brand": p.Brand[3],
			}
			for text, fg := range texts {
				if got := contrast(colorOf(fg), colorOf(p.Base)); got < least {
					t.Errorf("%s, profile %v: %s %s on %s: contrast %.2f", name, profile, text, fg, p.Base, got)
				}
			}
			for on, bg := range map[string]tui.Color{"panel": p.Panel, "button": p.Surface} {
				if got := contrast(colorOf(p.TextDim), colorOf(bg)); got < least {
					t.Errorf("%s, profile %v: quiet %s on %s %s: contrast %.2f", name, profile, p.TextDim, on, bg, got)
				}
			}
		}
	}
}

func TestWithoutColorsButtonsAndSelectionShow(t *testing.T) {
	for _, profile := range []tui.ColorProfile{tui.ProfileANSI16, tui.ProfileMono} {
		for _, name := range config.Themes() {
			th := Resolve(name, profile, terminals[0])
			for _, s := range []uv.Style{th.Button, th.ButtonAccent, th.Selected} {
				if s.Attrs&uv.AttrReverse == 0 {
					t.Errorf("%s in profile %d: %v does not show", name, profile, s)
				}
			}
			if th.Button == th.ButtonAccent || th.Button == th.Selected {
				t.Errorf("%s in profile %d: a button does not stand apart", name, profile)
			}
			// The themes of the kit have sixteen colors of their own, which need their ground.
			own := profile == tui.ProfileANSI16 && (name == config.ThemeAuto || strings.HasPrefix(name, "qatlas "))
			if (th.Ground != uv.Style{}) != own {
				t.Errorf("%s in profile %d: ground %v", name, profile, th.Ground)
			}
		}
	}
}

func TestAutoFollowsTheTerminal(t *testing.T) {
	ground := func(name string, s appearance.Scheme) uv.Style {
		return Resolve(name, tui.ProfileTrueColor, appearance.State{Scheme: s}).Ground
	}
	auto := config.ThemeAuto
	if ground(auto, appearance.Unknown) != ground(autoDark, 0) || ground(auto, appearance.Dark) != ground(autoDark, 0) ||
		ground(auto, appearance.Light) != ground(autoLight, 0) || ground(autoDark, 0) == ground(autoLight, 0) {
		t.Error("auto does not follow the terminal")
	}
}

func TestFillKeepsTheColorsOfALine(t *testing.T) {
	Use(Resolve("dracula", tui.ProfileTrueColor, terminals[0]))
	t.Cleanup(func() { current.Store(nil) })
	th := Current()
	line := Colored(th.Blocked, "●") + " 日 name " + Colored(th.Idle, "end")
	screen := uv.NewScreenBuffer(14, 1)
	uv.NewStyledString(Fill(line, 10, false)).Draw(screen, screen.Bounds())
	first, last := screen.CellAt(0, 0).Style, screen.CellAt(10, 0).Style
	if !same(first.Fg, th.Blocked) || !same(first.Bg, th.Selected.Bg) {
		t.Errorf("the first cell is %v", first)
	}
	if !same(last.Fg, th.Idle) || last.Bg != nil {
		t.Errorf("a cell behind the filled ones is %v", last)
	}
}

func TestButtonsOfTheKitAreDimmedWithoutAFill(t *testing.T) {
	Use(Resolve(tui.ThemeTerminal, tui.ProfileMono, terminals[0]))
	t.Cleanup(func() { current.Store(nil) })
	view := "text\n" + Styles().Button(tui.ButtonNormal, "Save", false)
	screen := uv.NewScreenBuffer(8, 2)
	uv.NewStyledString(Restyle(view, []tui.Target{{Rect: tui.Rect{Y: 1}, Action: "save"}})).Draw(screen, screen.Bounds())
	for x := range 8 {
		if got := screen.CellAt(x, 1).Style; got.Attrs != Current().Button.Attrs {
			t.Fatalf("cell %d is %v", x, got)
		}
	}
	if Restyle(view, nil) != view {
		t.Error("a line without actions changed")
	}
}

func TestCurrentMatchShowsWithoutColors(t *testing.T) {
	for _, profile := range []tui.ColorProfile{tui.ProfileMono, tui.ProfileANSI16, tui.ProfileTrueColor} {
		for _, name := range []string{tui.ThemeTerminal, autoDark, autoLight} {
			th := Resolve(name, profile, appearance.State{})
			if th.CurrentMatch.Attrs == th.Match.Attrs && th.CurrentMatch.Underline == th.Match.Underline {
				t.Errorf("%s, profile %v: %+v", name, profile, th.CurrentMatch)
			}
		}
	}
}

func TestElementsHaveColorsOfTheirOwn(t *testing.T) {
	for _, name := range []string{autoDark, "qatlas pastel", autoLight, tui.ThemeTerminal} {
		for _, profile := range []tui.ColorProfile{tui.ProfileTrueColor, tui.ProfileANSI256, tui.ProfileANSI16} {
			th := Resolve(name, profile, appearance.State{})
			for i, c := range th.Series {
				if c == nil || profile != tui.ProfileANSI16 && slices.Contains(th.Series[:i], c) {
					t.Errorf("%s, profile %v: color %d of a chart is %v", name, profile, i, c)
				}
			}
		}
		if s := Resolve(name, tui.ProfileMono, appearance.State{}).Element(tui.ElementPink); s != (uv.Style{}) {
			t.Errorf("%s has %v without colors", name, s)
		}
	}
}

func TestEveryPaintingThemeHasColorsForPrograms(t *testing.T) {
	for _, name := range config.Themes() {
		for _, profile := range []tui.ColorProfile{tui.ProfileTrueColor, tui.ProfileANSI256} {
			theme := Resolve(name, profile, terminals[0])
			if paints := theme.Kit.Paints(); paints != (theme.ANSI != nil) {
				t.Errorf("%s in %v: paints %t, colors %v", name, profile, paints, theme.ANSI)
			}
		}
		if Resolve(name, tui.ProfileANSI16, terminals[0]).ANSI != nil {
			t.Errorf("%s has colors for programs in 16 colors", name)
		}
	}
}
