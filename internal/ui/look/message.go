package look

import (
	"cmp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Level is the kind of a message, which stands at what it is about with an icon and a color of its own.
type Level int

// The kinds, from what keeps an action from happening, the usual one, to what went well.
const (
	LevelWarning Level = iota
	LevelCritical
	LevelHint
	LevelSuccess
)

var levelIcons = [...]tui.IconName{icons.Warning, icons.CircleCross, icons.Info, icons.Check}

// MessageIcons are the icons of all levels.
func MessageIcons() []tui.IconName { return slices.Clone(levelIcons[:]) }

// Icon is the icon of the level.
func (l Level) Icon() tui.IconName { return levelIcons[l] }

func (l Level) color(p tui.Palette) tui.Color {
	switch l {
	case LevelCritical:
		return p.Fail
	case LevelHint:
		return cmp.Or(p.Info, p.Accent)
	case LevelSuccess:
		return p.OK
	}
	return p.Warn
}

// Style is the color of the bar and the icon of a message.
func (l Level) Style() uv.Style { return uv.Style{Fg: colorOf(l.color(Current().Kit.Palette()))} }

// Banner is a line that stands out in the color of the level.
func (l Level) Banner() uv.Style {
	p := Current().Kit.Palette()
	return banner(l.color(p), p)
}

// Lead is what stands before a row of a message: a bar, and in the first row the icon.
func (l Level) Lead(styles tui.Styles, first bool) string {
	icon := styles.Icon(l.Icon())
	if !first {
		icon = strings.Repeat(" ", ansi.StringWidth(icon))
	}
	return "│ " + icon + " "
}

// Lines are the rows of a message of untrusted text as an area draws them, in width cells.
func (l Level) Lines(styles tui.Styles, text string, width int) []string {
	room := max(width-ansi.StringWidth(l.Lead(styles, true)), 1)
	rows, style := strings.Split(ansi.Wrap(tui.Escape(text), room, ""), "\n"), l.Style()
	for i, row := range rows {
		rows[i] = style.String() + l.Lead(styles, i == 0) + ansi.ResetStyle + row
	}
	return rows
}
