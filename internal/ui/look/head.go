package look

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
)

const (
	// leastHead is the least width left of the actions, below it they go on lines of their own.
	leastHead = 30
	// HeadGap is between two parts of a head.
	HeadGap = 2
)

// Head is the head of a screen: what left draws in the width it gets, the actions at the right of its first line, or
// below it where that is too narrow, and a rule. The targets are those of the actions.
func Head(styles tui.Styles, width int, actions []Action, left func(room int) []string) ([]string, []tui.Target) {
	bar, targets := Toolbar(width, Iconed(styles, actions))
	room, x := width, 0
	if len(bar) == 1 {
		if w := lipgloss.Width(bar[0]); width-w-HeadGap >= leastHead {
			room, x = width-w-HeadGap, width-w
		}
	}
	lines, y := left(room), 0
	if x > 0 {
		lines[0] = tui.Pad(lines[0], x) + bar[0]
	} else {
		y = len(lines)
		lines = append(lines, bar...)
	}
	rule := styles.Render(tui.StyleBorder, strings.Repeat("─", max(width, 0)))
	return append(lines, rule), tui.OffsetTargets(targets, x, y)
}
