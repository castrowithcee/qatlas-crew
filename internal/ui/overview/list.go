package overview

import (
	"cmp"
	"path"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	orderName = iota
	orderChanges
	orderLines
)

var sortNames = []string{"Name", "Changes", "Lines"}

var quickNames = []string{"all", "changed", "to push", "to pull", "too large"}

// quickLarge is that of quickNames which an older server cannot fill.
const quickLarge = 4

// quick reports whether a repository belongs to each quick selection.
func quick(d *api.OverviewRepo, large bool) [5]bool {
	if d == nil {
		return [5]bool{true, false, false, false, large}
	}
	return [5]bool{true, d.Tree.Changes > 0, d.Tree.Ahead > 0, d.Tree.Behind > 0, large}
}

// entry is a repository of the list.
type entry struct {
	repo, dir, name string // dir is the folder it is in, empty for that of the space
	r               *row   // nil while nothing is known
}

func (e entry) data() *api.OverviewRepo {
	if e.r == nil {
		return nil
	}
	return e.r.data
}

func (e entry) lines() int {
	if e.r == nil || e.r.code == nil {
		return -1
	}
	return e.r.code.Lines
}

func (e entry) changes() int {
	if d := e.data(); d != nil {
		return d.Tree.Changes
	}
	return -1
}

// matches reports whether all words are in the name, folder, branch or languages of e or its working trees.
func (e entry) matches(words []string) bool {
	if len(words) == 0 {
		return true
	}
	all := []string{e.repo, e.name}
	if d := e.data(); d != nil {
		all = append(all, d.Tree.Branch)
		for _, w := range d.Worktrees {
			all = append(all, look.BaseName(w.Path), w.Tree.Branch)
		}
	}
	if e.r != nil && e.r.code != nil {
		for _, l := range e.r.code.Languages {
			all = append(all, l.Name)
		}
	}
	text := strings.ToLower(strings.Join(all, "\n"))
	return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) })
}

// entries are the repositories the list shows, in its order, and how many each quick selection has in all. Linked
// working trees inside the space show with their repository and are not counted. large says which are over a limit.
func (p *place) entries(large func(repo string) bool) (shown []entry, counts [5]int) {
	under, words := p.under(), strings.Fields(strings.ToLower(p.query.String()))
	for _, repo := range p.repos {
		if under[repo] {
			continue
		}
		e := entry{repo: repo, name: look.RepoName(p.root, repo), r: p.rows[repo]}
		if !strings.HasPrefix(repo, "..") && strings.Contains(repo, "/") {
			e.dir, e.name = path.Dir(repo), path.Base(repo)
		}
		in := quick(e.data(), large != nil && large(repo))
		for i, yes := range in {
			if yes {
				counts[i]++
			}
		}
		if in[p.only] && e.matches(words) {
			shown = append(shown, e)
		}
	}
	slices.SortStableFunc(shown, p.compare)
	return shown, counts
}

// compare is the order of the list. By name it goes folder by folder.
func (p *place) compare(a, b entry) int {
	byName := cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	switch p.order {
	case orderChanges:
		return cmp.Or(cmp.Compare(b.changes(), a.changes()), byName)
	case orderLines:
		return cmp.Or(cmp.Compare(b.lines(), a.lines()), byName)
	}
	return cmp.Or(cmp.Compare(a.dir, b.dir), byName)
}

// listLine is a line of the scrolled part of the list, drawn only when it shows.
type listLine struct {
	draw func() string
	hits []hit
}

func plain(text string) listLine { return listLine{draw: func() string { return text }} }

// list draws the filter, the actions and the repositories.
func (a *Area) list(p *place, width, height int, focused bool) (string, *tea.Cursor) {
	shown, counts := p.entries(func(repo string) bool { return a.overLimit(p, repo) > 0 })
	head, cursor := a.header(p, width, counts, focused)
	cards := a.prefs.CardsView()
	a.bodyY = len(head)
	if !cards {
		a.bodyY++ // the titles
	}
	room := max(height-a.bodyY, 0)

	body := width
	lines := a.body(p, shown, body, cards, focused)
	if len(lines) > room {
		body--
		lines = a.body(p, shown, body, cards, focused)
	}
	if !cards {
		head = append(head, a.titles(p, body, len(head)))
	}
	out := append(head, a.window(p, lines, body, room)...)
	for len(out) < a.bodyY+room {
		out = append(out, "")
	}
	if !focused || !p.typing {
		cursor = nil
	}
	return strings.Join(out[:max(min(len(out), height), 0)], "\n"), cursor
}

// window is the part of lines that shows.
func (a *Area) window(p *place, lines []listLine, width, room int) []string {
	p.sel = max(min(p.sel, len(a.items)-1), 0)
	if p.reveal {
		p.reveal = false
		selected := func(l listLine) bool { return slices.ContainsFunc(l.hits, func(h hit) bool { return h.item == p.sel }) }
		if first := slices.IndexFunc(lines, selected); first >= 0 {
			last := first
			for last+1 < len(lines) && selected(lines[last+1]) {
				last++
			}
			p.top = min(max(p.top, last-room+1), first)
		}
	}
	p.top = max(min(p.top, len(lines)-room), 0)
	a.bar = look.Scrollbar{Total: len(lines), Height: room, Top: p.top}
	var out []string
	for i := p.top; i < min(p.top+room, len(lines)); i++ {
		a.hits = append(a.hits, lines[i].hits)
		text := lines[i].draw()
		if a.bar.Shown() {
			text = pad(text, width) + a.bar.Cell(a.styles, i-p.top)
		}
		out = append(out, text)
	}
	return out
}

// body are the agents and the repositories.
func (a *Area) body(p *place, shown []entry, width int, cards, focused bool) []listLine {
	a.items = a.items[:0]
	out := a.agentLines(p, width, focused)
	note := func(style tui.TextStyle, text string) []listLine {
		return append(out, plain(a.line(width, style, text).text))
	}
	switch {
	case p.err != "":
		return note(tui.StyleWarn, "Could not read the repositories: "+p.err)
	case !p.known:
		return note(tui.StyleHint, "Loading…")
	case len(p.repos) == 0:
		return note(tui.StyleHint, "No repository here.")
	case len(shown) == 0:
		return note(tui.StyleHint, "No repository matches.")
	}
	for len(shown) > 0 {
		n := len(shown)
		if p.order == orderName {
			if other := slices.IndexFunc(shown, func(e entry) bool { return e.dir != shown[0].dir }); other >= 0 {
				n = other
			}
			out = append(out, a.group(p, shown[0].dir, n, width))
		}
		if cards {
			out = a.cards(out, p, shown[:n], width, focused)
		} else {
			out = a.table(out, p, shown[:n], width, focused)
		}
		out = append(out, plain(""))
		shown = shown[n:]
	}
	return out[:len(out)-1]
}

// agentLines are the agents of the space, above the list as long as it is not filtered.
func (a *Area) agentLines(p *place, width int, focused bool) []listLine {
	var out []listLine
	if p.query.String() != "" || p.only != 0 || len(a.agentsOf(p)) == 0 {
		return out
	}
	out = append(out, a.heading("Agents", len(a.agentsOf(p)), width))
	for _, c := range a.agentRows(p, width) {
		l := plain(c.text)
		if i := c.item; i >= 0 {
			l = listLine{hits: []hit{{0, width, i}}, draw: func() string {
				if i != p.sel {
					return c.text
				}
				return look.Fill(c.text, width, focused)
			}}
		}
		out = append(out, l)
	}
	return append(out, plain(""))
}

func (a *Area) group(p *place, dir string, n, width int) listLine {
	name := dir
	if name == "" {
		name = look.BaseName(p.root)
	}
	return a.heading(tui.Escape(name), n, width)
}

// heading is the title of a group, its size and a rule up to the edge. name is escaped already.
func (a *Area) heading(name string, n, width int) listLine {
	return listLine{draw: func() string {
		text := "  " + a.styles.Render(tui.StyleActive, name) + " " + a.styles.Render(tui.StyleHint, strconv.Itoa(n))
		if rest := width - ansi.StringWidth(text) - 1; rest > 0 {
			text += " " + a.styles.Render(tui.StyleBorder, strings.Repeat("─", rest))
		}
		return ansi.Truncate(text, width, "…")
	}}
}

// header is the filter and the quick selections beside the actions, with the cursor of the filter.
func (a *Area) header(p *place, width int, counts [5]int, focused bool) ([]string, *tea.Cursor) {
	var cursor *tea.Cursor
	head, keys := look.Head(a.iconStyles(), width, a.listActions(p), func(room int) (lines []string) {
		lines, cursor = a.filterRows(p, room, counts, focused)
		return lines
	})
	a.keys = append(a.keys, keys...)
	return head, cursor
}

// filterRows are the filter and the quick selections in width cells.
func (a *Area) filterRows(p *place, width int, counts [5]int, focused bool) ([]string, *tea.Cursor) {
	const hint = "filter by name, folder, branch, language"
	// filterFrame are the cells of the box of the filter around its hint.
	const filterFrame = 8
	lines, spots := a.chips(p, width, counts)
	field := min(width, len(hint)+filterFrame)
	beside := len(lines) == 1 && field+1+ansi.StringWidth(lines[0]) <= width
	if !beside {
		field = width
	}
	height := look.SearchRows(a.height)
	box, x, y := look.SearchBox(a.iconStyles(), &p.query, hint, field, height, focused && p.typing)
	cursor := tea.NewCursor(min(x, max(width-1, 0)), y)
	a.spots = append(a.spots, spot{tui.Rect{Width: field, Height: height}, spotFilter})
	if beside {
		a.spots = append(a.spots, offset(spots, field+1, y)...)
		box[y] = pad(box[y], field+1) + lines[0]
		return box, cursor
	}
	a.spots = append(a.spots, offset(spots, 0, height)...)
	return append(box, lines...), cursor
}

// chips is the quick selection, part of the filter: a dot marks the chosen one.
func (a *Area) chips(p *place, width int, counts [5]int) (lines []string, spots []spot) {
	line, x := "", 0
	for i, name := range quickNames {
		if i == quickLarge && !a.client.Can(proto.CapLargeFiles) {
			continue
		}
		mark, style := "○ ", tui.StyleHint
		if i == p.only {
			mark, style = "● ", tui.StyleActive
		}
		text := a.styles.Truncate(mark+name+" "+strconv.Itoa(counts[i]), max(width, 0))
		w := ansi.StringWidth(text)
		if x > 0 && x+2+w > width {
			lines, line, x = append(lines, line), "", 0
		}
		if x > 0 {
			line, x = line+"  ", x+2
		}
		spots = append(spots, spot{tui.Rect{X: x, Y: len(lines), Width: w, Height: 1}, spotOnly + strconv.Itoa(i)})
		line, x = line+a.styles.Render(style, text), x+w
	}
	return append(lines, line), spots
}

// listActions are those above the list. The table sorts by its titles, so only the cards have an action for it.
func (a *Area) listActions(p *place) []look.Action {
	view := "Cards"
	if a.prefs.CardsView() {
		view = "Table"
	}
	out := []look.Action{{ID: spotView, Key: "v", Label: view}, {ID: spotRefresh, Key: "r", Label: "Refresh"}}
	if a.prefs.CardsView() {
		out = append(out, look.Action{ID: spotSort, Key: "s", Label: "Sort: " + sortNames[p.order]})
	}
	if p.query.String() != "" {
		out = append(out, look.Action{ID: spotClear, Key: "x", Label: "Clear filter"})
	}
	return out
}

func offset(spots []spot, x, y int) []spot {
	for i := range spots {
		spots[i].rect.X += x
		spots[i].rect.Y += y
	}
	return spots
}
