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
}

func (g *page) room() int { return max(g.height-len(g.lines), 0) }

// text adds one line of untrusted text.
func (g *page) text(styles tui.Styles, style tui.TextStyle, s string) {
	g.lines = append(g.lines, styles.Render(style, styles.Truncate(tui.Escape(s), g.width)))
}

// View implements ui.Area.
func (a *Area) View(width, height int, focused bool) (string, *tea.Cursor) {
	a.styles = look.Styles() // the theme may have changed
	bar, barTargets := look.KeyBar(width, height, a.barActions(width))
	g := &page{width: width, height: max(height-len(bar), 0)}
	if p := a.at; p != nil {
		a.repoTitle(g, p)
		switch v := a.current(); {
		case v != nil && p.job != nil:
			a.drawJob(g, p.job)
		case v != nil:
			v.draw(g, focused)
		case p.err != "":
			g.text(a.styles, tui.StyleHint, "Could not read the repositories.")
			g.text(a.styles, tui.StyleHint, p.err)
		case p.known:
			g.text(a.styles, tui.StyleHint, "No repository here.")
		default:
			g.text(a.styles, tui.StyleHint, "Loading…")
		}
	}
	lines, targets := look.Dock(g.lines, g.targets, height, bar, barTargets)
	a.targets, a.bars, a.drawn = targets, g.bars, width
	return strings.Join(lines, "\n"), nil
}

// width is the number of cells s takes.
func width(s string) int { return lipgloss.Width(s) }

// reason is what the server said, without its code.
var reason = look.Reason
