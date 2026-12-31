package look

import (
	"image/color"
	"math"
)

// minContrast is the least contrast of text on a fill, as WCAG asks.
const minContrast = 4.5

// Readable reports that text of the color fg can be read on bg. Without one of them, that is not known.
func Readable(fg, bg color.Color) bool {
	return fg != nil && bg != nil && contrast(fg, bg) >= minContrast
}

// contrast is the WCAG contrast ratio of two colors, from 1 to 21.
func contrast(a, b color.Color) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

func luminance(c color.Color) float64 {
	channel := func(v uint32) float64 {
		s := float64(v) / 0xffff
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	r, g, b, _ := c.RGBA()
	return 0.2126*channel(r) + 0.7152*channel(g) + 0.0722*channel(b)
}
