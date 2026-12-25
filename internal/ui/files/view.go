package files

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	tea "charm.land/bubbletea/v2"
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
	foot, footTargets := a.foot(width, a.footButtons())
	g := &page{width: width, height: max(height-len(foot), 0)}
	var cursor *tea.Cursor
	switch p := a.at; {
	case p == nil:
	case p.edit != nil:
		a.viewEdit(g, p.edit, focused)
	case p.file != nil:
		a.viewFile(g, p.file)
	case p.pick != nil:
		a.viewPick(g, p.pick)
	case p.grep != nil:
		cursor = a.viewGrep(g, p.grep, focused)
	default:
		a.viewList(g, p)
	}
	lines, targets := look.Dock(g.lines, g.targets, height, foot, footTargets)
	a.targets = targets
	return strings.Join(lines, "\n"), cursor
}

func (a *Area) viewList(g *page, p *place) {
	a.listHead(g, p)
	if p.outside != "" {
		g.text(a.styles, tui.StyleWarn, "Outside the space: "+p.outside)
	}
	if p.note != "" {
		g.text(a.styles, tui.StyleWarn, p.note)
	}
	switch {
	case p.browser != nil:
		// The path line of the browser stands in the head.
		view, targets := a.entries(p, g.width, g.room()+1)
		_, view, _ = strings.Cut(look.Unbarred(a.styles, view), "\n")
		g.body(view, tui.OffsetTargets(slices.DeleteFunc(targets, func(t tui.Target) bool { return t.Rect.Y == 0 }), 0, -1))
	case p.list.failed != "":
		g.text(a.styles, tui.StyleHint, "Could not read this folder.")
		g.text(a.styles, tui.StyleHint, p.list.failed)
	default:
		g.text(a.styles, tui.StyleHint, "Loading…")
	}
}

// listHead shows the path of the folder, whose parts lead to the folders above.
func (a *Area) listHead(g *page, p *place) {
	a.headed(g, func(room int) (string, []tui.Target) {
		var line string
		var targets []tui.Target
		if p.count() > 0 {
			return a.styles.Render(tui.StyleTitle, a.styles.Truncate(fmt.Sprintf("%d selected", p.count()), room)), nil
		}
		if p.browser != nil {
			line, targets = a.pathLine(p, room)
		} else {
			line = a.styles.Render(tui.StyleTitle, a.styles.Truncate(tui.Escape(p.root), room))
		}
		if !p.searching() {
			return line, targets
		}
		back, backTargets := a.back("Files", room)
		return back + ansi.Truncate(line, max(room-lipgloss.Width(back), 0), ""),
			append(backTargets, tui.OffsetTargets(targets, lipgloss.Width(back), 0)...)
	})
}

func (a *Area) viewFile(g *page, d *document) {
	a.headed(g, func(room int) (string, []tui.Target) {
		name := "Files"
		if a.at.grep != nil {
			name = "Matches"
		}
		back, targets := a.back(name, room)
		return back + a.title(d.path, room-lipgloss.Width(back)), targets
	})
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
		out, targets = look.Unkeyed(look.Restyle(out, targets), targets)
		g.body(out, targets)
	}
}

func (a *Area) viewGrep(g *page, s *grep, focused bool) (cursor *tea.Cursor) {
	a.headed(g, func(room int) (string, []tui.Target) {
		back, targets := a.back("Files", room)
		return back + a.styles.Render(tui.StyleTitle, a.styles.Truncate("Find text", max(room-lipgloss.Width(back), 0))), targets
	})
	a.searchRow = len(g.lines)
	text, column := look.Field(&s.input, max(g.width-len(textLabel), 0), focused && s.typing, a.styles, tui.StyleText)
	if s.typing {
		cursor = tea.NewCursor(len(textLabel)+column, len(g.lines))
	}
	g.lines = append(g.lines, ansi.Truncate(a.styles.Render(tui.StyleHint, textLabel)+text, g.width, ""))
	g.lines = append(g.lines, look.Divider(g.width)...)
	if s.query != "" {
		view, targets := s.list.View(a.styles, g.width, g.room())
		g.body(look.Unbarred(a.styles, view), targets)
	}
	return cursor
}
