package files

import (
	"cmp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// leastRuled is the least height of the area that has a row left for the rule below the head.
const leastRuled = 8

// headed draws the head of a screen: left is its first line, whose targets stay where they are, with buttons beside it.
func (a *base) headed(g *page, buttons []look.Action, left func(room int) (string, []tui.Target)) {
	var targets []tui.Target
	lines, actions := look.Head(a.iconStyles(), g.width, buttons, func(room int) []string {
		line, at := left(room)
		targets = at
		return []string{line}
	})
	if a.height < leastRuled {
		lines = lines[:len(lines)-1] // the rule
	}
	g.add(lines, append(targets, actions...))
	if line := a.sudoLine(); line != "" {
		g.text(a.styles, tui.StyleWarn, line)
	}
}

// iconStyles draw the icons of the actions.
func (a *base) iconStyles() tui.Styles {
	if a.host == nil {
		return a.styles
	}
	return a.host.WithIcons(a.styles)
}

// back is the way back at the left of a head.
func (a *base) back(name string, width int) (string, []tui.Target) {
	a.wayBack = name
	text := a.styles.Truncate("‹ "+name, width)
	w := lipgloss.Width(text)
	accent := look.Current().Accent
	return accent.Styled(text) + "  ", []tui.Target{look.TitleTarget("esc", tui.Rect{Width: w, Height: 1})}
}

// title is the end of a path, which says more than its start.
func (a *base) title(path string, width int) string {
	path = tui.Escape(path)
	for lipgloss.Width(path) > max(width, 0) && path != "" {
		path = string([]rune(path)[1:])
	}
	return a.styles.Render(tui.StyleTitle, path)
}

// foot draws the buttons that confirm and cancel at the right, the main one filled, in further lines where one
// does not hold them.
func (a *base) foot(width int, actions []look.Action) (lines []string, targets []tui.Target) {
	if width <= 0 || len(actions) == 0 {
		return nil, nil
	}
	theme := look.Current()
	var row []look.Action
	used := 0
	flush := func() {
		var line strings.Builder
		x := max(width-used, 0)
		line.WriteString(strings.Repeat(" ", x))
		for i, b := range row {
			if i > 0 {
				line.WriteByte(' ')
				x++
			}
			text := a.styles.Truncate(" "+b.Label+" ", width)
			style := theme.Button
			if b.Active {
				style = theme.ButtonAccent
			}
			targets = append(targets, look.TitleTarget(cmp.Or(b.ID, b.Key), tui.Rect{X: x, Y: len(lines), Width: lipgloss.Width(text), Height: 1}))
			line.WriteString(style.Styled(text))
			x += lipgloss.Width(text)
		}
		lines = append(lines, line.String())
		row, used = nil, 0
	}
	for _, b := range actions {
		w := lipgloss.Width(b.Label) + 2
		if used > 0 && used+1+w > width {
			flush()
		}
		if used > 0 {
			used++
		}
		row, used = append(row, b), used+w
	}
	flush()
	return lines, targets
}
