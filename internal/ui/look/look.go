// Package look holds what the areas of the user interface share to draw the
// widgets of qatlas-kit: the styles, the buttons and the bar below an area.
package look

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// buttonRef starts the item of the target of a button.
const buttonRef = "\x00b"

// Styles are the styles of the kit in the sixteen colors of the terminal, as
// the frame around the areas uses them.
func Styles() tui.Styles {
	set, err := tui.NewThemeSet(nil)
	if err != nil {
		panic(err) // the themes are those of the kit
	}
	styles, _ := set.Resolve(tui.ThemeTerminal, tui.ProfileANSI16, tui.CharsetUnicode, nil)
	return styles
}

// Button is something to click.
type Button struct{ ID, Label string }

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
		label := styles.Truncate("["+b.Label+"]", max(width, 0))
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
		line.WriteString(styles.Render(tui.StyleKey, label))
		x += w
	}
	if x > 0 {
		flush()
	}
	return lines, targets
}

// Clicked returns the button a click hit.
func Clicked(r tui.MouseResult) (id string, ok bool) { return strings.CutPrefix(r.Item, buttonRef) }
