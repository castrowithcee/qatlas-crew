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
	return Colored(Current().Series[i%len(Current().Series)], strings.Repeat("█", min(cells, max(width, 0))))
}

// Stack is one bar of width cells with a segment in the color of its series for each percent. Every share above zero
// shows while there is room, and the last one fills the rest.
func Stack(percents []int, width int) string {
	var b strings.Builder
	left := width
	for i, p := range percents {
		cells := min(max((p*width+50)/100, 1), left)
		if i == len(percents)-1 {
			cells = left
		}
		left -= cells
		if cells > 0 {
			b.WriteString(Colored(Current().Series[i%len(Current().Series)], strings.Repeat("█", cells)))
		}
	}
	return b.String()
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
