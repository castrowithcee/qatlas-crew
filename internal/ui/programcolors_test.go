package ui

import (
	"encoding/json"
	"image/color"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// themed is a user interface in a dark terminal with one pane whose program
// names no color, two of the sixteen, one above them and one of its own.
type themed struct {
	*fixture
	theme, colors string
}

func startThemed(t *testing.T, profile tui.ColorProfile) *themed {
	t.Helper()
	f := &themed{theme: "qatlas light", colors: config.ColorsTheme}
	f.fixture = startSide(t, wide, 24, &Sidebar{Theme: func() string { return f.theme },
		TerminalColors: func() string { return f.colors }}, nil)
	t.Cleanup(func() { look.Use(look.Resolve("terminal", tui.ProfileANSI16, appearance.State{})) })
	f.model.colors.profile = profile
	f.send(bg(nearBlack), uv.DarkColorSchemeEvent{})
	screen := proto.Screen{Revision: 1, Cols: 6, Rows: 1, Cells: []proto.Cell{
		{Text: "a"},
		{Text: "b", Fg: paletteColor(1), Bg: paletteColor(15)},
		{Text: "c", Fg: paletteColor(200), Bg: proto.Color{Kind: proto.ColorRGB, A: 1, B: 2, C: 3}},
		{Text: "d", Attrs: proto.AttrUnderline, Underline: proto.UnderlineSingle, UnderlineColor: paletteColor(2)},
		{Text: " "}, {Text: " "},
	}}
	f.server.Show(f.model.keyPane(), screen)
	f.settle()
	return f
}

func paletteColor(i uint8) proto.Color { return proto.Color{Kind: proto.ColorIndexed, A: i} }

// pane draws the frame and returns the cell at a place inside the pane.
func (f *themed) pane() func(x, y int) uv.Style {
	f.t.Helper()
	m := f.model
	c := newCanvas(m.width, m.height, m.method)
	c.profile = m.colors.profile
	c.paint(look.Current().Ground)
	c.usePrograms(m.colors.programs)
	tiles := m.drawPanes(c, m.layout())
	if len(tiles) != 1 || tiles[0].screen == nil {
		f.t.Fatal("no screen")
	}
	at := tiles[0].inner
	return func(x, y int) uv.Style { return c.CellAt(at.X+x, at.Y+y).Style }
}

// reported is the last report of colors.
func (f *themed) reported() api.ClientTheme {
	f.t.Helper()
	all := f.themes()
	if len(all) == 0 {
		f.t.Fatal("no report")
	}
	var out api.ClientTheme
	if err := json.Unmarshal([]byte(all[len(all)-1]), &out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func TestProgramsAreShownInTheColorsOfTheTheme(t *testing.T) {
	f := startThemed(t, tui.ProfileTrueColor)
	at, ground := f.pane(), look.Current().Ground
	ansiOf := look.Current().ANSI
	for _, x := range []int{0, 3, 4} { // text, underlined text and a blank of the program
		if s := at(x, 0); !sameColor(s.Fg, ground.Fg) || !sameColor(s.Bg, ground.Bg) {
			t.Errorf("cell %d has %v on %v", x, s.Fg, s.Bg)
		}
	}
	if s := at(10, 3); !sameColor(s.Bg, ground.Bg) {
		t.Errorf("beside the screen of the program: %v", s.Bg)
	}
	if s := at(1, 0); !sameColor(s.Fg, ansiOf[1]) || !sameColor(s.Bg, ansiOf[15]) {
		t.Errorf("colors 1 and 15: %v on %v", s.Fg, s.Bg)
	}
	if s := at(2, 0); s.Fg != ansi.IndexedColor(200) || !sameColor(s.Bg, color.RGBA{1, 2, 3, 0xff}) {
		t.Errorf("colors of the program: %v on %v", s.Fg, s.Bg)
	}
	if s := at(3, 0); !sameColor(s.UnderlineColor, ansiOf[2]) {
		t.Errorf("underline: %v", s.UnderlineColor)
	}
	got := f.reported()
	if got.Background != hexColor(ground.Bg) || got.Foreground != hexColor(ground.Fg) ||
		got.Palette[1] != hexColor(ansiOf[1]) || len(got.Palette) != 16 || got.Scheme != api.SchemeLight {
		t.Errorf("a light theme in a dark terminal reports %+v", got)
	}
}

func TestProgramColorsFollowTheTheme(t *testing.T) {
	f := startThemed(t, tui.ProfileTrueColor)
	f.themes()
	f.theme = "dracula"
	f.model.restyle()
	if got := f.reported(); got.Background != "#282a36" || got.Palette[4] != "#bd93f9" || got.Scheme != api.SchemeDark {
		t.Errorf("after the change the report is %+v", got)
	}
	if s := f.pane()(0, 0); hexColor(s.Bg) != "#282a36" {
		t.Errorf("the pane has %v", s.Bg)
	}
}

// keepsTerminal checks that the pane and the report are those of the terminal.
func (f *themed) keepsTerminal() {
	f.t.Helper()
	f.themes()
	f.model.restyle()
	at, ground := f.pane(), look.Current().Ground
	if s := at(1, 0); s.Fg != ansi.BasicColor(1) || s.Bg != ansi.BasicColor(15) {
		f.t.Errorf("colors 1 and 15: %v on %v", s.Fg, s.Bg)
	}
	if s := at(0, 0); s.Fg != nil || s.Bg != nil {
		f.t.Errorf("default colors: %v on %v (ground %v)", s.Fg, s.Bg, ground.Bg)
	}
}

func TestLikeYourTerminalKeepsTheColorsOfTheTerminal(t *testing.T) {
	f := startThemed(t, tui.ProfileTrueColor)
	f.colors = config.ColorsTerminal
	f.keepsTerminal()
	// The server is told of the terminal again.
	f.colors = config.ColorsTheme
	f.model.restyle()
	f.themes()
	f.colors = config.ColorsTerminal
	f.model.restyle()
	if got := f.reported(); got.Background != "#111111" || len(got.Palette) != 0 || got.Scheme != api.SchemeDark {
		t.Errorf("the report is %+v", got)
	}
}

func TestProgramColorsWithoutThoseOfATheme(t *testing.T) {
	for _, c := range []struct {
		name, theme string
		profile     tui.ColorProfile
	}{
		{"terminal theme", "terminal", tui.ProfileTrueColor},
		{"16 colors", "qatlas light", tui.ProfileANSI16},
		{"no color", "qatlas light", tui.ProfileMono},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := startThemed(t, c.profile)
			f.theme = c.theme
			f.keepsTerminal()
		})
	}
}

func TestProgramColorsIn256Colors(t *testing.T) {
	f := startThemed(t, tui.ProfileANSI256)
	at, ground := f.pane(), look.Current().Ground
	if s := at(0, 0); !sameColor(s.Bg, ground.Bg) || ground.Bg == nil {
		t.Errorf("background %v, ground %v", s.Bg, ground.Bg)
	}
	if _, ok := at(1, 0).Fg.(ansi.IndexedColor); !ok {
		t.Errorf("color 1 is %T", at(1, 0).Fg)
	}
	f.send(tea.FocusMsg{})
	if got := f.reported(); got.Background != hexColor(ground.Bg) {
		t.Errorf("reported %s", got.Background)
	}
}
