package overview

import (
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// labelWidth is the column of the names of values.
	labelWidth = 13
	// barMost is the longest bar.
	barMost = 20
	// shownBars is how many languages have a bar, the others are summed up.
	shownBars = 6
)

// title is the line of the head of a page: the way back, if it was opened from the list, the name and the folder.
func (a *Area) title(p *place, repo string, r *row, width int) string {
	name, path := look.RepoName(p.root, repo), ""
	if r != nil && r.data != nil {
		path = r.data.Path
		if r.data.Linked {
			name += " (worktree)"
		}
	}
	back := ""
	if a.backed {
		const label = "‹ Overview"
		back = a.styles.Render(tui.StyleActive, label) + "  "
		a.spots = append(a.spots, spot{tui.Rect{X: 2, Width: ansi.StringWidth(label), Height: 1}, spotBack})
	}
	return a.styled(width, -1, back+a.styles.Render(tui.StyleTitle, tui.Escape(name))+"  "+
		a.styles.Render(tui.StyleHint, tui.Escape(path))).text
}

// field is a named value. value is drawn already.
func (a *Area) field(width int, label, value string) cell {
	return a.styled(width, -1, a.styles.Render(tui.StyleHint, pad(label, labelWidth))+value)
}

func (a *Area) stateSection(d *api.OverviewRepo, width int) []cell {
	t := d.Tree
	text := func(style tui.TextStyle, s string) string { return a.styles.Render(style, tui.Escape(s)) }
	branch := t.Branch
	if t.Detached {
		branch = "detached at " + t.Branch
	}
	changes := text(tui.StyleHint, "none")
	if t.Changes > 0 {
		changes = text(tui.StyleWarn, strconv.Itoa(t.Changes))
	}
	lines := append(a.branchLines(width, branch), a.field(width, "Changes", changes))
	switch {
	case t.Unborn:
		lines = append(lines, a.field(width, "Commits", text(tui.StyleHint, "no commits yet")))
	case t.Upstream == "":
		lines = append(lines, a.field(width, "Upstream", text(tui.StyleHint, "no upstream")))
	case t.Gone:
		lines = append(lines, a.field(width, "Upstream", text(tui.StyleWarn, "upstream gone")))
	default:
		count := func(arrow string, n int, style tui.TextStyle) string {
			if n == 0 {
				return text(tui.StyleHint, "nothing")
			}
			return text(style, arrow+strconv.Itoa(n))
		}
		lines = append(lines, a.field(width, "To push", count("↑", t.Ahead, tui.StyleOK)),
			a.field(width, "To pull", count("↓", t.Behind, tui.StyleFail)))
	}
	if len(d.Recent) > 0 {
		lines = append(lines, a.field(width, "Last commit", text(tui.StyleText, a.age(d.Recent[0].When)+" ago")))
	}
	return a.section("State", width, lines)
}

// branchLines name the branch, on lines of its own where the value column of a narrow view would cut it.
func (a *Area) branchLines(width int, branch string) []cell {
	shown := tui.Escape(branch)
	if look.Narrow || ansi.StringWidth(shown) <= width-2-labelWidth {
		return []cell{a.field(width, "Branch", a.styles.Render(tui.StyleTitle, shown))}
	}
	out := []cell{a.field(width, "Branch", "")}
	for _, part := range strings.Split(ansi.Hardwrap(shown, max(width-2, 1), true), "\n") {
		out = append(out, a.styled(width, -1, a.styles.Render(tui.StyleTitle, part)))
	}
	return out
}

// share is a language and its whole percent of the lines.
type share struct {
	name    string
	percent int
}

// shares are the n largest languages of c and the rest of the lines as one.
func shares(c *api.OverviewCode, n int) []share {
	var out []share
	var lines []int
	rest := c.Lines
	for _, l := range c.Languages[:min(n, len(c.Languages))] {
		out, lines = append(out, share{name: l.Name}), append(lines, l.Lines)
		rest -= l.Lines
	}
	if rest > 0 {
		out, lines = append(out, share{name: "other"}), append(lines, rest)
	}
	if len(lines) == 0 {
		return nil
	}
	for i, p := range percents(lines) {
		out[i].percent = p
	}
	return out
}

func percentText(p int) string {
	if p == 0 {
		return "<1%"
	}
	return strconv.Itoa(p) + "%"
}

// languageBars are a line for each language: its name, a bar and its share, in at most width cells.
func languageBars(c *api.OverviewCode, width int) []string {
	room := min(width-labelWidth-5, barMost) // 5 for the share
	var out []string
	for i, s := range shares(c, shownBars) {
		name := pad(ansi.Truncate(tui.Escape(s.name), labelWidth-1, "…"), labelWidth)
		bar := ""
		if room > 0 {
			bar = look.Bar(i, s.percent, room) + " "
		}
		out = append(out, name+bar+percentText(s.percent))
	}
	return out
}

func (a *Area) codeSection(r *row, width int) []cell {
	var lines []cell
	switch c := r.code; {
	case r.head() == "":
		lines = append(lines, a.line(width, tui.StyleHint, "No code yet."))
	case r.codeErr:
		lines = append(lines, a.line(width, tui.StyleWarn, "lines could not be counted"))
	case c == nil:
		lines = append(lines, a.line(width, tui.StyleHint, "counting…"))
	default:
		total := short(c.Lines)
		if c.Incomplete {
			total += " (incomplete)"
		}
		lines = append(lines, a.field(width, "Lines", a.styles.Element(tui.ElementTurquoise).Bold(true).Render(total)))
		for _, bar := range languageBars(c, width-2) {
			lines = append(lines, a.styled(width, -1, bar))
		}
	}
	return a.section("Code", width, lines)
}

func (a *Area) activitySection(d *api.OverviewRepo, width int) []cell {
	if len(d.Weeks) == 0 {
		return a.section("Activity", width, []cell{a.line(width, tui.StyleHint, "No commits yet.")})
	}
	recent := 0
	for _, n := range d.Weeks {
		recent += n
	}
	return a.section("Activity", width, []cell{
		a.field(width, strconv.Itoa(len(d.Weeks))+" weeks", look.Spark(d.Weeks)),
		a.field(width, "Commits", a.styles.Element(tui.ElementViolet).Bold(true).Render(strconv.Itoa(recent))+
			a.styles.Render(tui.StyleHint, " of "+strconv.Itoa(d.Commits))),
	})
}

func (a *Area) commitSection(d *api.OverviewRepo, width int) []cell {
	var lines []cell
	for _, c := range d.Recent {
		lines = append(lines, a.styled(width, -1, a.styles.Element(tui.ElementOrange).Render(tui.Escape(c.ID[:min(len(c.ID), 7)]))+" "+
			a.styles.Render(tui.StyleHint, pad(a.age(c.When), 4))+" "+tui.Escape(c.Subject)))
	}
	if lines == nil {
		lines = []cell{a.line(width, tui.StyleHint, "No commits yet.")}
	}
	return a.section("Recent commits", width, lines)
}

func (a *Area) treeSection(repo string, d *api.OverviewRepo, width int) []cell {
	var lines []cell
	for _, w := range d.Worktrees {
		open := repo
		if w.Inside {
			open = w.Repo
		}
		text := standing(w.Tree)
		if w.Error != "" {
			text = "could not read: " + w.Error
		}
		a.items = append(a.items, target{repo: open, tree: w.Path})
		lines = append(lines, a.styled(width, len(a.items)-1, a.styles.Render(tui.StyleTitle, tui.Escape(look.BaseName(w.Path)))+
			" "+a.styles.Render(tui.StyleHint, tui.Escape(text))))
	}
	if lines == nil {
		return nil
	}
	return a.section("Worktrees", width, lines)
}

// paneAgent is one that runs in a pane of the space, or of the worktree group that stands for it.
type paneAgent struct {
	pane  state.ID
	info  api.Pane
	where string
}

// agentsOf are the agents of the space, or for a folder that is not its own those that run in it, of all spaces.
func (a *Area) agentsOf(p *place) []paneAgent {
	var out []paneAgent
	dir := a.awayDir(p)
	for _, sp := range a.client.Spaces() {
		for _, t := range sp.Tabs {
			info := a.client.Pane(t.Pane.ID)
			switch {
			case info.Agent == "":
			case dir != "" && within(info.Dir, dir):
				out = append(out, paneAgent{t.Pane.ID, info, sp.Name})
			case dir == "" && (sp.ID == p.space || t.Group == p.space):
				out = append(out, paneAgent{t.Pane.ID, info, "tab " + ui.TabName(a.client, sp, t)})
			}
		}
	}
	return out
}

// awayDir is the folder of the overview if that is not the one of its space, else "".
func (a *Area) awayDir(p *place) string {
	for _, sp := range a.client.Spaces() {
		for _, t := range sp.Tabs {
			if t.ID == p.tab && t.Away {
				return t.Dir
			}
		}
	}
	return ""
}

// within reports that path is the folder dir or below it, on a machine with either separator.
func within(path, dir string) bool {
	rest, ok := strings.CutPrefix(path, strings.TrimRight(dir, `/\`))
	return ok && (rest == "" || rest[0] == '/' || rest[0] == '\\')
}

// agentRows are a line for each agent of the space.
func (a *Area) agentRows(p *place, width int) []cell {
	var lines []cell
	for _, g := range a.agentsOf(p) {
		dot, color := ui.AgentDot(g.info.AgentStatus)
		a.items = append(a.items, target{pane: g.pane})
		lines = append(lines, a.styled(width, len(a.items)-1, look.Colored(color, dot)+" "+
			a.styles.Render(tui.StyleTitle, tui.Escape(g.info.Agent))+" "+
			a.styles.Render(tui.StyleHint, tui.Escape(g.info.AgentStatus)+" · "+tui.Escape(g.where))))
	}
	return lines
}

func (a *Area) agentSection(p *place, width int) []cell {
	lines := a.agentRows(p, width)
	if lines == nil {
		lines = []cell{a.line(width, tui.StyleHint, "No agents running.")}
	}
	return a.section("Agents here", width, lines)
}
