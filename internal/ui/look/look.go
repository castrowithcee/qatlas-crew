// Package look holds what the areas of the user interface share to draw the
// widgets of qatlas-kit and the frame around them: the themes, which hold every
// color of the user interface, the buttons and the bar below an area.
package look

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// buttonRef starts the item of the target of a button.
const buttonRef = "\x00b"

// Button is something to click. Accent marks the active tab and the main
// action of a dialog.
type Button struct {
	ID, Label string
	Accent    bool
}

// Buttons draws the buttons side by side in lines of at most width cells and
// returns a target for each.
func Buttons(styles tui.Styles, width int, buttons []Button) (lines []string, targets []tui.Target) {
	var line strings.Builder
	x := 0
	flush := func() {
		lines = append(lines, line.String())
		line.Reset()
		x = 0
	}
	for _, b := range buttons {
		label := styles.Truncate(" "+b.Label+" ", max(width, 0))
		w := lipgloss.Width(label)
		if x > 0 && x+1+w > width {
			flush()
		}
		if x > 0 {
			line.WriteByte(' ')
			x++
		}
		targets = append(targets, tui.Target{
			Rect: tui.Rect{X: x, Y: len(lines), Width: w, Height: 1}, Zone: tui.ZoneRows, Item: buttonRef + b.ID,
		})
		style := Current().Button
		if b.Accent {
			style = Current().ButtonAccent
		}
		line.WriteString(style.Styled(label))
		x += w
	}
	if x > 0 {
		flush()
	}
	return lines, targets
}

// Clicked returns the button a click hit.
func Clicked(r tui.MouseResult) (id string, ok bool) { return strings.CutPrefix(r.Item, buttonRef) }
