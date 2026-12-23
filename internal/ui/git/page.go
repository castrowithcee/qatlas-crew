package git

import (
	"errors"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// page is the area being drawn, line by line from the top.
type page struct {
	width, height int
	lines         []string
	targets       []tui.Target
}

func (g *page) room() int { return max(g.height-len(g.lines), 0) }

// text adds one line of untrusted text.
func (g *page) text(styles tui.Styles, style tui.TextStyle, s string) {
	g.lines = append(g.lines, styles.Render(style, styles.Truncate(tui.Escape(s), g.width)))
}

func (g *page) buttons(styles tui.Styles, buttons ...look.Button) {
	lines, targets := look.Buttons(styles, g.width, buttons)
	g.targets = append(g.targets, tui.OffsetTargets(targets, 0, len(g.lines))...)
	g.lines = append(g.lines, lines...)
}

// View implements ui.Area.
func (a *Area) View(width, height int, focused bool) (string, *tea.Cursor) {
	g := &page{width: width, height: height}
	if p := a.at; p != nil {
		a.head(g, p)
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
	a.targets = g.targets
	return strings.Join(g.lines[:min(len(g.lines), height)], "\n"), nil
}

// head offers the views and the repository where there is more than one.
func (a *Area) head(g *page, p *place) {
	var buttons []look.Button
	if len(p.views) > 1 {
		for i, v := range p.views {
			label := v.name()
			if i == p.view {
				label = "• " + label
			}
			buttons = append(buttons, look.Button{ID: buttonView + strconv.Itoa(i), Label: label})
		}
	}
	if len(p.repos) > 1 {
		buttons = append(buttons, look.Button{ID: buttonRepo, Label: "Repo: " + tui.Escape(p.repoName(p.repo))})
	}
	if len(buttons) > 0 {
		g.buttons(a.styles, buttons...)
	}
}

// reason is what the server said, without its code.
func reason(err error) string {
	var e *proto.Error
	if errors.As(err, &e) && e.Message != "" {
		return e.Message
	}
	return err.Error()
}
