package look

import (
	"cmp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
)

// Observe, if set, sees the actions of every toolbar drawn. Tests set it.
var Observe func([]Action)

// Shown, if set, sees every screen drawn. Tests set it.
var Shown func(screen string)

// Untold, if set, hears the label of every button of a window that no tooltip explains. Tests set it.
var Untold func(label string)

// parting is the number of blank cells before a. On a fill the blanks around the names tell neighbors apart; without
// one their reversed names would run together.
func (t Theme) parting(a Action) int {
	if a.Gap || t.Button.Attrs&uv.AttrReverse != 0 {
		return 1
	}
	return 0
}

// Toolbar draws actions as one continuous fill of names, with a blank before one with Gap,
// and returns a target for each, which ActionClicked reads. Keys and descriptions are not drawn. In little width the
// actions with an icon lose their name first, the last one first; what still does not fit goes on in further lines, so
// none is lost.
func Toolbar(width int, actions []Action) (lines []string, targets []tui.Target) {
	if width <= 0 || len(actions) == 0 {
		return nil, nil
	}
	if Observe != nil {
		Observe(actions)
	}
	theme := Current()
	labels := toolbarLabels(theme, width, actions)
	var line strings.Builder
	x := 0
	for i, a := range actions {
		w := lipgloss.Width(labels[i])
		switch blank := theme.parting(a); {
		case x == 0:
		case x+blank+w > width:
			lines, x = append(lines, line.String()), 0
			line.Reset()
		default:
			line.WriteString(strings.Repeat(" ", blank))
			x += blank
		}
		style := theme.Button
		if a.Active {
			style = theme.chosen()
		}
		targets = append(targets, tui.Target{
			Rect: tui.Rect{X: x, Y: len(lines), Width: w, Height: 1}, Zone: tui.ZoneRows, Item: actionRef + cmp.Or(a.ID, a.Key),
		})
		line.WriteString(style.Styled(labels[i]))
		x += w
	}
	return append(lines, line.String()), targets
}

// LeastWidth is the least width in which one line has all actions.
func LeastWidth(actions []Action) (width int) {
	theme := Current()
	for i, a := range actions {
		if i > 0 {
			width += theme.parting(a)
		}
		width += lipgloss.Width(" " + cmp.Or(a.Icon, a.Label) + " ")
	}
	return width
}

// chosen is the active action of a toolbar: its name in the accent, or on the accent fill where that would not tell
// it from the others.
func (t Theme) chosen() uv.Style {
	if t.ButtonKey.Fg == t.Button.Fg {
		return t.ButtonAccent
	}
	return t.ButtonKey
}

// toolbarLabels are the texts of the actions, icons without their names where one line would not hold all.
func toolbarLabels(theme Theme, width int, actions []Action) []string {
	styles := theme.Kit
	out := make([]string, len(actions))
	total := 0
	for i, a := range actions {
		if i > 0 {
			total += theme.parting(a)
		}
		name := a.Label
		if a.Icon != "" {
			name = strings.TrimSpace(a.Icon + " " + name)
		}
		out[i] = " " + name + " "
		total += lipgloss.Width(out[i])
	}
	for i := len(actions) - 1; i >= 0 && total > width; i-- {
		if icon := actions[i].Icon; icon != "" {
			short := " " + icon + " "
			total -= lipgloss.Width(out[i]) - lipgloss.Width(short)
			out[i] = short
		}
	}
	for i := range out {
		out[i] = styles.Truncate(out[i], width)
	}
	return out
}
