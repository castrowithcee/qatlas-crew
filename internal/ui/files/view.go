package files

import (
	"cmp"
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
	focused       bool
	cursor        *tea.Cursor // of the field for a path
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
	a.follows()              // and so may the switches
	a.note()
	foot, footTargets := a.foot(width, a.footButtons())
	g := &page{width: width, height: max(height-len(foot), 0), focused: focused}
	var cursor *tea.Cursor
	switch p := a.at; {
	case p.cmp != nil:
		a.viewCompare(g, p.cmp)
	case p.pick != nil:
		a.viewPick(g, p.pick)
	case p.usage != nil:
		a.viewUsage(g, p)
	case p.grep != nil:
		cursor = a.viewGrep(g, p.grep, focused)
	case p.finder != nil:
		cursor = a.viewFind(g, p, focused)
	case p.drives != nil:
		a.viewDrives(g, p.drives)
	default:
		a.viewList(g, p)
	}
	cursor = cmp.Or(cursor, g.cursor)
	lines, targets := look.Dock(g.lines, g.targets, height, foot, footTargets)
	a.targets, a.drawn = targets, a.buttons()
	return strings.Join(lines, "\n"), cursor
}

func (a *Area) viewList(g *page, p *place) {
	a.listHead(g, p)
	if p.outside != "" && !p.roams {
		g.text(a.styles, tui.StyleWarn, "Outside the space: "+p.outside)
	}
	if slices.ContainsFunc(a.closed(p), func(l *listing) bool { return l.failed == "" }) {
		g.text(a.styles, tui.StyleWarn, "Only sudo can read what shows here as it was read last.")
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
	if p.roams {
		a.pathBar(g, p)
	}
	a.headed(g, a.headButtons(), func(room int) (string, []tui.Target) {
		var line string
		var targets []tui.Target
		if p.count() > 0 {
			return a.styles.Render(tui.StyleTitle, a.styles.Truncate(fmt.Sprintf("%d selected", p.count()), room)), nil
		}
		switch {
		case p.roams: // the line above has the path
		case p.browser != nil:
			line, targets = a.pathLine(p, room)
		default:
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

func (a *Area) viewGrep(g *page, s *grep, focused bool) (cursor *tea.Cursor) {
	a.headed(g, a.headButtons(), func(room int) (string, []tui.Target) {
		back, targets := a.back("Files", room)
		return back + a.styles.Render(tui.StyleTitle, a.styles.Truncate("Find text", max(room-lipgloss.Width(back), 0))), targets
	})
	focused = focused && s.typing
	height := look.SearchRows(g.height)
	rows, x, y := look.SearchBox(a.iconStyles(), &s.input, textHint, g.width, height, focused)
	if focused {
		cursor = tea.NewCursor(x, len(g.lines)+y)
	}
	a.searchBox = tui.Rect{Y: len(g.lines), Width: g.width, Height: height}
	g.lines = append(g.lines, rows...)
	g.lines = append(g.lines, look.Divider(g.width)...)
	if s.query != "" {
		view, targets := s.list.View(a.iconStyles(), g.width, g.room())
		g.body(look.Unbarred(a.styles, view), targets)
	}
	return cursor
}
