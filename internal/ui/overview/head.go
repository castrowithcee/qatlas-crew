package overview

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// leastHead is the least width left of the actions, below it they go on lines of their own.
	leastHead = 30
	headGap   = 2
)

// headed is the head of a screen: what left draws in the width it gets, the actions at the right of its first line,
// or below it where that is too narrow, and a rule.
func (a *Area) headed(width int, actions []look.Action, left func(room int) []string) []string {
	bar, targets := look.Toolbar(width, actions)
	room, x := width, 0
	if len(bar) == 1 {
		if w := lipgloss.Width(bar[0]); width-w-headGap >= leastHead {
			room, x = width-w-headGap, width-w
		}
	}
	lines := left(room)
	if x > 0 {
		lines[0] = pad(lines[0], x) + bar[0]
		a.keys = append(a.keys, tui.OffsetTargets(targets, x, 0)...)
	} else {
		a.keys = append(a.keys, tui.OffsetTargets(targets, 0, len(lines))...)
		lines = append(lines, bar...)
	}
	return append(lines, a.styles.Render(tui.StyleBorder, strings.Repeat("─", max(width, 0))))
}
