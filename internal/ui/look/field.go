package look

import (
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// FieldWidth is how many columns text of a Field takes.
func FieldWidth(text string) int { return lipgloss.Width(tui.Escape(text)) }

// Field draws a one-line input of an area in w columns and returns the column
// of its cursor. The selection shows only while the input has the keyboard.
func Field(l *line.Line, w int, focused bool, styles tui.Styles, style tui.TextStyle) (text string, column int) {
	v := l.Show(w, FieldWidth)
	for i, part := range []string{v.Before, v.Selected, v.After} {
		switch {
		case part == "":
		case i == 1 && focused:
			text += "\x1b[7m" + styles.Render(style, tui.Escape(part)) + "\x1b[27m"
		default:
			text += styles.Render(style, tui.Escape(part))
		}
	}
	return text, v.Cursor
}
