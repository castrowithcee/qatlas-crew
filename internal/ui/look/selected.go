package look

import (
	"image/color"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// quietContrast is the least contrast secondary text keeps on the selection.
const quietContrast = 3

// OnSelected is s on a selected entry: on its fill, or reversed with it where
// the theme has none. Colors of status stay, secondary text reads either way.
func (t Theme) OnSelected(s uv.Style) uv.Style {
	quiet := same(s.Fg, t.Quiet.Fg) || same(s.Fg, t.Frame.Fg)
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

// same compares colors by what they show, since a parsed one has another type.
func same(a, b color.Color) bool {
	if a == nil || b == nil {
		return false
	}
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	return ar == br && ag == bg && ab == bb
}

// Fill puts the first width cells of a styled line on the fill of a selected
// entry and keeps their colors.
func Fill(line string, width int, focused bool) string {
	t := Current()
	cells := uv.NewScreenBuffer(max(ansi.StringWidth(line), width), 1)
	uv.NewStyledString(line).Draw(cells, cells.Bounds())
	for x := range width {
		cell := cells.CellAt(x, 0)
		if cell == nil || cell.Width == 0 {
			continue // the second half of a wide one
		}
		style := cell.Style
		if focused {
			style.Attrs |= uv.AttrBold
		}
		cell.Style = t.OnSelected(style)
	}
	return cells.Render()
}

// Mark puts the columns from to to of a styled line on the look of selected text.
func Mark(line string, from, to int) string {
	cells := uv.NewScreenBuffer(max(ansi.StringWidth(line), to), 1)
	uv.NewStyledString(line).Draw(cells, cells.Bounds())
	for x := from; x < to; x++ {
		if cell := cells.CellAt(x, 0); cell != nil && cell.Width > 0 {
			lit := *cell
			lit.Style = Current().Selected
			cells.SetCell(x, 0, &lit)
		}
	}
	return cells.Render()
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
