package files

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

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
	a.width, a.height = width, height
	a.styles = look.Styles() // the theme may have changed
	g := &page{width: width, height: height}
	var cursor *tea.Cursor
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
	a.targets = g.targets
	return strings.Join(g.lines[:min(len(g.lines), height)], "\n"), cursor
}

func (a *Area) buttons(g *page, buttons ...look.Button) {
	g.add(look.Buttons(a.styles, g.width, buttons))
}

func (a *Area) viewList(g *page, p *place) {
	buttons := []look.Button{{ID: buttonName, Label: "Find name"}, {ID: buttonText, Label: "Find text"}}
	if p.browser != nil && len(p.browser.Dir()) == 0 && parentOf(p.root) != "" {
		buttons = append(buttons, look.Button{ID: buttonParent, Label: "Parent folder"})
	}
	if p.list.failed != "" && len(p.dir()) > 0 {
		buttons = append(buttons, look.Button{ID: buttonTop, Label: "Top folder"})
	}
	if p.browsing() {
		buttons = append(buttons, look.Button{ID: buttonActions, Label: "Actions"})
	}
	if p.outside != "" {
		g.text(a.styles, tui.StyleWarn, "Outside the space: "+p.outside)
		buttons = append([]look.Button{{ID: buttonSpace, Label: "Back to space"}}, buttons...)
	}
	a.buttons(g, buttons...)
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
	buttons := []look.Button{{ID: buttonClose, Label: "Back"}}
	if d.editable() {
		buttons = append(buttons, look.Button{ID: buttonEdit, Label: "Edit"})
	}
	a.buttons(g, buttons...)
	a.title(g, d.path)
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
	buttons := []look.Button{{ID: buttonClose, Label: "Back"}}
	switch {
	case s.typing:
		buttons = append(buttons, look.Button{ID: buttonRun, Label: "Search"})
	case s.running:
		buttons = append(buttons, look.Button{ID: buttonStop, Label: "Stop"})
	default:
		buttons = append(buttons, look.Button{ID: buttonText, Label: "New search"})
	}
	a.buttons(g, buttons...)
	const label = "Text: "
	input := []rune(tui.Escape(string(s.input)))
	for len(input) > 0 && lipgloss.Width(label+string(input)) >= g.width {
		input = input[1:]
	}
	if s.typing {
		cursor = tea.NewCursor(lipgloss.Width(label+string(input)), len(g.lines))
	}
	g.lines = append(g.lines, a.styles.Render(tui.StyleHint, label)+string(input))
	g.lines = append(g.lines, look.Divider(g.width)...)
	if s.query != "" {
		view, targets := s.list.View(a.styles, g.width, g.room())
		g.body(look.Unbarred(a.styles, view), targets)
	}
	return cursor
}
