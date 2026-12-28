package git

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// page is the area being drawn, line by line from the top.
type page struct {
	width, height int
	lines         []string
	targets       []tui.Target
	bars          []ui.Bar // the scroll bars the area draws
	cursor        *tea.Cursor
}

func (g *page) room() int { return max(g.height-len(g.lines), 0) }

// text adds one line of untrusted text.
func (g *page) text(styles tui.Styles, style tui.TextStyle, s string) {
	g.lines = append(g.lines, styles.Render(style, styles.Truncate(tui.Escape(s), g.width)))
}

// View implements ui.Area.
func (a *Area) View(width, height int, focused bool) (string, *tea.Cursor) {
	a.styles = look.Styles() // the theme may have changed
	buttons, targets := look.Buttons(a.styles, width, a.bottom())
	g := &page{width: width, height: max(height-len(buttons), 0)}
	if p := a.at; p != nil {
		a.head(g, p)
		a.drawBody(g, p, focused)
		a.markSelection(g)
	}
	if len(buttons) > 0 {
		g.foot(buttons, targets, g.height)
	}
	for len(g.lines) < height {
		g.lines = append(g.lines, "")
	}
	a.targets, a.bars, a.drawn = g.targets, g.bars, width
	return strings.Join(g.lines[:max(height, 0)], "\n"), g.cursor
}

func (a *Area) drawBody(g *page, p *place, focused bool) {
	switch v := a.current(); {
	case v != nil && p.job != nil:
		a.drawJob(g, p.job)
	case v != nil:
		v.draw(g, focused)
	case a.alone:
		g.text(a.styles, tui.StyleHint, "Choose a change or a commit in Git to see it here.")
	case p.err != "":
		g.text(a.styles, tui.StyleHint, "Could not read the repositories.")
		g.text(a.styles, tui.StyleHint, p.err)
	case p.known:
		g.text(a.styles, tui.StyleHint, "No repository here.")
	default:
		g.text(a.styles, tui.StyleHint, "Loading…")
	}
}

// width is the number of cells s takes.
func width(s string) int { return lipgloss.Width(s) }

// reason is what the server said, without its code.
var reason = look.Reason
