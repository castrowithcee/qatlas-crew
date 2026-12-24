package look

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// Narrow is set by the frame while the narrow view shows.
var Narrow bool

// Divider is the fine line that parts tabs and filter rows from what they
// choose: one line of width cells in the narrow view, none in the wide one.
func Divider(width int) []string {
	if !Narrow || width <= 0 {
		return nil
	}
	return []string{Current().Kit.Render(tui.StyleBorder, strings.Repeat("─", width))}
}
