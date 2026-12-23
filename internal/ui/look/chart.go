package look

import (
	"image/color"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
)

// Colored draws text in c.
func Colored(c color.Color, text string) string {
	return (&uv.Style{Fg: c}).Styled(text)
}

// Bar is a bar of percent of width cells in the color of series i. Any share above zero shows.
func Bar(i, percent, width int) string {
	cells := max((percent*width+50)/100, 1)
	series := Current().Series
	return Colored(series[i%len(series)], strings.Repeat("█", min(cells, max(width, 0))))
}

// Spark is one block for each value, scaled to the largest, and a dot for none.
func Spark(values []int) string {
	blocks := []rune("▁▂▃▄▅▆▇█")
	top := 1
	for _, v := range values {
		top = max(top, v)
	}
	var b strings.Builder
	for _, v := range values {
		if v <= 0 {
			b.WriteRune('·')
			continue
		}
		b.WriteRune(blocks[(v*len(blocks)-1)/top])
	}
	return Colored(Current().Accent.Fg, b.String())
}
