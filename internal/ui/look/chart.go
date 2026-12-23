package look

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The colors of charts, sixteen of the terminal like Styles.
var (
	seriesColors = []color.Color{ansi.Cyan, ansi.Yellow, ansi.Green, ansi.Magenta, ansi.Red, ansi.Blue}
	// ActivityColor is that of the commits over time.
	ActivityColor color.Color = ansi.Blue
)

// Colored draws text in c.
func Colored(c color.Color, text string) string {
	return lipgloss.NewStyle().Foreground(c).Render(text)
}

// Bar is a bar of percent of width cells in the color of series i. Any share above zero shows.
func Bar(i, percent, width int) string {
	cells := max((percent*width+50)/100, 1)
	return Colored(seriesColors[i%len(seriesColors)], strings.Repeat("█", min(cells, max(width, 0))))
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
			b.WriteString(Colored(seriesColors[i%len(seriesColors)], strings.Repeat("█", cells)))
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
	return Colored(ActivityColor, b.String())
}
