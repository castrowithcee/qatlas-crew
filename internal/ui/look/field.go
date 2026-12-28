package look

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"

	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// SearchHeight is the height of a search box with its frame. With less it is one row without one.
const SearchHeight = 3

// SearchRoom is the height from which a search box has its frame. Lower windows keep the rows for their content.
const SearchRoom = 12

// SearchRows is the height of the search box in an area of have rows.
func SearchRows(have int) int {
	if have >= SearchRoom {
		return SearchHeight
	}
	return 1
}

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

// Framed puts a fine frame with round corners around rows, each cut or filled to width-4 cells. In ASCII the corners
// are plus signs.
func Framed(styles tui.Styles, frame tui.TextStyle, width int, rows []string) []string {
	corners := FrameChars(styles)
	edge := func(left, right string) string {
		return styles.Render(frame, left+strings.Repeat(corners[4], max(width-2, 0))+right)
	}
	side := styles.Render(frame, corners[5])
	out := []string{edge(corners[0], corners[1])}
	for _, row := range rows {
		room := max(width-4, 0)
		row = styles.Truncate(row, room)
		out = append(out, side+" "+row+strings.Repeat(" ", max(room-lipgloss.Width(row), 0))+" "+side)
	}
	return append(out, edge(corners[2], corners[3]))
}

// FrameChars are the characters of a frame: the upper left and right and the lower left and right corner, the
// horizontal and the vertical line.
func FrameChars(styles tui.Styles) [6]string {
	if styles.Charset() != tui.CharsetUnicode {
		return [6]string{"+", "+", "+", "+", "-", "|"}
	}
	return [6]string{"╭", "╮", "╰", "╯", "─", "│"}
}

// searchLead is the magnifier before the text of a search box, "" where the styles draw none.
func searchLead(styles tui.Styles) string {
	if icon := styles.Icon(icons.Search); icon != "" {
		return icon + " "
	}
	return ""
}

// SearchText is where the text of a search box of width and height is, counted from its first cell.
func SearchText(styles tui.Styles, width, height int) (x, y, w int) {
	edge := 1 // a blank
	if height >= SearchHeight {
		edge, y = 2, 1
	}
	x = edge + lipgloss.Width(searchLead(styles))
	return x, y, max(width-x-edge, 0)
}

// SearchBox draws the field of a search or filter: a magnifier, the typed text or hint, in a frame with round corners,
// which is in the accent while the field has the keyboard. With less than SearchHeight rows it is one row without a
// frame. It returns the rows, to be drawn in width cells, and where the cursor is in them.
func SearchBox(styles tui.Styles, l *line.Line, hint string, width, height int, focused bool) (rows []string, x, y int) {
	x, y, w := SearchText(styles, width, height)
	text, column := Field(l, w, focused, styles, tui.StyleText)
	if l.String() == "" {
		text = styles.Render(tui.StyleHint, styles.Truncate(tui.Escape(hint), w))
	}
	lead := styles.Render(tui.StyleActive, searchLead(styles))
	row := lead + text
	if height < SearchHeight {
		return []string{" " + styles.Truncate(row, max(width-1, 0))}, x + column, y
	}
	frame := tui.StyleBorder
	if focused {
		frame = tui.StyleActive
	}
	return Framed(styles, frame, width, []string{row}), x + column, y
}
