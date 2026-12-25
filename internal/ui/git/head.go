package git

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// leastHead is the least width left of the actions, below it they go on lines of their own.
	leastHead = 30
	headGap   = 2
)

// head draws the head of the area: what is shown at the left, the actions at the right of its line or below it where
// that is too narrow, and a rule.
func (a *Area) head(g *page, p *place) {
	if len(p.views) == 0 {
		return
	}
	bar, targets := look.Toolbar(g.width, a.barActions(g.width))
	room, x := g.width, 0
	if len(bar) == 1 {
		if w := width(bar[0]); g.width-w-headGap >= leastHead {
			room, x = g.width-w-headGap, g.width-w
		}
	}
	line := a.headLine(g, p, room)
	if x > 0 {
		g.lines = append(g.lines, tui.Pad(line, x)+bar[0])
		g.targets = append(g.targets, tui.OffsetTargets(targets, x, len(g.lines)-1)...)
	} else {
		g.lines = append(g.lines, line)
		g.targets = append(g.targets, tui.OffsetTargets(targets, 0, len(g.lines))...)
		g.lines = append(g.lines, bar...)
	}
	g.lines = append(g.lines, a.styles.Render(tui.StyleBorder, strings.Repeat("─", max(g.width, 0))))
}

// headLine is the way back, the repository, the view and where the branch stands, in room cells. The name opens the
// choice of repositories.
func (a *Area) headLine(g *page, p *place, room int) string {
	var line string
	add := func(style tui.TextStyle, s, click string) {
		x := width(line)
		if x > 0 {
			x += headGap
		}
		if x >= room || s == "" {
			return
		}
		s = a.styles.Truncate(s, room-x)
		if click != "" {
			g.targets = append(g.targets, look.TitleTarget(click, tui.Rect{X: x, Y: len(g.lines), Width: width(s), Height: 1}))
		}
		line += strings.Repeat(" ", x-width(line)) + a.styles.Render(style, s)
	}
	v := a.current()
	if back := v.way(g.width); back != "" && p.job == nil {
		add(tui.StyleActive, "‹ "+back, buttonBack)
	}
	click := ""
	if len(p.repos) > 1 {
		click = keyRepo
	}
	add(tui.StyleTitle, tui.Escape(look.RepoName(p.root, p.repo)), click)
	if h, ok := v.(*history); ok && h.commit != nil {
		add(tui.StyleTitle, tui.Escape(short(h.commit.info.ID)), "")
	} else if _, ok := v.(*changes); !ok {
		add(tui.StyleTitle, v.name(), "")
	}
	if c, ok := p.views[0].(*changes); ok && c.loaded {
		branch := c.status.Branch
		if c.status.Detached {
			branch = "detached at " + branch
		}
		add(tui.StyleHint, tui.Escape(branch), "")
		add(tui.StyleHint, standing(c), "")
	}
	return ansi.Truncate(line, max(room, 0), "")
}

// standing says where the branch is against its upstream, nothing without one.
func standing(c *changes) string {
	s := c.status
	if s.Upstream == "" {
		return ""
	}
	var parts []string
	if s.Ahead > 0 {
		parts = append(parts, "↑"+strconv.Itoa(s.Ahead)+" to push")
	}
	if s.Behind > 0 {
		parts = append(parts, "↓"+strconv.Itoa(s.Behind)+" to pull")
	}
	if len(parts) == 0 {
		return "pushed"
	}
	return strings.Join(parts, " ")
}

// foot puts the buttons below at the right of the last lines of g.
func (g *page) foot(lines []string, targets []tui.Target, height int) {
	for len(g.lines) < height {
		g.lines = append(g.lines, "")
	}
	g.lines = g.lines[:max(height, 0)]
	for y, line := range lines {
		x := max(g.width-lipgloss.Width(line), 0)
		for _, t := range targets {
			if t.Rect.Y == y {
				t.Rect.X, t.Rect.Y = t.Rect.X+x, len(g.lines)
				g.targets = append(g.targets, t)
			}
		}
		g.lines = append(g.lines, strings.Repeat(" ", x)+line)
	}
}

// press does what the action or button id says, at x, y where it was clicked.
func (a *Area) press(id string, x, y int) {
	if c, ok := a.current().(*changes); ok && id != buttonFind {
		c.editing = false
	}
	views := []string{buttonChanges, buttonHistory, buttonBranches, buttonStashes}
	switch i := slices.Index(views, id); {
	case id == keyRepo:
		a.repoMenu(x, y)
	case a.at.job != nil:
		a.key(look.Press(id))
	case i >= 0:
		a.turn(i)
	case id == buttonActions:
		a.current().more(x, y)
	default:
		a.current().press(id)
	}
}

func (c *changes) way(width int) string {
	if c.writing == nil && c.opened && width < wideFrom {
		return "Changes"
	}
	return ""
}

func (h *history) way(width int) string {
	switch {
	case h.commit == nil:
		return "Changes"
	case h.commit.opened && width < wideFrom:
		return "Commit"
	}
	return "History"
}

func (b *branches) way(int) string { return "Changes" }

func (s *stashes) way(int) string { return "Changes" }
