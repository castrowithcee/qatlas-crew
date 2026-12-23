package look

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
)

// quietContrast is the least contrast secondary text keeps on the selection.
const quietContrast = 3

// OnSelected is s on a selected entry: on its fill, or reversed with it where
// the theme has none. Colors of status stay, secondary text reads either way.
func (t Theme) OnSelected(s uv.Style) uv.Style {
	quiet := s.Fg != nil && (s.Fg == t.Quiet.Fg || s.Fg == t.Frame.Fg)
	if t.Selected.Attrs&uv.AttrReverse != 0 {
		if quiet {
			s.Fg = nil
		}
		s.Attrs |= uv.AttrReverse
		return s
	}
	if s.Fg == nil || quiet && contrast(s.Fg, t.Selected.Bg) < quietContrast {
		s.Fg = t.Selected.Fg
	}
	s.Bg = t.Selected.Bg
	return s
}

// Row is a selected line of an area over width cells, bold while the list has
// the keyboard.
func Row(text string, width int, focused bool) string {
	style := Current().Selected
	if focused {
		style.Attrs |= uv.AttrBold
	}
	return style.Styled(tui.Pad(text, width))
}

// Unbarred fills the cell before the selected row of a list of the kit, where
// the kit draws a bar.
func Unbarred(styles tui.Styles, view string) string {
	return strings.ReplaceAll(view, styles.Render(tui.StyleSelectionMark, "▌"), styles.Render(tui.StyleActiveRow, " "))
}
