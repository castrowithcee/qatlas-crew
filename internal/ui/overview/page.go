package overview

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// twoColumns is the least width that holds the sections side by side.
	twoColumns = 76
	columnGap  = 3
)

// cell is one line of a column of the page, at most as wide as the column.
type cell struct {
	text string
	item int // -1 for none
}

// single is the repository of a place that has just one, its linked working trees not counted.
func (p *place) single() (string, bool) {
	if p.err != "" || !p.known {
		return "", false
	}
	under := p.under()
	var found []string
	for _, repo := range p.repos {
		if !under[repo] {
			found = append(found, repo)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

// under are the linked working trees inside the space, which show with their repository.
func (p *place) under() map[string]bool {
	under := map[string]bool{}
	for _, r := range p.rows {
		if r.data == nil {
			continue
		}
		for _, w := range r.data.Worktrees {
			if w.Inside {
				under[w.Repo] = true
			}
		}
	}
	return under
}

func (a *Area) rowOf(p *place, repo string) *row {
	r := p.rows[repo]
	if r == nil {
		r = &row{}
		p.rows[repo] = r
	}
	return r
}

// page draws everything about one repository of p, with the way back and the actions above.
func (a *Area) page(p *place, repo string, width, height int, focused bool) string {
	a.paged, a.drawn = true, repo
	head, keys := look.Head(a.iconStyles(), width, pageActions(), func(room int) []string {
		return []string{a.title(p, repo, p.rows[repo], room)}
	})
	a.keys = append(a.keys, keys...)
	a.bodyY = len(head)
	room := max(height-len(head), 0)

	body := width
	lines := a.compose(p, repo, body)
	if len(lines) > room {
		body--
		lines = a.compose(p, repo, body)
	}
	out := append(head, a.scrolled(a.rowOf(p, repo), lines, body, room, focused)...)
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out[:max(min(len(out), height), 0)], "\n")
}

// scrolled is the part of lines that shows, with the mark of the selection and the scrollbar. Everything to open is
// in the first column.
func (a *Area) scrolled(r *row, lines []cell, width, room int, focused bool) []string {
	p := a.at
	r.sel = max(min(r.sel, len(a.items)-1), 0)
	if p.reveal {
		p.reveal = false
		if at := slices.IndexFunc(lines, func(c cell) bool { return c.item == r.sel }); at >= 0 {
			r.top = min(max(r.top, at-room+1), at)
		}
	}
	r.top = max(min(r.top, len(lines)-room), 0)
	a.bar = look.Scrollbar{Total: len(lines), Height: room, Top: r.top}
	click := width
	if width >= twoColumns {
		click = (width - columnGap) / 2
	}
	var out []string
	for i := r.top; i < min(r.top+room, len(lines)); i++ {
		c := lines[i]
		var hits []hit
		if c.item >= 0 {
			hits = []hit{{0, click, c.item}}
		}
		a.hits = append(a.hits, hits)
		text := c.text
		if c.item == r.sel && c.item >= 0 {
			text = look.Fill(text, click, focused)
		}
		if a.bar.Shown() {
			text = pad(text, width) + a.bar.Cell(a.styles, i-r.top)
		}
		out = append(out, text)
	}
	return out
}

func pad(text string, width int) string {
	return text + strings.Repeat(" ", max(width-ansi.StringWidth(text), 0))
}

// compose lays out the sections, side by side where width is enough. Everything to open is in the left column.
func (a *Area) compose(p *place, repo string, width int) []cell {
	wide := width >= twoColumns
	col := width
	if wide {
		col = (width - columnGap) / 2
	}
	a.items = nil
	r := p.rows[repo]
	var head []cell
	switch {
	case r != nil && r.err != "":
		head = append(head, a.line(width, tui.StyleWarn, "Could not read: "+r.err), cell{item: -1})
		return append(head, a.agentSection(p, col)...)
	case r == nil || r.data == nil:
		head = append(head, a.line(width, tui.StyleHint, "Loading…"), cell{item: -1})
		return append(head, a.agentSection(p, col)...)
	}
	state, code, activity := a.stateSection(r.data, col), a.codeSection(r, col), a.activitySection(r.data, col)
	commits := a.commitSection(r.data, col)
	large := a.largeSection(p, repo, col) // before what follows, as its items are
	if !wide {
		trees := a.treeSection(repo, r.data, col)
		return slices.Concat(head, state, code, large, activity, commits, trees, a.agentSection(p, col))
	}
	left := slices.Concat(state, large, activity, a.treeSection(repo, r.data, col), a.agentSection(p, col))
	right := slices.Concat(code, commits)
	for i := range max(len(left), len(right)) {
		c := cell{item: -1}
		if i < len(left) {
			c = left[i]
		}
		if i < len(right) {
			c.text = pad(c.text, col+columnGap) + right[i].text
		}
		head = append(head, c)
	}
	return head
}

// line is a line of text with a margin for the mark. Untrusted text is escaped here.
func (a *Area) line(width int, style tui.TextStyle, text string) cell {
	return a.styled(width, -1, a.styles.Render(style, tui.Escape(text)))
}

// styled is a line of parts that are drawn already.
func (a *Area) styled(width, item int, parts string) cell {
	return cell{text: ansi.Truncate("  "+parts, width, "…"), item: item}
}

// section is a title, a rule, the lines and a gap.
func (a *Area) section(title string, width int, lines []cell) []cell {
	out := []cell{
		a.styled(width, -1, a.styles.Render(tui.StyleActive, title)),
		a.styled(width, -1, a.styles.Render(tui.StyleBorder, strings.Repeat("─", max(width-2, 0)))),
	}
	return append(append(out, lines...), cell{item: -1})
}

// pageActions are those above the page of a repository.
func pageActions() (out []look.Action) {
	for _, b := range actions {
		out = append(out, look.Action{ID: b.id, Key: b.key, Label: b.label})
	}
	return out
}
