package files

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The line above the list of the Files window: back, forward and up, then the path or the field to type one.

// The IDs of its buttons, and what the rows below the field and the parts of the path are called.
const (
	doBack      = "path.back"
	doForward   = "path.forward"
	doAbove     = "path.above"
	doTypePath  = "path.type"
	crumbTarget = "crumb:"
	fieldTarget = "pathfield"
)

// navButtons draws the buttons before the path and returns their width.
func (a *Area) navButtons(p *place) (string, []tui.Target, int) {
	var line strings.Builder
	var targets []tui.Target
	x := 0
	accent := look.Current().Accent
	for _, b := range []struct {
		sign, id string
		on       bool
	}{
		{"‹", doBack, len(p.hist.back) > 0},
		{"›", doForward, len(p.hist.fwd) > 0},
		{"↑", doAbove, a.canGoUp(p)},
	} {
		if b.on {
			line.WriteString(accent.Styled(b.sign))
			targets = append(targets, look.TitleTarget(b.id, tui.Rect{X: x, Width: 2, Height: 1}))
		} else {
			line.WriteString(a.styles.Render(tui.StyleHint, b.sign))
		}
		line.WriteString(" ")
		x += lipgloss.Width(b.sign) + 1
	}
	line.WriteString(" ")
	return line.String(), targets, x + 1
}

// pathBar adds the line, and below it what belongs to the field.
func (a *Area) pathBar(g *page, p *place) {
	line, targets, used := a.navButtons(p)
	room := max(g.width-used, 0)
	if f := p.path; f != nil {
		text, column := look.Field(&f.line, room, g.focused, a.styles, tui.StyleText)
		targets = append(targets, tui.Target{Rect: tui.Rect{X: used, Width: room, Height: 1}, Zone: tui.ZoneRows, Item: fieldTarget})
		if g.focused {
			g.cursor = tea.NewCursor(used+column, len(g.lines))
		}
		g.add([]string{line + text}, targets)
		a.pathHelp(g, f)
		return
	}
	edit := a.iconStyles().Icon(icons.Edit)
	if edit == "" {
		edit = "✎"
	}
	accent := look.Current().Accent
	crumbs, at := a.crumbs(p, max(room-lipgloss.Width(edit)-1, 0))
	w := lipgloss.Width(crumbs)
	targets = append(targets, tui.OffsetTargets(at, used, 0)...)
	targets = append(targets, look.TitleTarget(doTypePath, tui.Rect{X: used + w + 1, Width: lipgloss.Width(edit), Height: 1}))
	g.add([]string{ansi.Truncate(line+crumbs+" "+accent.Styled(edit), g.width, "")}, targets)
}

// shownPath is the folder that shows, in its parts. It reports false while there is none, or the drives show.
func (a *Area) shownPath() (absPath, bool) {
	at := a.Folder()
	if at.Root == "" || a.at.drives != nil {
		return absPath{}, false
	}
	return a.parsePath(a.fullOf(at), "")
}

// crumbs draws the path, each part of it a target. A long one loses parts in front, never the last.
func (a *Area) crumbs(p *place, width int) (string, []tui.Target) {
	all, ok := a.shownPath()
	if !ok || all.top == api.DirDrives && a.windows() {
		name := ""
		if p.drives != nil {
			name = drivesTitle
		}
		return a.styles.Render(tui.StyleTitle, a.styles.Truncate(name, width)), nil
	}
	parts := []string{tui.Escape(all.top)}
	for _, name := range all.names {
		parts = append(parts, tui.Escape(name))
	}
	sep := a.separator()
	before := func(i, first int) string {
		if i == first && i > 0 {
			return "…" + sep
		}
		if i > first && i > 1 { // the top ends with a separator
			return sep
		}
		return ""
	}
	first := 0
	for ; first < len(parts)-1; first++ {
		w := 0
		for i := first; i < len(parts); i++ {
			w += lipgloss.Width(before(i, first) + parts[i])
		}
		if w <= width {
			break
		}
	}
	var line strings.Builder
	var targets []tui.Target
	x := 0
	for i := first; i < len(parts); i++ {
		lead, name := before(i, first), parts[i]
		line.WriteString(a.styles.Render(tui.StyleHint, lead))
		x += lipgloss.Width(lead)
		for lipgloss.Width(name) > max(width-x, 1) { // only the last part can be too long by itself
			name = "…" + string([]rune(strings.TrimPrefix(name, "…"))[1:])
		}
		w := lipgloss.Width(name)
		targets = append(targets, tui.Target{Rect: tui.Rect{X: x, Width: w, Height: 1}, Zone: tui.ZoneRows,
			Item: crumbTarget + strconv.Itoa(i)})
		line.WriteString(a.styles.Render(tui.StyleTitle, name))
		x += w
	}
	return line.String(), targets
}

// crumbClick goes to the folder of the part of the path that was clicked.
func (a *Area) crumbClick(p *place, item string) bool {
	rest, ok := strings.CutPrefix(item, crumbTarget)
	if !ok {
		return false
	}
	n, err := strconv.Atoi(rest)
	if all, shown := a.shownPath(); err == nil && shown && n <= len(all.names) {
		a.goTo(p, a.upTo(all, n), nil)
	}
	return true
}

// navigates does what a button of the line does, and reports whether id is one.
func (a *Area) navigates(p *place, id string) bool {
	switch id {
	case doBack:
		a.goBack(p)
	case doForward:
		a.goForward(p)
	case doAbove:
		if a.canGoUp(p) {
			a.up(p)
		}
	case doTypePath:
		a.typePath(p)
	default:
		return false
	}
	return true
}

// navActions are the buttons of the line, for their tooltips and the list of actions.
func (a *Area) navActions() (out []look.Action) {
	p := a.at
	if !p.roams || p.cmp != nil || p.pick != nil || p.usage != nil || p.grep != nil || p.finder != nil {
		return nil
	}
	add := func(on bool, id, label string) {
		if on {
			out = append(out, look.Action{ID: id, Label: label})
		}
	}
	add(len(p.hist.back) > 0, doBack, "Previous folder")
	add(len(p.hist.fwd) > 0, doForward, "Next folder")
	add(a.canGoUp(p), doAbove, "Folder above")
	add(p.path == nil, doTypePath, "Type a path")
	return out
}

// navKey takes the keys of the line, in the Files window and while nothing else is typed into.
func (a *Area) navKey(p *place, msg tea.KeyPressMsg) bool {
	if !p.roams || p.cmp != nil || p.pick != nil || p.usage != nil || p.grep != nil || p.finder != nil || p.typing() {
		return false
	}
	id := map[string]string{"alt+left": doBack, "alt+right": doForward, "alt+up": doAbove, "ctrl+l": doTypePath}[msg.String()]
	return a.navigates(p, id)
}
