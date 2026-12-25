package look

import (
	"fmt"
	"image/color"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
)

func TestEveryThemeReadsOnTheFillsOfADiff(t *testing.T) {
	seen := 0
	for _, name := range config.Themes() {
		for _, profile := range []tui.ColorProfile{tui.ProfileTrueColor, tui.ProfileANSI256} {
			for _, term := range terminals {
				kit := Resolve(name, profile, term).Kit
				p, d := kit.Palette(), DiffColors(kit)
				if d == nil {
					if known(p.Base) {
						t.Errorf("%s %d: no fills", name, profile)
					}
					continue
				}
				seen++
				readsOnFills(t, fmt.Sprintf("%s %d", name, profile), kit, d, term)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no theme has fills")
	}
}

// readsOnFills checks every text color on every fill, and that fills differ.
func readsOnFills(t *testing.T, what string, kit tui.Styles, d *Diff, term appearance.State) {
	t.Helper()
	p := kit.Palette()
	for i, bg := range []color.Color{d.Add.Line, d.Add.Word, d.Del.Line, d.Del.Word, d.Empty, d.Head} {
		if same(bg, colorOf(p.Base)) {
			t.Errorf("%s: fill %d is the ground", what, i)
		}
		for style := tui.StyleText; style <= tui.StyleSyntaxFunction; style++ {
			fg := d.On(kit.Style(style).GetForeground(), bg)
			if _, none := fg.(lipgloss.NoColor); none {
				fg = term.Foreground
				if p.Text != "" {
					fg = colorOf(p.Text)
				}
			}
			if got := contrast(fg, bg); got < minContrast {
				t.Errorf("%s: style %d on fill %d: contrast %.2f", what, style, i, got)
			}
		}
	}
	if contrast(d.HeadText, d.Head) < minContrast {
		t.Errorf("%s: the head does not read", what)
	}
	if same(d.Add.Line, d.Add.Word) || same(d.Del.Line, d.Del.Word) || same(d.Add.Line, d.Del.Line) {
		t.Errorf("%s: fills look alike", what)
	}
}

func TestNoFillsInFewColors(t *testing.T) {
	for _, profile := range []tui.ColorProfile{tui.ProfileANSI16, tui.ProfileMono} {
		for _, name := range config.Themes() {
			if DiffColors(Resolve(name, profile, terminals[0]).Kit) != nil {
				t.Errorf("%s in profile %d has fills", name, profile)
			}
		}
	}
}
