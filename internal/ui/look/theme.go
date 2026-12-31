package look

import (
	"image/color"
	"sync"
	"sync/atomic"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
)

// The themes auto picks.
const (
	autoDark  = "qatlas dark"
	autoLight = "qatlas light"
)

// Theme is every color of the user interface: Kit for the widgets and areas,
// the rest for the frame.
type Theme struct {
	Kit tui.Styles
	// Ground is what cells without a color of their own get, zero where the
	// theme paints nothing.
	Ground uv.Style
	// ANSI are the 16 colors of programs in panes, whose default colors are
	// those of Ground. Nil where the theme has none for them.
	ANSI *[16]color.Color

	Quiet  uv.Style // secondary text
	Head   uv.Style // headings of lists
	Frame  uv.Style // borders and dividers
	Focus  uv.Style // the border of what has the focus
	Accent uv.Style // text that stands out

	Button       uv.Style // something to click, dimmed
	ButtonKey    uv.Style // the key named on a Button
	ButtonAccent uv.Style // the active tab or area and the main action
	Selected     uv.Style // the selected entry, over its whole width
	Field        uv.Style // something to type in, zero where the theme has no fill

	Notice uv.Style
	Mode   uv.Style

	// Match marks what a search found in a pane, CurrentMatch the one gone to,
	// which also shows without colors.
	Match, CurrentMatch uv.Style

	// Status of agents, and commits ahead and behind.
	Idle, Working, Done, Blocked color.Color
	// Series are the colors of the parts of a chart.
	Series [6]color.Color
}

var set = sync.OnceValue(func() *tui.ThemeSet {
	s, err := tui.NewThemeSet(append(themes(),
		tui.DarkTheme(autoDark), tui.PastelTheme("qatlas pastel"), tui.LightTheme(autoLight)))
	if err != nil {
		panic(err) // the themes are fixed
	}
	return s
})

var current atomic.Pointer[Theme]

// Current is the theme in use: the terminal theme in sixteen colors until Use.
func Current() Theme {
	if t := current.Load(); t != nil {
		return *t
	}
	return Resolve(tui.ThemeTerminal, tui.ProfileANSI16, appearance.State{})
}

// Use makes t the theme in use.
func Use(t Theme) { current.Store(&t) }

// Styles are the styles of the kit in the theme in use.
func Styles() tui.Styles { return Current().Kit }

// Resolve returns the theme of a setting on a terminal with the given color
// profile and state. auto is dark until the terminal has told that it is light.
func Resolve(name string, profile tui.ColorProfile, term appearance.State) Theme {
	if name == "" || name == config.ThemeAuto {
		name = autoDark
		if term.Scheme == appearance.Light {
			name = autoLight
		}
	}
	var reported *tui.TerminalColors
	if term.Foreground != nil && term.Background != nil {
		reported = &tui.TerminalColors{Foreground: tui.ColorOf(term.Foreground), Background: tui.ColorOf(term.Background)}
	}
	kit, _ := set().Resolve(name, profile, tui.CharsetUnicode, reported)
	if reported != nil && kit.Palette().Text == "" {
		diffColors(kit, term.Foreground)
	}
	t := themeOf(kit)
	if kit.Paints() && (profile == tui.ProfileTrueColor || profile == tui.ProfileANSI256) {
		t.ANSI = programColors(name)
	}
	return t
}

func themeOf(kit tui.Styles) Theme {
	p := kit.Palette()
	quiet := uv.Style{Fg: colorOf(p.TextDim)}
	t := Theme{
		Kit: kit, Quiet: quiet, Head: quiet, Frame: uv.Style{Fg: colorOf(p.Border)},
		Focus: uv.Style{Fg: colorOf(p.BorderFocus)}, Accent: uv.Style{Fg: colorOf(p.Accent), Attrs: uv.AttrBold},
		Button: dimmed(filled(p.Surface, p.Text)), ButtonAccent: accented(p), Selected: filled(p.Selection, p.Text),
		Notice: banner(p.Warn, p), Mode: banner(p.Warn, p),
		Idle: colorOf(p.OK), Working: colorOf(p.Warn), Done: colorOf(p.Brand[3]), Blocked: colorOf(p.Fail),
	}
	t.Match, t.CurrentMatch = t.Selected, t.ButtonAccent
	t.CurrentMatch.Attrs |= uv.AttrBold
	t.CurrentMatch.Underline = uv.UnderlineSingle
	t.ButtonKey = keyOn(t.Button, p.Accent)
	if known(p.Surface) {
		t.Field = filled(p.Surface, p.Text)
	}
	for i, c := range []tui.ElementColor{tui.ElementTurquoise, tui.ElementOrange, tui.ElementViolet, tui.ElementGreen,
		tui.ElementPink, tui.ElementBlue} {
		t.Series[i] = t.Element(c).Fg
	}
	t.Head.Attrs, t.Notice.Attrs = uv.AttrBold, t.Notice.Attrs|uv.AttrBold
	if kit.Paints() {
		t.Ground = uv.Style{Fg: colorOf(p.Text), Bg: colorOf(p.Base)}
	}
	return t
}

// Element is text or an icon in a color that tells kinds apart, and never a state. It says nothing alone.
func (t Theme) Element(c tui.ElementColor) uv.Style {
	return uv.Style{Fg: colorOf(t.Kit.Palette().Elements[c].Full)}
}

// colorOf is nil for the default of the terminal.
func colorOf(c tui.Color) color.Color {
	if c == "" {
		return nil
	}
	return lipgloss.Color(string(c))
}

// known reports whether the color of c does not depend on the terminal: a hex
// value or an index above the sixteen of its scheme.
func known(c tui.Color) bool {
	if c == "" {
		return false
	}
	switch colorOf(c).(type) {
	case ansi.BasicColor:
		return false
	}
	return true
}

// filled is the text of the theme on the fill bg, reverse video where the
// theme has no fill, so that it shows without colors too.
func filled(bg, text tui.Color) uv.Style {
	if !known(bg) {
		return uv.Style{Attrs: uv.AttrReverse}
	}
	return uv.Style{Fg: colorOf(text), Bg: colorOf(bg)}
}

// dimmed tells a button without a fill from the selection and the accent,
// which are reversed too.
func dimmed(s uv.Style) uv.Style {
	if s.Attrs&uv.AttrReverse != 0 {
		s.Attrs |= uv.AttrFaint
	}
	return s
}

// keyOn is a key on a button, in the accent where that reads.
func keyOn(button uv.Style, accent tui.Color) uv.Style {
	if button.Bg != nil && known(accent) && contrast(colorOf(accent), button.Bg) >= minContrast {
		button.Fg = colorOf(accent)
	}
	button.Attrs |= uv.AttrBold
	return button
}

func accented(p tui.Palette) uv.Style {
	if !known(p.Accent) {
		return uv.Style{Fg: colorOf(p.Accent), Attrs: uv.AttrReverse | uv.AttrBold}
	}
	return uv.Style{Fg: readable(p.Accent, p.Base), Bg: colorOf(p.Accent), Attrs: uv.AttrBold}
}

// banner is a line that stands out on the color bg.
func banner(bg tui.Color, p tui.Palette) uv.Style {
	switch {
	case bg == "":
		return uv.Style{Attrs: uv.AttrReverse}
	case !known(bg):
		return uv.Style{Fg: ansi.Black, Bg: colorOf(bg)}
	}
	return uv.Style{Fg: readable(bg, p.Base), Bg: colorOf(bg)}
}

// readable is the text color on bg: prefer where it reads, else black or
// white, of which one always does.
func readable(bg, prefer tui.Color) color.Color {
	fill := colorOf(bg)
	if known(prefer) && contrast(colorOf(prefer), fill) >= minContrast {
		return colorOf(prefer)
	}
	black, white := color.RGBA{A: 0xff}, color.RGBA{0xff, 0xff, 0xff, 0xff}
	if contrast(black, fill) >= contrast(white, fill) {
		return black
	}
	return white
}
