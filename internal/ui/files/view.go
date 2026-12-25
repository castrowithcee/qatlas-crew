package files

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// page is the area being drawn, line by line from the top.
type page struct {
	width, height int
	lines         []string
	targets       []tui.Target
}

func (g *page) room() int { return max(g.height-len(g.lines), 0) }

func (g *page) add(lines []string, targets []tui.Target) {
	g.targets = append(g.targets, tui.OffsetTargets(targets, 0, len(g.lines))...)
	g.lines = append(g.lines, lines...)
}

// text adds one line of untrusted text.
func (g *page) text(styles tui.Styles, style tui.TextStyle, s string) {
	g.lines = append(g.lines, styles.Render(style, styles.Truncate(tui.Escape(s), g.width)))
}

func (g *page) body(view string, targets []tui.Target) { g.add(strings.Split(view, "\n"), targets) }

// View implements ui.Area.
func (a *Area) View(width, height int, focused bool) (string, *tea.Cursor) {
	a.width, a.height, a.bars = width, height, nil
	a.styles = look.Styles() // the theme may have changed
	bar, barTargets := look.KeyBar(width, height, a.barButtons())
	g := &page{width: width, height: max(height-len(bar), 0)}
	var cursor *tea.Cursor
	if line := a.sudoLine(); line != "" {
		g.text(a.styles, tui.StyleWarn, line)
	}
	switch p := a.at; {
	case p == nil:
	case p.edit != nil:
		a.viewEdit(g, p.edit, focused)
	case p.file != nil:
		a.viewFile(g, p.file)
	case p.grep != nil:
		cursor = a.viewGrep(g, p.grep)
	default:
		a.viewList(g, p)
	}
	lines, targets := look.Dock(g.lines, g.targets, height, bar, barTargets)
	a.targets = targets
	return strings.Join(lines, "\n"), cursor
}

func (a *Area) viewList(g *page, p *place) {
	if p.outside != "" {
		g.text(a.styles, tui.StyleWarn, "Outside the space: "+p.outside)
	}
	if p.note != "" {
		g.text(a.styles, tui.StyleWarn, p.note)
	}
	switch {
	case p.browser != nil:
		view, targets := p.browser.View(a.styles, g.width, g.room())
		g.body(look.Unbarred(a.styles, view), targets)
	case p.list.failed != "":
		g.text(a.styles, tui.StyleHint, "Could not read this folder.")
		g.text(a.styles, tui.StyleHint, p.list.failed)
	default:
		g.text(a.styles, tui.StyleHint, "Loading…")
	}
}

func (a *Area) viewFile(g *page, d *document) {
	a.title(g, d.path)
	if d.owner != "" {
		g.text(a.styles, tui.StyleWarn, "Belongs to "+d.owner+".")
	}
	if d.note != "" {
		g.text(a.styles, tui.StyleHint, d.note)
	}
	switch {
	case d.message != "":
		g.text(a.styles, tui.StyleHint, d.message)
	case d.view == nil:
		g.text(a.styles, tui.StyleHint, "Loading…")
	default:
		out, targets := d.view.View(a.styles, g.width, g.room())
		if d.jump() {
			out, targets = d.view.View(a.styles, g.width, g.room())
		}
		g.body(look.Restyle(out, targets), targets)
	}
}

func (a *Area) viewGrep(g *page, s *grep) (cursor *tea.Cursor) {
	const label = "Text: "
	before := []rune(tui.Escape(s.input.Before()))
	for len(before) > 0 && lipgloss.Width(label+string(before)) >= g.width {
		before = before[1:]
	}
	if s.typing {
		cursor = tea.NewCursor(lipgloss.Width(label+string(before)), len(g.lines))
	}
	// What is behind the cursor is cut where the row ends.
	after := ansi.Truncate(tui.Escape(s.input.After()), max(g.width-lipgloss.Width(label+string(before)), 0), "…")
	g.lines = append(g.lines, a.styles.Render(tui.StyleHint, label)+string(before)+after)
	g.lines = append(g.lines, look.Divider(g.width)...)
	if s.query != "" {
		view, targets := s.list.View(a.styles, g.width, g.room())
		g.body(look.Unbarred(a.styles, view), targets)
	}
	return cursor
}
