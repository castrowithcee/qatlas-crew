package look

import (
	"image/color"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// darkFrom is the luminance below which a fill counts as dark.
const darkFrom = 0.2

// Hovered is s on a cell under the mouse pointer: its fill lighter in a dark theme and darker in a light one. reduce
// returns a color as the terminal shows it. Where there is no fill that could change so, the cell is underlined.
func (t Theme) Hovered(s uv.Style, reduce func(color.Color) color.Color) uv.Style {
	if _, basic := s.Bg.(ansi.BasicColor); s.Bg != nil && !basic && s.Attrs&uv.AttrReverse == 0 {
		base := t.Ground.Bg
		if base == nil {
			base = s.Bg
		}
		dark := luminance(base) < darkFrom
		// The least step that the colors of the terminal can tell.
		for _, by := range []float64{0.12, 0.25, 0.45} {
			next := reduce(shift(s.Bg, dark, by))
			if next != nil && (dark && luminance(next) > luminance(s.Bg) || !dark && luminance(next) < luminance(s.Bg)) {
				s.Bg = next
				return s
			}
		}
	}
	if s.Underline != uv.UnderlineNone {
		s.Attrs ^= uv.AttrReverse
	}
	s.Underline = uv.UnderlineSingle
	s.Attrs |= uv.AttrBold
	return s
}

// shift moves c by the given share towards white, or towards black.
func shift(c color.Color, lighter bool, by float64) color.Color {
	to := 0.0
	if lighter {
		to = 0xffff
	}
	r, g, b, _ := c.RGBA()
	channel := func(v uint32) uint8 { return uint8(uint32(float64(v)+(to-float64(v))*by) >> 8) }
	return color.RGBA{channel(r), channel(g), channel(b), 0xff}
}
