package look

import (
	"cmp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// separator is between two actions of a toolbar.
const separator = "·"

// Toolbar draws actions as one continuous fill of names, with a dot between neighbors, and returns a target for each,
// which ActionClicked reads. Keys and descriptions are not drawn. In little width the actions with an icon lose their
// name first, the last one first; what still does not fit goes on in further lines, so none is lost.
func Toolbar(width int, actions []Action) (lines []string, targets []tui.Target) {
	if width <= 0 || len(actions) == 0 {
		return nil, nil
	}
	theme := Current()
	labels := toolbarLabels(theme.Kit, width, actions)
	var line strings.Builder
	x := 0
	for i, a := range actions {
		w := lipgloss.Width(labels[i])
		switch {
		case x == 0:
		case x+1+w > width:
			lines, x = append(lines, line.String()), 0
			line.Reset()
		default:
			line.WriteString(theme.ButtonKey.Styled(separator))
			x++
		}
		style := theme.Button
		if a.Active {
			style = theme.ButtonAccent
		}
		targets = append(targets, tui.Target{
			Rect: tui.Rect{X: x, Y: len(lines), Width: w, Height: 1}, Zone: tui.ZoneRows, Item: actionRef + cmp.Or(a.ID, a.Key),
		})
		line.WriteString(style.Styled(labels[i]))
		x += w
	}
	return append(lines, line.String()), targets
}

// toolbarLabels are the texts of the actions, icons without their names where one line would not hold all.
func toolbarLabels(styles tui.Styles, width int, actions []Action) []string {
	out := make([]string, len(actions))
	total := len(actions) - 1 // the dots
	for i, a := range actions {
		name := a.Label
		if a.Icon != "" {
			name = strings.TrimSpace(a.Icon + " " + name)
		}
		out[i] = styles.Truncate(" "+name+" ", width)
		total += lipgloss.Width(out[i])
	}
	for i := len(actions) - 1; i >= 0 && total > width; i-- {
		if icon := actions[i].Icon; icon != "" {
			short := styles.Truncate(" "+icon+" ", width)
			total -= lipgloss.Width(out[i]) - lipgloss.Width(short)
			out[i] = short
		}
	}
	return out
}
